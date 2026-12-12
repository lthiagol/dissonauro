package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lthiagol/dissonauro/internal/layers"
	"github.com/lthiagol/dissonauro/internal/places"
)

// The host picker (docs/overlay.md, "Hosts"): connect and disconnect act on
// a host chosen from the hosts list, the one the places navigatr reads
// (DZ_HOSTS_FILE, else rex hosts list). It is a navigatr whose rows are the
// hosts, so the cursor, the filter and taps are its own. It only reads the
// list; nothing runs until a row is picked.

// hostPick is the picker's state: the item to run on the host picked.
type hostPick struct {
	act   layers.Item
	hosts []places.Host
}

// openPicker reads the hosts list and opens the picker over the layer the item
// is in. A list that cannot be read is said on the layer's message line.
func (m *Model) openPicker(it layers.Item) tea.Cmd {
	hosts, err := m.hostList()
	if err != nil {
		m.msg = oneLine(err.Error())
		return nil
	}
	m.nav = &navigatr{pick: &hostPick{act: it, hosts: hosts}}
	m.setFilter("")
	m.msg = ""
	return nil
}

// hostList is the hosts the picker lists, read now.
func (m *Model) hostList() ([]places.Host, error) {
	if m.Hosts == nil {
		return nil, nil
	}
	return m.Hosts()
}

// pickRows are the hosts the filter keeps, in the list's order. A row is the
// host's label, then its endpoint dimmed.
func (m *Model) pickRows() []navRow {
	q := strings.ToLower(m.filter)
	var rows []navRow
	for i := range m.nav.pick.hosts {
		h := &m.nav.pick.hosts[i]
		if q != "" && !strings.Contains(strings.ToLower(h.Label), q) && !strings.Contains(strings.ToLower(h.Server), q) {
			continue
		}
		rows = append(rows, navRow{id: fmt.Sprint(i), text: h.Label, hint: h.Server, stop: true, picked: h})
	}
	return rows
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

// pickHost runs the picker's item on the host: the action gets the label, as
// the hosts list names it. A failure stays on the picker's message line.
func (m *Model) pickHost(h *places.Host) tea.Cmd {
	return m.run(m.nav.pick.act, h.Label)
}
