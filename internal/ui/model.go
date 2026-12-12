// Package ui is the overlay's bubbletea model: the root, the layers, the
// filter, the scroll and the input prompt (docs/overlay.md, "The look").
package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lthiagol/dissonauro/internal/actions"
	"github.com/lthiagol/dissonauro/internal/keys"
	"github.com/lthiagol/dissonauro/internal/layers"
	"github.com/lthiagol/dissonauro/internal/places"
	"github.com/lthiagol/dissonauro/internal/view"
)

// prompt is an item waiting for its input: a typed value or a y/n answer.
type prompt struct {
	item  layers.Item
	value []rune
}

// Model is the overlay. It runs actions synchronously in Update: one call is
// ~17 ms, and a key that waits for its action cannot race the next one.
type Model struct {
	ctx  *actions.Ctx
	root layers.Root
	view *view.View

	layer *layers.Layer // nil on the root
	// nav is the open navigatr, nil otherwise.
	nav *navigatr
	// hints is the read of all servers started when the overlay opens, for
	// the root's go to hints (docs/navigatrs.md, "Root") and the root's search,
	// which lists its places.
	hints *navigatr
	// keymap is Rex's keymap, read when the overlay opens (keymap.go): nil
	// until the read answers, keymapErr if it failed.
	keymap    *keys.Keymap
	keymapErr error
	// AppKeymap is the device app's keymap the launcher passed (DZ_KEYMAP),
	// nil when there is none; its bindings are merged before the server's.
	AppKeymap *keys.Keymap
	// help is set while the ? sheet of every binding is open.
	help bool
	// Hosts lists the other servers for the navigatrs; nil reads this
	// server only.
	Hosts func() ([]places.Host, error)
	// Bar is set for --style bar: the float is the bar along the bottom of the
	// tab, and the panel only while the screen needs it (bar.go).
	Bar bool
	// BarBounds are the bar's bounds from the launcher (DZ_BAR_BOUNDS); nil
	// takes defaultBarBounds. panelOn is set when the float is the panel's size.
	BarBounds []float64
	panelOn   bool
	// expanded is set when "?" opens a layer's full list in the panel (bar).
	expanded bool
	// PassCtrlA is set when the leader is ctrl+a (DZ_PASSTHROUGH): a ctrl+a
	// pressed in the overlay goes to the target instead.
	PassCtrlA bool
	// filter is the query; filtering is true while it is being typed.
	filter    string
	filtering bool
	offset    int
	prompt    *prompt
	msg       string
	// info is a note from the last action that succeeded and kept the overlay
	// open ("config reloaded"); an error on msg takes its place. Any key or tap
	// clears it.
	info string
	// noRefocus is set when focusing the target failed once, so the next
	// close does not get stuck on the same failure.
	noRefocus bool

	width, height int
	// Done is true once the overlay decided to quit.
	Done bool
}

// New builds the overlay on the root, with v the first session.view.
func New(ctx *actions.Ctx, root layers.Root, v *view.View) *Model {
	return &Model{ctx: ctx, root: root, view: v}
}

// Note puts s on the message line; empty leaves it as it is.
func (m *Model) Note(s string) {
	if s != "" {
		m.msg = s
	}
}

// VersionMismatch is the note for a launcher and binary of different
// versions, or "" when they match, either is "dev", or the launcher is too old
// to say (docs/distribution.md, "Version check").
func VersionMismatch(launcher, binary string) string {
	if launcher == "" || launcher == "dev" || binary == "dev" || launcher == binary {
		return ""
	}
	return "launcher " + launcher + " ≠ overlay " + binary + ": run dissonauro update"
}

