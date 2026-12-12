package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/lthiagol/dissonauro/internal/actions"
	"github.com/lthiagol/dissonauro/internal/icons"
	"github.com/lthiagol/dissonauro/internal/layers"
	"github.com/lthiagol/dissonauro/internal/places"
)

// The places navigatr (docs/navigatrs.md, "Places"): a tree of every server's
// sessions, tabs and panes, read when it opens, one server at a time.
//
// Every row has a path id, "server/session/window/block" cut at its level,
// so the cursor is a row id: a server that arrives adds rows but never moves
// the cursor, and a fold finds the folded row as the id's ancestor.

// navigatr is the state of the open places navigatr.
type navigatr struct {
	// gen tells this opening's reads from an earlier one's.
	gen     int
	servers []serverSlot
	folded  map[string]bool
	cursor  string
	// moved is set once the user moved the cursor; until then it goes to
	// the target when this server arrives.
	moved bool
	// agents is set for the agents navigatr: the same reads, drawn as a
	// list of agents (agents.go).
	agents bool
	// search is set for the root's search: every action and every pane, in
	// one ranked list (search.go).
	search bool
	// pick is set for a picker (picker.go): the same list, rows to choose
	// from, and a pick runs what its row says.
	pick *picker
}

type serverSlot struct {
	host   places.Host
	loaded bool
	data   places.Server
}

// serverMsg is one server read; hostsMsg is the hosts list.
type serverMsg struct {
	gen, index int
	server     places.Server
}

type hostsMsg struct {
	gen   int
	hosts []places.Host
	err   error
}

var navGen int

// openPlaces opens the places navigatr; openNav opens it or the agents one.
func (m *Model) openPlaces() tea.Cmd { return m.openNav(false) }

func (m *Model) openNav(agents bool) tea.Cmd {
	n, cmd := m.readAll()
	n.agents = agents
	m.nav = n
	m.setFilter("")
	m.msg = ""
	return cmd
}

// readAll starts reading this server and the hosts list, each in its own
// command, into a new navigatr state.
func (m *Model) readAll() (*navigatr, tea.Cmd) {
	navGen++
	n := &navigatr{gen: navGen, folded: map[string]bool{},
		servers: []serverSlot{{host: places.Host{Label: places.LocalLabel}}}}
	gen, hosts := navGen, m.Hosts
	cmds := []tea.Cmd{m.readServer(gen, 0, n.servers[0].host)}
	if hosts != nil {
		cmds = append(cmds, func() tea.Msg {
			hs, err := hosts()
			return hostsMsg{gen, hs, err}
		})
	}
	return n, tea.Batch(cmds...)
}

// readFor is the state a read of generation gen goes into: the open
// navigatr's or the root hints', nil for a stale one.
func (m *Model) readFor(gen int) *navigatr {
	switch {
	case m.nav != nil && m.nav.gen == gen:
		return m.nav
	case m.hints != nil && m.hints.gen == gen:
		return m.hints
	}
	return nil
}

func (m *Model) readServer(gen, i int, h places.Host) tea.Cmd {
	c, self := m.ctx.Client, m.ctx.Self
	return func() tea.Msg { return serverMsg{gen, i, places.Read(c, h, self)} }
}

// arrived takes a read in; reads of an earlier opening are dropped.
func (m *Model) arrived(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case hostsMsg:
		n := m.readFor(msg.gen)
		if n == nil {
			return nil
		}
		if msg.err != nil {
			// The root's hints read drops the error: opening j or a reads
			// again and shows it, and the message line may hold something else.
			if n == m.nav {
				m.msg = oneLine(msg.err.Error())
			}
			return nil
		}
		var cmds []tea.Cmd
		for _, h := range msg.hosts {
			n.servers = append(n.servers, serverSlot{host: h})
			cmds = append(cmds, m.readServer(n.gen, len(n.servers)-1, h))
		}
		return tea.Batch(cmds...)
	case serverMsg:
		n := m.readFor(msg.gen)
		if n == nil || msg.index >= len(n.servers) {
			return nil
		}
		n.servers[msg.index].loaded = true
		n.servers[msg.index].data = msg.server
		if n != m.nav {
			return nil
		}
		if msg.index == 0 && !n.moved && !n.agents && !n.search {
			if id := m.targetID(); id != "" {
				n.cursor = id
			}
		}
		m.showCursor()
	}
	return nil
}

