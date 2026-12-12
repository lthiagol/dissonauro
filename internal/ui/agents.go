package ui

import (
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lthiagol/dissonauro/internal/history"
	"github.com/lthiagol/dissonauro/internal/icons"
	"github.com/lthiagol/dissonauro/internal/places"
)

// The agents navigatr (docs/navigatrs.md, "Agents"): every pane with an agent
// on every server, most urgent first. It is the places navigatr's state and
// reads drawn as a flat list; row ids are the same pane paths.

// agentRank orders states as the list does; an unknown state goes last.
func agentRank(state string) int {
	for i, s := range icons.Urgency {
		if s == state {
			return i
		}
	}
	return len(icons.Urgency)
}

// agentRows is the list as drawn now: agents sorted by state, then by server,
// session, tab and pane order; then a row per server still loading or
// unreachable. A filter ranks the agents by how well they match instead, and
// hides the servers.
func (m *Model) agentRows() []navRow {
	n := m.nav
	multi := len(n.servers) > 1
	type agentRow struct {
		rank int
		row  navRow
	}
	var as []agentRow
	var rest []navRow
	for si, slot := range n.servers {
		label := slot.host.Label
		switch {
		case !slot.loaded:
			rest = append(rest, navRow{id: fmt.Sprint(si), text: label, hint: "loading…", dimmed: true})
			continue
		case slot.data.Unreachable:
			rest = append(rest, navRow{id: fmt.Sprint(si), text: label, hint: downHint(slot.data), dimmed: true})
			continue
		}
		for _, ss := range slot.data.Sessions {
			for _, w := range ss.Windows {
				for _, p := range w.Panes {
					if p.Agent == nil {
						continue
					}
					where := []string{ss.Label, w.Label}
					if multi {
						where = append([]string{label}, where...)
					}
					hint := strings.Join(where, " › ")
					if p.Agent.Msg != "" {
						hint = p.Agent.Msg + "  " + hint
					}
					name := p.Title
					if name == "" {
						name = p.Agent.App
					}
					as = append(as, agentRow{agentRank(p.Agent.State), navRow{
						id:   strings.Join([]string{fmt.Sprint(si), ss.ID, w.ID, p.BlockID}, "/"),
						text: name, state: p.Agent.State, hint: hint, stop: true,
						place: slotPlace(slot, ss, p.BlockID), extra: []string{p.Label, p.Agent.App, label}}})
				}
			}
		}
	}
	sort.SliceStable(as, func(i, j int) bool { return as[i].rank < as[j].rank })
	var rows []navRow
	for _, a := range as {
		rows = append(rows, a.row)
	}
	if m.filter != "" {
		rows = rankRows(m.filter, rows)
	} else {
		rows = append(rows, rest...)
	}
	// Digits aim at the first nine agents, in the order drawn.
	k := 0
	for i := range rows {
		if rows[i].stop && k < 9 {
			k++
			rows[i].num = k
		}
	}
	return rows
}

// agentsKey handles the agents navigatr's keys; false for the common ones.
// As in places, every other key is swallowed.
func (m *Model) agentsKey(k string) (tea.Cmd, bool) {
	switch k {
	case "j", "k", "up", "down", "enter":
		return m.navKeyMove(k), true
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		m.aimAgent(int(k[0] - '0'))
	case "esc", "backspace", "/", "pgup", "pgdown", "ctrl+u", "ctrl+d":
		return nil, false
	default:
		return nil, true
	}
	m.showCursor()
	return nil, true
}

// aimAgent moves the cursor to row n.
func (m *Model) aimAgent(n int) {
	for _, r := range m.navRows() {
		if r.num == n {
			m.nav.cursor, m.nav.moved = r.id, true
			return
		}
	}
}

// backHint is the name of the pane tab goes back to, for the root's back row;
// "" when there is no such place or its server's read has not answered.
func (m *Model) backHint() string {
	if m.ctx.StateDir == "" || m.hints == nil {
		return ""
	}
	p, ok, err := history.Previous(m.ctx.StateDir)
	if err != nil || !ok {
		return ""
	}
	for _, slot := range m.hints.servers {
		if !slot.loaded || slot.host.Server != p.Endpoint {
			continue
		}
		for _, ss := range slot.data.Sessions {
			if ss.ID != p.Session {
				continue
			}
			for _, pane := range ss.Panes() {
				if pane.BlockID == p.Block {
					return pane.Name()
				}
			}
		}
	}
	return ""
}

// rootHints are the root's go to hints from the read started at open:
// `N sessions` over every server that answered, and the agents' tally.
// Both are empty until this server's read arrives.
func (m *Model) rootHints() (sessions, agents string) {
	h := m.hints
	if h == nil || !h.servers[0].loaded {
		return "", ""
	}
	count := 0
	var panes []places.Pane
	for _, slot := range h.servers {
		if !slot.loaded || slot.data.Unreachable {
			continue
		}
		count += len(slot.data.Sessions)
		for _, ss := range slot.data.Sessions {
			panes = append(panes, ss.Panes()...)
		}
	}
	sessions = fmt.Sprintf("%d sessions", count)
	if count == 1 {
		sessions = "1 session"
	}
	return sessions, places.Count(panes).String()
}
