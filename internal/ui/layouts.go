package ui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lthiagol/dissonauro/internal/actions"
	"github.com/lthiagol/dissonauro/internal/layers"
	"github.com/lthiagol/dissonauro/internal/layouts"
)

// The layout picker (docs/layouts.md): sessions › new session from layout
// lists the layouts of the layouts file, read when it opens. A row is a
// layout, its tab count dimmed. A pick asks the new session's name, prefilled
// with the layout's name; nothing is created until that is entered.

// openLayouts reads the layouts file and opens the picker over the sessions
// layer. A file that cannot be read is said on the message line.
func (m *Model) openLayouts() tea.Cmd {
	f, err := layouts.Load(m.ctx.LayoutsFile)
	if err != nil {
		m.msg = oneLine(err.Error())
		return nil
	}
	var rows []navRow
	for i := range f.Layouts {
		l := f.Layouts[i]
		rows = append(rows, navRow{id: fmt.Sprint(i), text: l.Name, hint: tabsHint(len(l.Tabs)), stop: true,
			run: func() tea.Cmd { return m.askSessionName(l.Name) }})
	}
	m.nav = &navigatr{pick: &picker{title: "new session from layout", rows: rows, empty: "no layouts"}}
	m.setFilter("")
	m.msg = ""
	return nil
}

// askSessionName asks the name of the session that layout starts. Enter runs
// the layout; the name is what the session is labelled.
func (m *Model) askSessionName(layout string) tea.Cmd {
	it := layers.Item{Ask: layers.AskText, Prompt: "session name", Run: actions.NewSessionFromLayout(layout)}
	m.prompt = &prompt{item: it, value: []rune(layout)}
	m.msg = ""
	return nil
}

func tabsHint(n int) string {
	if n == 1 {
		return "1 tab"
	}
	return fmt.Sprintf("%d tabs", n)
}
