package ui

import (
	tea "github.com/charmbracelet/bubbletea"
)

// The pickers (docs/overlay.md, "Hosts" and "Layouts"): a navigatr whose rows
// are the things to choose from. The cursor, the filter and taps are the
// navigatr's own; a pick runs what its row says (navRow.run). Nothing runs
// until a row is picked, and opening a picker reads its list once.

// picker is the picker's state.
type picker struct {
	// title is the breadcrumb's last part.
	title string
	// rows are every row, in the list's order; the filter ranks them.
	rows []navRow
	// empty says why there are no rows ("no hosts").
	empty string
}

// pickRows are the rows the filter keeps, ranked as the places are (docs/
// overlay.md, "Filters"); with no query, the list's order.
func (m *Model) pickRows() []navRow {
	return rankRows(m.filter, m.nav.pick.rows)
}

// pickKey handles the picker's keys: the cursor moves and enter picks. The
// digits and the fold keys mean nothing on this screen; the rest are the
// common ones (esc, ⌫, the filter, the scroll keys).
func (m *Model) pickKey(k string) (tea.Cmd, bool) {
	switch k {
	case "j", "k", "up", "down", "enter":
		return m.navKeyMove(k), true
	case "esc", "backspace", "/", "pgup", "pgdown", "ctrl+u", "ctrl+d":
		return nil, false
	default:
		return nil, true
	}
}