// targetID is the target pane's row id, or "" when it is not listed.
func (m *Model) targetID() string {
	s := m.nav.servers[0].data
	for _, ss := range s.Sessions {
		for _, w := range ss.Windows {
			for _, p := range w.Panes {
				if p.BlockID == m.ctx.Target {
					return strings.Join([]string{"0", ss.ID, w.ID, p.BlockID}, "/")
				}
			}
		}
	}
	return ""
}

// navRow is one row of the tree.
type navRow struct {
	id    string
	depth int
	// text is the name; hint the dimmed part after it; icon goes before
	// the name (icons.Prefix, "" in the plain set).
	text, hint, icon string
	// state is the agent state whose symbol goes before the name; hintState
	// the one whose symbol goes before the hint.
	state, hintState string
	num              int
	// stop: the cursor stops here (a pane, or a folded row).
	stop, folded, foldable bool
	target, dimmed         bool
	place                  *actions.Place
	// err and server are a session heading's read error and its server's
	// label: what says why the heading has no pane to jump to.
	err, server string
	// run is what a picker row does when it is picked.
	run func() tea.Cmd
	// act is the layer item a search row runs.
	act *layers.Item
	// extra are the words the filter matches and nothing draws: a pane's
	// label, app and msg, a server's name.
	extra []string
	// match is the positions in drawn() the query matched, for the highlight.
	match []int
}

// navRows is the list as drawn now: the root's search and the agents list
// are ranked by the query, the places are ranked while a query is typed, else
// they are the tree with its folds.
func (m *Model) navRows() []navRow {
	n := m.nav
	switch {
	case n.pick != nil:
		return m.pickRows()
	case n.agents:
		return m.agentRows()
	case n.search:
		return rankRows(m.filter, m.searchRows())
	case m.filter != "":
		return rankRows(m.filter, m.paneRows())
	}
	return m.treeRows()
}

// treeRows is the tree with its folds applied.
func (m *Model) treeRows() []navRow {
	n := m.nav
	multi := len(n.servers) > 1
	var rows []navRow
	for si, slot := range n.servers {
		sid := fmt.Sprint(si)
		label := slot.host.Label
		depth := 0
		if multi {
			depth = 1
		}
		switch {
		case !slot.loaded:
			rows = append(rows, navRow{id: sid, text: label, icon: icons.Prefix(icons.Server), hint: "loading…", dimmed: true})
			continue
		case slot.data.Unreachable:
			rows = append(rows, navRow{id: sid, text: label, icon: icons.Prefix(icons.Server), hint: downHint(slot.data), dimmed: true})
			continue
		}
		var sub []navRow
		var all []places.Pane
		for i, ss := range slot.data.Sessions {
			num := 0
			if si == 0 && i < 9 {
				num = i + 1
			}
			sub = append(sub, m.sessionRows(si, slot, ss, num, depth)...)
			all = append(all, ss.Panes()...)
		}
		if multi {
			f := n.folded[sid]
			r := navRow{id: sid, text: label, icon: icons.Prefix(icons.Server), foldable: true, folded: f, stop: f}
			if f {
				r.hint = places.Count(all).String()
			}
			rows = append(rows, r)
			if f {
				continue
			}
		}
		rows = append(rows, sub...)
	}
	return rows
}