// Init starts the read of all servers for the root's hints.
func (m *Model) Init() tea.Cmd {
	n, cmd := m.readAll()
	m.hints = n
	return tea.Batch(cmd, m.readKeymap())
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.clampOffset()
	case tea.KeyMsg:
		m.info = ""
		cmd := m.key(msg.String(), msg)
		m.sync()
		return m, cmd
	case tea.MouseMsg:
		if m.noted() && msg.Button == tea.MouseButtonLeft {
			// A tap on a note in the bar runs nothing: the keys under the
			// note are not the ones the user sees. The release clears it, so
			// the press that starts the tap leaves the note as it is.
			if msg.Action == tea.MouseActionRelease {
				m.clearNote()
			}
			return m, nil
		}
		m.info = ""
		cmd := m.mouse(msg)
		m.sync()
		return m, cmd
	case serverMsg, hostsMsg:
		return m, m.arrived(msg)
	case keymapMsg:
		m.keymapArrived(msg)
	}
	return m, nil
}

func (m *Model) key(k string, msg tea.KeyMsg) tea.Cmd {
	if k == "ctrl+c" {
		return m.close()
	}
	if k == "ctrl+a" && m.PassCtrlA {
		return m.outcome(actions.PassThrough(m.ctx, ""))
	}
	if m.prompt != nil {
		return m.promptKey(k, msg)
	}
	if m.nav != nil && !m.filtering {
		if cmd, ok := m.navKey(k); ok {
			return cmd
		}
	}
	if m.filtering {
		if cmd, ok := m.typingMove(k); ok {
			return cmd
		}
	}
	if m.scroll(k) {
		return nil
	}
	if m.filtering {
		return m.filterKey(k, msg)
	}
	switch k {
	case "esc":
		return m.escape()
	case "backspace":
		m.back()
		return nil
	case "/":
		if m.onRoot() {
			return m.openSearch()
		}
		m.filtering = true
		m.msg = ""
		return nil
	}
	// The sheet only reads: its keys are not the root's.
	if m.help {
		return nil
	}
	return m.press(k)
}

// mouse makes the overlay usable by touch (Rex passes taps as mouse
// events): the wheel scrolls, a left click on a row does what its key does,
// a click on a footer part does what that key does. Acting on release, as a
// button does. In a prompt only keys work.
func (m *Model) mouse(msg tea.MouseMsg) tea.Cmd {
	switch {
	case msg.Button == tea.MouseButtonWheelUp && msg.Action == tea.MouseActionPress:
		m.scroll("up")
	case msg.Button == tea.MouseButtonWheelDown && msg.Action == tea.MouseActionPress:
		m.scroll("down")
	case msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionRelease:
		return m.click(msg.X, msg.Y)
	}
	return nil
}

// click runs what is drawn at (x, y). The side borders are inert.
func (m *Model) click(x, y int) tea.Cmd {
	if m.Bar && !m.wantsPanel() {
		return m.barClick(x, y)
	}
	if m.prompt != nil || m.width < 4 || m.height < 2 || x < 1 || x > m.width-2 {
		return nil
	}
	if y == m.height-1 {
		if k := m.footerAt(x); k != "" {
			return m.key(k, tea.KeyMsg{})
		}
		return nil
	}
	lines, _ := m.inside()
	if y < 1 || y > len(lines) {
		return nil
	}
	// A tap ends the filter typing, or the next key would go into the filter.
	switch ln := lines[y-1]; {
	case ln.row != "":
		m.filtering = false
		return m.navTap(ln.row)
	case ln.key != "":
		m.filtering = false
		return m.press(ln.key)
	}
	return nil
}

// escape clears the filter, else goes back, else closes.
func (m *Model) escape() tea.Cmd {
	switch {
	case m.filter != "":
		m.setFilter("")
	case !m.onRoot() || m.expanded:
		m.back()
	default:
		return m.close()
	}
	return nil
}

// onRoot is whether the root is the screen: no layer, navigatr or sheet open.
func (m *Model) onRoot() bool { return m.layer == nil && m.nav == nil && !m.help }

