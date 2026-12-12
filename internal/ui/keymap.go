package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lthiagol/dissonauro/internal/keys"
	"github.com/lthiagol/dissonauro/internal/layers"
)

// The native keys (docs/overlay.md, "Native keys"): Rex's keymap is read once
// when the overlay opens, shows the key of each item's Rex action beside it,
// and the ? sheet lists every binding. The overlay never runs a Rex action
// from the sheet.

// keymapMsg is the answer of the keymap read.
type keymapMsg struct {
	km  keys.Keymap
	err error
}

// readKeymap reads the server's keymap in the background, as the root's hints
// are read: a row shows its key once the answer is in.
func (m *Model) readKeymap() tea.Cmd {
	c := m.ctx.Client
	return func() tea.Msg {
		raw, err := c.Call("client.keymap", nil)
		if err != nil {
			return keymapMsg{err: err}
		}
		km, err := keys.Parse(raw)
		return keymapMsg{km: km, err: err}
	}
}

// keymapArrived takes the read in. A failed read keeps no keys and is said
// when the ? sheet opens, so the root stays as it is; the app's keys, when the
// launcher passed them, show anyway.
func (m *Model) keymapArrived(msg keymapMsg) {
	m.keymapErr = msg.err
	if msg.err != nil && m.AppKeymap == nil {
		return
	}
	km := keys.Merge(m.AppKeymap, msg.km)
	m.keymap = &km
}

// itemHint is what a layer item's row ends with: ↻ for a repeat, then the keys
// of Rex's first binding for the item's action, drawn as a Mac draws them.
func (m *Model) itemHint(it layers.Item) string {
	var parts []string
	if it.Repeat {
		parts = append(parts, "↻")
	}
	if m.keymap != nil {
		if b, ok := m.keymap.Find(it.Native); ok {
			parts = append(parts, keys.Glyphs(b.Keys))
		}
	}
	return strings.Join(parts, "  ")
}

// openHelp opens the ? sheet over the root's keys. A failed keymap read is
// said here, the only place its keys would have shown.
func (m *Model) openHelp() {
	m.help = true
	m.setFilter("")
	m.msg = ""
	if m.keymapErr != nil {
		m.msg = oneLine(m.keymapErr.Error())
	}
}

// helpSections are the sheet's rows: every binding, grouped by its action's
// category in the order the categories first come. An action with no category
// is filed under Actions, as the configuration file's are.
func (m *Model) helpSections() []section {
	var out []section
	at := map[string]int{}
	for _, b := range m.keymap.Bindings {
		a := m.keymap.Action(b.Action)
		cat := keys.Text(a.Category)
		if cat == "" {
			cat = "Actions"
		}
		i, ok := at[cat]
		if !ok {
			i = len(out)
			at[cat] = i
			out = append(out, section{title: cat})
		}
		hint := joinHint(keys.Text(a.Title), modeHint(b.Mode), sourceHint(b.Source))
		out[i].rows = append(out[i].rows, row{
			key: keys.Glyphs(b.Keys), label: b.Action, hint: hint,
			// The keys as Rex spells them, so the filter finds "cmd" too.
			also: []string{strings.Join(b.Keys, " ")},
		})
	}
	return out
}

func modeHint(mode string) string {
	if mode == "" {
		return ""
	}
	return "mode " + mode
}

func sourceHint(source string) string {
	if source == "" {
		return ""
	}
	return "(" + source + ")"
}

// joinHint joins the parts that are not empty, two spaces apart.
func joinHint(parts ...string) string {
	var ps []string
	for _, p := range parts {
		if p != "" {
			ps = append(ps, p)
		}
	}
	return strings.Join(ps, "  ")
}

// helpLines is the sheet's list: a loading line until the read answers, and a
// line saying there are no bindings when the keymap has none.
func (m *Model) helpLines() []line {
	cw := m.contentWidth()
	switch {
	case m.keymap == nil && m.keymapErr == nil:
		return []line{{text: dimStyle().Render(cut("loading…", cw))}}
	case m.keymap == nil:
		return nil
	case len(m.keymap.Bindings) == 0:
		return []line{{text: dimStyle().Render(cut("no key bindings", cw))}}
	}
	// The sheet only shows keys: its lines carry none, so a tap on a row does
	// nothing, even on a bare key that is a root key.
	lines := m.sectionLines(m.helpSections())
	for i := range lines {
		lines[i].key = ""
	}
	return lines
}