func (m *Model) sessionRows(si int, slot serverSlot, ss places.Session, num, depth int) []navRow {
	sid := fmt.Sprint(si) + "/" + ss.ID
	place := func(block string) *actions.Place { return slotPlace(slot, ss, block) }
	target := ""
	if si == 0 {
		target = m.ctx.Target
	}
	paneRow := func(id string, d int, w places.Window, p places.Pane, prefix string) navRow {
		icon := icons.Prefix(icons.Pane)
		if p.Float {
			icon = icons.Prefix(icons.Float)
		}
		if prefix != "" {
			// A one-pane tab's row is the tab's: `tab · title`.
			icon = icons.Prefix(icons.Tab)
		}
		r := navRow{id: id, depth: d, text: prefix + p.Name(), icon: icon, stop: true, place: place(p.BlockID),
			target: si == 0 && p.BlockID == m.ctx.Target}
		var hint []string
		if p.Agent != nil {
			r.hintState = p.Agent.State
			hint = append(hint, p.Agent.App)
		}
		if p.Float {
			hint = append(hint, "float")
		}
		r.hint = strings.Join(hint, " · ")
		return r
	}
	f := m.nav.folded[sid]
	head := navRow{id: sid, depth: depth, text: ss.Label, icon: icons.Prefix(icons.Sess), num: num, foldable: true, folded: f, stop: f,
		hint: places.Count(ss.Panes()).String(), place: place(activePane(ss, target)),
		err: ss.Err, server: slot.host.Label}
	if f {
		return []navRow{head}
	}
	var body []navRow
	lone := len(ss.Windows) == 1
	for _, w := range ss.Windows {
		wid := sid + "/" + w.ID
		if len(w.Panes) == 0 {
			continue
		}
		switch {
		case lone:
			for _, p := range w.Panes {
				body = append(body, paneRow(wid+"/"+p.BlockID, depth+1, w, p, ""))
			}
		case len(w.Panes) == 1:
			// A tab with one pane shares its row: `tab · title`.
			r := paneRow(wid+"/"+w.Panes[0].BlockID, depth+1, w, w.Panes[0], w.Label+" · ")
			body = append(body, r)
		default:
			wf := m.nav.folded[wid]
			tr := navRow{id: wid, depth: depth + 1, text: w.Label, icon: icons.Prefix(icons.Tab), foldable: true, folded: wf, stop: wf,
				place: place(focusedPane(w, target))}
			if wf {
				tr.hint = places.Count(w.Panes).String()
				body = append(body, tr)
				continue
			}
			body = append(body, tr)
			for _, p := range w.Panes {
				body = append(body, paneRow(wid+"/"+p.BlockID, depth+2, w, p, ""))
			}
		}
	}
	return append([]navRow{head}, body...)
}

// downHint is the hint on the row of a server that has no tree: why it has none.
func downHint(s places.Server) string {
	if s.NoEndpoint {
		return "no endpoint"
	}
	return "unreachable"
}

func slotPlace(slot serverSlot, ss places.Session, block string) *actions.Place {
	return &actions.Place{Server: slot.host.Server, ServerLabel: slot.host.Label, Session: ss.ID, Block: block}
}

// activePane is the focused pane of the session's active window, else its
// first pane. target is the target pane on this server, "" elsewhere.
func activePane(ss places.Session, target string) string {
	for _, w := range ss.Windows {
		if w.ID == ss.ActiveWindow {
			return focusedPane(w, target)
		}
	}
	if ps := ss.Panes(); len(ps) > 0 {
		return ps[0].BlockID
	}
	return ""
}

// focusedPane is the window's focused pane. While the overlay is open the
// target's window has the overlay focused, which is not listed: the user was
// on the target, so that is its active pane.
func focusedPane(w places.Window, target string) string {
	holdsTarget := false
	for _, p := range w.Panes {
		if p.BlockID == w.FocusedBlock && !p.Float {
			return p.BlockID
		}
		holdsTarget = holdsTarget || target != "" && p.BlockID == target
	}
	if holdsTarget {
		return target
	}
	if len(w.Panes) > 0 {
		return w.Panes[0].BlockID
	}
	return ""
}

// navLines draws the rows; each line carries its row id for taps.
func (m *Model) navLines() []line {
	cw := m.contentWidth()
	var ls []line
	for _, r := range m.navRows() {
		ls = append(ls, line{text: m.navLine(r, cw), row: r.id})
	}
	if len(ls) == 0 && m.nav.pick != nil && len(m.nav.pick.rows) == 0 {
		ls = append(ls, line{text: dimStyle().Render(cut(m.nav.pick.empty, cw))})
	}
	if len(ls) == 0 && m.filter != "" {
		ls = append(ls, line{text: dimStyle().Render(cut("nothing matches", cw))})
	}
	if len(ls) == 0 && m.nav.agents {
		ls = append(ls, line{text: dimStyle().Render(cut("no agents", cw))})
	}
	return ls
}

