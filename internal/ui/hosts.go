package ui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lthiagol/dissonauro/internal/layers"
	"github.com/lthiagol/dissonauro/internal/places"
)

// The host picker (docs/overlay.md, "Hosts"): connect and disconnect act on
// a host chosen from the hosts list, the one the places navigatr reads
// (DZ_HOSTS_FILE, else rex hosts list). A row is a host, its endpoint dimmed,
// and a pick runs the item with the host's label (picker.go).

// openPicker reads the hosts list and opens the picker over the layer the item
// is in. A list that cannot be read is said on the layer's message line.
func (m *Model) openPicker(it layers.Item) tea.Cmd {
	hosts, err := m.hostList()
	if err != nil {
		m.msg = oneLine(err.Error())
		return nil
	}
	var rows []navRow
	for i := range hosts {
		h := hosts[i]
		rows = append(rows, navRow{id: fmt.Sprint(i), text: h.Label, hint: h.Server, stop: true,
			run: func() tea.Cmd { return m.run(it, h.Label) }})
	}
	m.nav = &navigatr{pick: &picker{title: it.Desc, rows: rows, empty: "no hosts"}}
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