// back returns to the root, which is read again (managr's rule: the root
// shows where the focus is now). The host picker goes back to its layer.
func (m *Model) back() {
	if m.onRoot() && !m.expanded {
		return
	}
	switch {
	case m.expanded:
		// The full list goes back to the bar's keys, on the same layer.
		m.expanded = false
	case m.nav == nil || m.nav.pick == nil:
		m.layer = nil
	}
	m.nav, m.help = nil, false
	m.setFilter("")
	m.msg = ""
	m.reread()
}

// filterKey types the query. enter ends the typing: on a navigatr (places,
// agents, the root's search) it also runs the highlighted row, as enter does
// with no query. The host picker keeps its extra enter, since a pick acts on
// the host.
func (m *Model) filterKey(k string, msg tea.KeyMsg) tea.Cmd {
	switch k {
	case "enter":
		m.filtering = false
		if m.nav != nil && m.nav.pick == nil {
			return m.navKeyMove(k)
		}
	case "esc":
		m.filtering = false
		m.setFilter("")
	case "backspace":
		r := []rune(m.filter)
		if len(r) > 0 {
			m.edit(string(r[:len(r)-1]))
		}
	default:
		if msg.Type == tea.KeyRunes || msg.Type == tea.KeySpace {
			m.edit(m.filter + string(msg.Runes))
		}
	}
	return nil
}

// typingMove moves a navigatr's cursor while its query is typed: up and down
// (ctrl+p and ctrl+n) move it to the row above or below, as j and k cannot,
// they are letters of the query. The scroll keys still scroll.
func (m *Model) typingMove(k string) (tea.Cmd, bool) {
	if m.nav == nil {
		return nil, false
	}
	switch k {
	case "up", "ctrl+p":
		return m.navKeyMove("up"), true
	case "down", "ctrl+n":
		return m.navKeyMove("down"), true
	}
	return nil, false
}

func (m *Model) setFilter(q string) {
	m.filter = q
	m.offset = 0
}

// edit changes the query as it is typed. The ranking changes with it, so a
// navigatr's cursor goes back to the top row, the best match.
func (m *Model) edit(q string) {
	m.setFilter(q)
	if m.nav != nil {
		m.nav.cursor = ""
		m.settle()
	}
}

// scroll handles the scroll keys; they work while the filter is typed too.
func (m *Model) scroll(k string) bool {
	half := max(m.budget()/2, 1)
	switch k {
	case "up":
		m.offset--
	case "down":
		m.offset++
	case "pgup", "ctrl+u":
		m.offset -= half
	case "pgdown", "ctrl+d":
		m.offset += half
	default:
		return false
	}
	m.clampOffset()
	return true
}

func (m *Model) clampOffset() {
	m.offset = min(m.offset, len(m.body())-m.budget())
	m.offset = max(m.offset, 0)
}

// press runs the item (or opens the layer) on key k of this screen.
func (m *Model) press(k string) tea.Cmd {
	// In bar style "?" on the bar's own screen, a layer or the root, opens its
	// full list in the panel (the "? more" mark). On the root's panel "?" is
	// the keys sheet.
	if m.Bar && k == "?" && (m.layer != nil || m.onRoot() && !m.expanded) {
		m.expanded = true
		return nil
	}
	if m.layer == nil {
		switch k {
		case "j":
			return m.openPlaces()
		case "a":
			return m.openNav(true)
		case "?":
			m.openHelp()
			return nil
		case "tab":
			return m.run(layers.Item{Run: actions.Back}, "")
		}
		for i := range m.root.Layers {
			if m.root.Layers[i].Key == k {
				m.layer = &m.root.Layers[i]
				// The root's full list was for the root; the layer opens on the bar.
				m.expanded = false
				m.setFilter("")
				m.msg = ""
				return nil
			}
		}
		for _, it := range m.root.Tools {
			if it.Key == k {
				return m.run(it, "")
			}
		}
		return nil
	}
	for _, it := range m.layer.Items {
		if it.Key == k {
			return m.runItem(it)
		}
	}
	return nil
}