func (m *Model) navLine(r navRow, cw int) string {
	num := "  "
	if r.num > 0 {
		num = fmt.Sprintf("%d ", r.num)
	}
	fold := "  "
	if r.foldable {
		fold = "▾ "
		if r.folded {
			fold = "▸ "
		}
	}
	name := r.text
	style := lipgloss.NewStyle()
	switch {
	case r.target:
		style = accentStyle().Underline(true)
	case r.dimmed:
		style = dimStyle()
	case r.foldable && r.depth == 0 && len(m.nav.servers) > 1:
		style = headingStyle()
	}
	on := r.id == m.nav.cursor && r.stop
	if on {
		style = style.Reverse(true)
	}
	mark := ""
	if r.state != "" {
		sym := stateStyle(r.state)
		if on {
			sym = sym.Reverse(true)
		}
		mark = sym.Render(icons.State(r.state)) + " "
	}
	s := keyStyle().Render(num) + strings.Repeat("  ", r.depth) + dimStyle().Render(fold) + r.icon + mark +
		highlight(name, span(r.match, 0, utf8.RuneCountInString(name)), style)
	if r.hint != "" || r.hintState != "" {
		s += "  " + hintText(r)
	}
	return cut(s, cw)
}

// hintText is the dimmed hint, led by its agent state's symbol when it has one.
func hintText(r navRow) string {
	// The hint follows the name and its two spaces.
	at := utf8.RuneCountInString(r.text) + 2
	hint := highlight(r.hint, span(r.match, at, utf8.RuneCountInString(r.hint)), dimStyle())
	if r.hintState == "" {
		return hint
	}
	sym := stateStyle(r.hintState).Render(icons.State(r.hintState))
	if r.hint == "" {
		return sym
	}
	return sym + " " + hint
}

// stops are the rows the cursor can be on, in order.
func stops(rows []navRow) []navRow {
	var s []navRow
	for _, r := range rows {
		if r.stop {
			s = append(s, r)
		}
	}
	return s
}

// cursorIndex is where the cursor is among stops: its row, else the nearest
// row it is under (a fold hid it), else 0; -1 when there is no stop.
func cursorIndex(st []navRow, cursor string) int {
	if len(st) == 0 {
		return -1
	}
	best := 0
	for i, r := range st {
		if r.id == cursor {
			return i
		}
		if strings.HasPrefix(cursor, r.id+"/") {
			best = i
		}
	}
	return best
}

// settle puts the cursor on a stop that is drawn.
func (m *Model) settle() []navRow {
	st := stops(m.navRows())
	if i := cursorIndex(st, m.nav.cursor); i >= 0 {
		m.nav.cursor = st[i].id
	}
	return st
}

// navKey handles the navigatr's own keys; false for the common ones.
func (m *Model) navKey(k string) (tea.Cmd, bool) {
	n := m.nav
	if n.pick != nil {
		return m.pickKey(k)
	}
	if n.agents {
		return m.agentsKey(k)
	}
	if n.search {
		return m.searchKey(k)
	}
	switch k {
	case "j", "k", "up", "down", "enter":
		return m.navKeyMove(k), true
	case " ", "space":
		m.toggleFold()
	case "h", "left":
		m.foldCursor()
	case "l", "right":
		m.openCursor()
	case "x":
		m.foldAll()
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		return m.goToSession(int(k[0] - '0')), true
	case "esc", "backspace", "/", "pgup", "pgdown", "ctrl+u", "ctrl+d":
		return nil, false
	default:
		// Only this screen's keys act: the root's layers and tools must not
		// run on the target out of sight.
		return nil, true
	}
	m.showCursor()
	return nil, true
}

// navKeyMove moves the cursor between stops, or jumps from it on enter.
func (m *Model) navKeyMove(k string) tea.Cmd {
	n := m.nav
	st := m.settle()
	i := cursorIndex(st, n.cursor)
	if i < 0 {
		return nil
	}
	switch k {
	case "enter":
		return m.navEnter(st[i])
	case "j", "down":
		i = min(i+1, len(st)-1)
	default:
		i = max(i-1, 0)
	}
	n.cursor, n.moved = st[i].id, true
	m.showCursor()
	return nil
}

// goToSession jumps to this server's session n (session.list order, whatever
// is folded or filtered), at its active pane.
func (m *Model) goToSession(n int) tea.Cmd {
	slot := m.nav.servers[0]
	if !slot.loaded || n > len(slot.data.Sessions) {
		m.msg = fmt.Sprintf("no session %d", n)
		return nil
	}
	ss := slot.data.Sessions[n-1]
	return m.jumpSession(ss.Err, fmt.Sprint(n), "", slotPlace(slot, ss, activePane(ss, m.ctx.Target)))
}

