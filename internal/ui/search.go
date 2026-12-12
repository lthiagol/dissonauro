package ui

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/lthiagol/dissonauro/internal/fuzzy"
	"github.com/lthiagol/dissonauro/internal/icons"
	"github.com/lthiagol/dissonauro/internal/layers"
	"github.com/lthiagol/dissonauro/internal/places"
)

// The ranked lists (docs/overlay.md, "Filters"): a query ranks the rows of the
// places, the agents and the root's search with the fuzzy matcher, and the
// runes of a row's drawn text that the query matched are highlighted. The
// root's search is one list of every layer item, tool and pane.

// openSearch opens the root's search over the places of the root's read of
// every server, taken when the overlay opened (docs/overlay.md, "Search"): a
// server that answers later joins the list. With no such read, it reads now.
func (m *Model) openSearch() tea.Cmd {
	var cmd tea.Cmd
	if m.hints == nil {
		m.hints, cmd = m.readAll()
	}
	n := m.hints
	n.search = true
	n.cursor, n.moved = "", false
	m.nav = n
	m.setFilter("")
	m.filtering = true
	m.msg = ""
	return cmd
}

// searchRows are every action of the layers and the tools, then every pane,
// in the order they are listed; the query ranks them.
func (m *Model) searchRows() []navRow {
	var rows []navRow
	for _, l := range m.root.Layers {
		for _, it := range l.Items {
			rows = append(rows, m.actionRow(icons.Prefix(l.ID), l.ID, l.Title, it))
		}
	}
	for _, it := range m.root.Tools {
		name := strings.TrimSuffix(it.Desc, " in a split")
		rows = append(rows, m.actionRow(icons.Prefix(name), "tools", "tools", it))
	}
	return append(rows, m.paneRows()...)
}

// actionRow is a layer item or a tool as a row of the search: its layer and
// description, and the keys of its Rex action, dimmed. It runs as its key does.
func (m *Model) actionRow(icon, group, title string, it layers.Item) navRow {
	return navRow{id: "act/" + group + "/" + it.Key, text: title + " › " + it.Desc, icon: icon,
		hint: m.itemHint(it), stop: true, act: &it}
}

// paneRows are every pane of every server that answered, in tree order. A row
// is the pane's name, then server › session › tab dimmed; the server's name
// is left out when there is one server.
func (m *Model) paneRows() []navRow {
	n := m.nav
	multi := len(n.servers) > 1
	var rows []navRow
	for si, slot := range n.servers {
		if !slot.loaded || slot.data.Unreachable {
			continue
		}
		for _, ss := range slot.data.Sessions {
			for _, w := range ss.Windows {
				for _, p := range w.Panes {
					rows = append(rows, m.flatRow(si, slot, ss, w, p, multi))
				}
			}
		}
	}
	return rows
}

// flatRow is a pane as a row of a ranked list. Its agent's state symbol goes
// before the name; the pane's label, the server's name and the agent's app and
// msg are matched but not drawn.
func (m *Model) flatRow(si int, slot serverSlot, ss places.Session, w places.Window, p places.Pane, multi bool) navRow {
	where := []string{ss.Label, w.Label}
	if multi {
		where = append([]string{slot.host.Label}, where...)
	}
	icon := icons.Prefix(icons.Pane)
	if p.Float {
		icon = icons.Prefix(icons.Float)
	}
	r := navRow{id: fmt.Sprint(si) + "/" + ss.ID + "/" + w.ID + "/" + p.BlockID, text: p.Name(), icon: icon,
		hint: strings.Join(where, " › "), stop: true, place: slotPlace(slot, ss, p.BlockID),
		target: si == 0 && p.BlockID == m.ctx.Target, extra: []string{p.Label, slot.host.Label}}
	if p.Agent != nil {
		r.state = p.Agent.State
		r.extra = append(r.extra, p.Agent.App, p.Agent.Msg)
	}
	return r
}

// searchKey handles the search's keys: the cursor moves, enter runs the row.
// The digits mean nothing on this screen; the common keys are the rest.
func (m *Model) searchKey(k string) (tea.Cmd, bool) {
	switch k {
	case "j", "k", "up", "down", "enter":
		return m.navKeyMove(k), true
	case "esc", "backspace", "/", "pgup", "pgdown", "ctrl+u", "ctrl+d":
		return nil, false
	default:
		return nil, true
	}
}

// rankRows keeps the rows q matches, best first; ties keep their order. An
// empty q keeps every row as it is.
func rankRows(q string, rows []navRow) []navRow {
	if q == "" {
		return rows
	}
	type ranked struct {
		row   navRow
		score int
	}
	var hits []ranked
	for _, r := range rows {
		score, match, ok := r.rank(q)
		if !ok {
			continue
		}
		r.match = match
		hits = append(hits, ranked{r, score})
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	out := make([]navRow, len(hits))
	for i, h := range hits {
		out[i] = h.row
	}
	return out
}

// drawn is the text a row shows before its extra words: the name, two spaces,
// the hint.
func (r navRow) drawn() string { return r.text + "  " + r.hint }

// rank is how well the row matches q. The drawn text (name and location) is
// one field, each extra word is another, and the row scores by its best field.
// match is the drawn text's matched positions when the drawn text is the best,
// nil when an extra word is; a match never joins the drawn text with an extra
// word.
func (r navRow) rank(q string) (score int, match []int, ok bool) {
	if m, hit := fuzzy.Find(q, r.drawn()); hit {
		score, match, ok = m.Score, m.Pos, true
	}
	for _, s := range r.extra {
		if m, hit := fuzzy.Find(q, s); hit && (!ok || m.Score > score) {
			score, match, ok = m.Score, nil, true
		}
	}
	return score, match, ok
}

// span is the positions in [from, from+n), moved to start at 0.
func span(pos []int, from, n int) []int {
	var out []int
	for _, p := range pos {
		if p >= from && p < from+n {
			out = append(out, p-from)
		}
	}
	return out
}

// highlight draws s in base, the runes at pos in the key colour, bold: the part
// the query matched.
func highlight(s string, pos []int, base lipgloss.Style) string {
	if len(pos) == 0 {
		return base.Render(s)
	}
	hit := keyStyle().Bold(true).Inherit(base)
	rs := []rune(s)
	var b strings.Builder
	for i := 0; i < len(rs); {
		on := slices.Contains(pos, i)
		j := i + 1
		for j < len(rs) && slices.Contains(pos, j) == on {
			j++
		}
		st := base
		if on {
			st = hit
		}
		b.WriteString(st.Render(string(rs[i:j])))
		i = j
	}
	return b.String()
}