// runItem does what the item's key does: an item that asks for a host or a
// layout opens its picker, one that asks for text or yes/no opens its prompt,
// the rest run.
func (m *Model) runItem(it layers.Item) tea.Cmd {
	switch {
	case it.Ask == layers.AskHost:
		return m.openPicker(it)
	case it.Ask == layers.AskLayout:
		return m.openLayouts()
	case it.Ask != layers.AskNothing:
		m.prompt = &prompt{item: it, value: []rune(m.current(it.Current))}
		m.msg = ""
		return nil
	}
	return m.run(it, "")
}

// current is the name a rename starts from.
func (m *Model) current(c layers.Current) string {
	if m.view == nil {
		return ""
	}
	w, _ := m.view.Locate(m.ctx.Target)
	switch c {
	case layers.CurrentSession:
		return m.view.Label
	case layers.CurrentTab:
		if w != nil {
			return w.Label
		}
	case layers.CurrentPane:
		if b := m.targetBlock(); b != nil {
			return b.Label
		}
	}
	return ""
}

func (m *Model) targetBlock() *view.Block {
	if m.view == nil {
		return nil
	}
	_, l := m.view.Locate(m.ctx.Target)
	if l == nil {
		return nil
	}
	for i := range l.Blocks {
		if l.Blocks[i].BlockID == m.ctx.Target {
			return &l.Blocks[i]
		}
	}
	return nil
}

func (m *Model) promptKey(k string, msg tea.KeyMsg) tea.Cmd {
	p := m.prompt
	if p.item.Ask == layers.AskConfirm {
		switch k {
		case "y", "Y":
			m.prompt = nil
			return m.run(p.item, "y")
		case "n", "N", "esc":
			m.prompt = nil
		}
		return nil
	}
	switch k {
	case "esc":
		m.prompt = nil
	case "enter":
		m.prompt = nil
		return m.run(p.item, string(p.value))
	case "backspace":
		if len(p.value) > 0 {
			p.value = p.value[:len(p.value)-1]
		}
	case "ctrl+u":
		p.value = nil
	default:
		if msg.Type == tea.KeyRunes || msg.Type == tea.KeySpace {
			p.value = append(p.value, msg.Runes...)
		}
	}
	return nil
}

// run runs an action and does what its outcome says.
func (m *Model) run(it layers.Item, input string) tea.Cmd {
	return m.outcome(it.Run(m.ctx, input))
}

// outcome does what an action's outcome says.
func (m *Model) outcome(o actions.Outcome) tea.Cmd {
	if o.Target != "" {
		m.ctx.Target = o.Target
	}
	if o.Err != nil {
		m.msg = oneLine(o.Err.Error())
		m.reread()
		return nil
	}
	switch o.Next {
	case actions.Close:
		return m.close()
	case actions.CloseOnly:
		m.Done = true
		return tea.Quit
	}
	m.msg = ""
	m.info = o.Info
	m.reread()
	return nil
}

// close focuses the target and quits. A failed focus is shown, and the next
// close quits without trying again.
func (m *Model) close() tea.Cmd {
	if !m.noRefocus {
		if _, err := m.ctx.Client.Call("session.focus_block", map[string]any{"block_id": m.ctx.Target}); err != nil {
			m.noRefocus = true
			m.prompt = nil
			m.msg = oneLine(err.Error()) + " (close again to leave anyway)"
			return nil
		}
	}
	m.Done = true
	return tea.Quit
}

// reread fetches session.view again: the action may have changed the target's
// place or names. A failed read keeps the old view and says why, unless an
// action error is already on the message line.
func (m *Model) reread() {
	raw, err := m.ctx.Client.Call("session.view", nil)
	if err == nil {
		var v *view.View
		if v, err = view.Parse(raw); err == nil {
			m.view = v
		}
	}
	if err != nil && m.msg == "" {
		m.msg = oneLine(err.Error())
	}
	m.clampOffset()
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