// jumpSession jumps to p, or says why there is nowhere to go. name is how
// the messages call the session; server, for one without a number, says
// where it is.
func (m *Model) jumpSession(readErr, name, server string, p *actions.Place) tea.Cmd {
	switch {
	case readErr != "":
		where := ""
		if server != "" {
			where = " on " + server
		}
		m.msg = fmt.Sprintf("could not read session %s%s: %s", name, where, oneLine(readErr))
	case p.Block == "":
		m.msg = fmt.Sprintf("session %s has no panes", name)
	default:
		return m.jump(p)
	}
	return nil
}

// navEnter jumps to a pane, or a session or tab heading's active pane; a
// server row folds or opens instead, it has no one place.
func (m *Model) navEnter(r navRow) tea.Cmd {
	n := m.nav
	if r.run != nil {
		return r.run()
	}
	if r.act != nil {
		return m.runItem(*r.act)
	}
	if r.place == nil {
		if !r.foldable {
			return nil
		}
		n.cursor = r.id
		if r.folded {
			m.openCursor()
		} else if m.filter == "" {
			n.folded[r.id] = true
		}
		m.showCursor()
		return nil
	}
	if r.place.Block == "" {
		if r.num > 0 {
			return m.goToSession(r.num)
		}
		return m.jumpSession(r.err, r.text, r.server, r.place)
	}
	return m.jump(r.place)
}

func (m *Model) jump(p *actions.Place) tea.Cmd {
	if p == nil || p.Block == "" {
		return nil
	}
	return m.run(layers.Item{Run: actions.Jump(*p)}, "")
}

// navTap moves the cursor to the tapped row and does what enter does there;
// a tapped open heading jumps to its active pane too.
func (m *Model) navTap(id string) tea.Cmd {
	for _, r := range m.navRows() {
		if r.id != id {
			continue
		}
		if r.stop {
			m.nav.cursor, m.nav.moved = r.id, true
		}
		return m.navEnter(r)
	}
	return nil
}

// foldTarget is the row "the cursor is in": the innermost foldable row
// drawn above the cursor's row that holds it.
func (m *Model) foldTarget(fromParent bool) string {
	n := m.nav
	best := ""
	for _, r := range m.navRows() {
		if !r.foldable || r.folded && r.id == n.cursor && fromParent {
			continue
		}
		if r.id == n.cursor || strings.HasPrefix(n.cursor, r.id+"/") {
			if len(r.id) > len(best) {
				best = r.id
			}
		}
	}
	return best
}

func (m *Model) toggleFold() {
	n := m.nav
	if n.folded[n.cursor] {
		m.openCursor()
		return
	}
	m.foldCursor()
}

func (m *Model) foldCursor() {
	if m.filter != "" {
		return
	}
	if id := m.foldTarget(true); id != "" {
		m.nav.folded[id] = true
		m.nav.cursor, m.nav.moved = id, true
	}
}

// openCursor opens the folded row under the cursor and puts the cursor on
// its first stop.
func (m *Model) openCursor() {
	n := m.nav
	if !n.folded[n.cursor] {
		return
	}
	id := n.cursor
	delete(n.folded, id)
	for _, r := range stops(m.navRows()) {
		if strings.HasPrefix(r.id, id+"/") {
			n.cursor = r.id
			break
		}
	}
	n.moved = true
}

// foldAll folds every session, or opens everything when all are folded.
func (m *Model) foldAll() {
	n := m.nav
	var sessions []string
	for si, slot := range n.servers {
		for _, ss := range slot.data.Sessions {
			sessions = append(sessions, fmt.Sprint(si)+"/"+ss.ID)
		}
	}
	all := len(sessions) > 0
	for _, s := range sessions {
		all = all && n.folded[s]
	}
	n.folded = map[string]bool{}
	if !all {
		for _, s := range sessions {
			n.folded[s] = true
		}
	}
	m.settle()
	n.moved = true
}

// showCursor scrolls so the cursor's line is on screen.
func (m *Model) showCursor() {
	m.settle()
	for i, l := range m.body() {
		if l.row == m.nav.cursor && l.row != "" {
			b := m.budget()
			if i < m.offset {
				m.offset = i
			} else if b > 0 && i >= m.offset+b {
				m.offset = i - b + 1
			}
			break
		}
	}
	m.clampOffset()
}
