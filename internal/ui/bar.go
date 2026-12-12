package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/lthiagol/dissonauro/internal/actions"
	"github.com/lthiagol/dissonauro/internal/theme"
	"github.com/lthiagol/dissonauro/internal/view"
)

// The bar (docs/overlay.md, "Bar style"): with --style bar the overlay is a
// thin float along the bottom of the tab. Its top rule is the only frame; the
// breadcrumb and the screen's keys follow on the rows under it, as many as the
// float has. A navigatr, a prompt, the sheet or a layer's full list ("? more")
// is the panel instead, and the float is resized to the panel for as long as
// it is shown, then back to the bar's bounds.

const barSep = " · "

// piece is a run of text in a bar line. key is the key a tap on it runs.
type piece struct {
	text  string
	style lipgloss.Style
	key   string
}

// barSeg is one key of the screen, drawn as "key label".
type barSeg struct{ key, label string }

func pieceWidth(ps []piece) int {
	w := 0
	for _, p := range ps {
		w += lipgloss.Width(p.text)
	}
	return w
}

func (s barSeg) pieces() []piece {
	return []piece{
		{text: s.key, style: keyStyle(), key: s.key},
		{text: " " + s.label, style: lipgloss.NewStyle(), key: s.key},
	}
}

// barMore is the end of a line the keys do not all fit on; "?" opens the
// screen's full list (press).
func barMore(lead bool) []piece {
	var ps []piece
	if lead {
		ps = append(ps, piece{text: " ", style: lipgloss.NewStyle()})
	}
	return append(ps,
		piece{text: "…  ", style: dimStyle()},
		piece{text: "?", style: keyStyle(), key: "?"},
		piece{text: " more", style: dimStyle()},
	)
}

// wantsPanel is whether the screen is the panel's: a navigatr, a prompt, the
// sheet, or a layer's full list.
func (m *Model) wantsPanel() bool {
	return m.nav != nil || m.help || m.prompt != nil || m.expanded
}

// noted is whether a message or note holds the bar's lines, so the keys are
// not drawn: in bar style, and not while the panel shows.
func (m *Model) noted() bool {
	return m.Bar && !m.wantsPanel() && (m.msg != "" || m.info != "")
}

// clearNote takes the message and the note off the bar, so the keys come back.
func (m *Model) clearNote() {
	m.msg = ""
	m.info = ""
}

// ownLayer is the float the overlay runs in; nil when it has none (a test, or
// run by hand).
func (m *Model) ownLayer() *view.Layer {
	if m.view == nil || m.ctx.Self == "" {
		return nil
	}
	_, l := m.view.Locate(m.ctx.Self)
	if l == nil || l.Tiled() {
		return nil
	}
	return l
}

// defaultBarBounds are the bar's bounds when the launcher gives none (an older
// launcher, or the binary run by hand): the default bar_height, 0.12, along
// the bottom of the tab.
func defaultBarBounds() []float64 {
	return []float64{0, 0.88, 1, 0.12}
}

// barBounds are the bar's bounds: the launcher's (DZ_BAR_BOUNDS), which the
// float has while the bar shows and goes back to after the panel.
func (m *Model) barBounds() []float64 {
	if m.BarBounds != nil {
		return m.BarBounds
	}
	return defaultBarBounds()
}

// resize moves the overlay's own float to bounds.
func (m *Model) resize(bounds []float64) error {
	l := m.ownLayer()
	if l == nil {
		return nil
	}
	_, err := m.ctx.Client.Call("session.resize_layer", map[string]any{"layer_id": l.LayerID, "bounds": bounds})
	return err
}

// sync resizes the float when the screen needs the other size: the panel for
// a navigatr, prompt, sheet or full list, the bar again after. Bar style only.
func (m *Model) sync() {
	if !m.Bar || m.Done {
		return
	}
	want := m.wantsPanel()
	if want == m.panelOn {
		return
	}
	bounds := actions.CenteredFloat
	if !want {
		bounds = m.barBounds()
	}
	if err := m.resize(bounds); err != nil {
		m.note(err)
		return
	}
	m.panelOn = want
}

// note puts err on the message line, if there is one.
func (m *Model) note(err error) {
	if err != nil {
		m.msg = oneLine(err.Error())
	}
}

// barSegs are the keys of the screen: the root's search, go to, layers and
// tools, or the layer's items, narrowed and ranked by the filter.
func (m *Model) barSegs() []barSeg {
	var segs []barSeg
	if m.layer != nil {
		for _, it := range m.layer.Items {
			segs = append(segs, barSeg{it.Key, it.Desc})
		}
	} else {
		segs = append(segs, barSeg{"/", "search"}, barSeg{"j", "places"}, barSeg{"a", "agents"}, barSeg{"tab", "back"})
		for _, l := range m.root.Layers {
			segs = append(segs, barSeg{l.Key, l.Title})
		}
		for _, it := range m.root.Tools {
			// A tool's split key is in the panel; the bar keeps the toggles.
			if !strings.HasSuffix(it.Desc, " in a split") {
				segs = append(segs, barSeg{it.Key, it.Desc})
			}
		}
	}
	rows := make([]row, len(segs))
	for i, s := range segs {
		rows[i] = row{key: s.key, label: s.label}
	}
	var kept []barSeg
	for _, r := range m.matching(rows) {
		kept = append(kept, barSeg{r.key, r.label})
	}
	return kept
}

// segsWidth is the width of segs on one line, with barSep between them.
func segsWidth(segs []barSeg) int {
	w := 0
	for i, s := range segs {
		if i > 0 {
			w += lipgloss.Width(barSep)
		}
		w += lipgloss.Width(s.key) + 1 + lipgloss.Width(s.label)
	}
	return w
}

// barHead is the breadcrumb and the filter, then the divider. A breadcrumb
// longer than half the bar loses its left end.
func (m *Model) barHead(avail int) []piece {
	crumb := m.crumb()
	if m.filtering || m.filter != "" {
		crumb += " /" + m.filter
		if m.filtering {
			crumb += "█"
		}
	}
	if w := avail / 2; lipgloss.Width(crumb) > w {
		crumb = "…" + cutLeft(crumb, w-1)
	}
	return []piece{{text: crumb, style: accentStyle()}, {text: " │ ", style: dimStyle()}}
}

// barTop is the first row of the keys: the row under the rule, or row 0 when
// the float is one row high and has no rule.
func (m *Model) barTop() int {
	if m.height >= 2 {
		return 1
	}
	return 0
}

// barKeyRows is how many rows of keys the float has: all of its rows but the
// rule.
func (m *Model) barKeyRows() int {
	return max(m.height-m.barTop(), 0)
}

// barLines lays the bar's text out in as many lines as the float has key rows,
// avail columns wide. The first line starts with the breadcrumb. A key is
// never split: the keys that do not fit go to the next line, and what does not
// fit on the last one ends it with "…  ? more". While a message is on the
// message line it takes the lines, and the breadcrumb and keys come back when
// it clears.
func (m *Model) barLines(avail int) [][]piece {
	maxLines := m.barKeyRows()
	if maxLines == 0 {
		return nil
	}
	if m.msg != "" || m.info != "" {
		return m.barNote(avail, maxLines)
	}
	head := m.barHead(avail)
	base := func(li int) int {
		if li == 0 {
			return pieceWidth(head)
		}
		return 0
	}
	segs := m.barSegs()
	lines := [][]barSeg{nil}
	more := false
	for i := 0; i < len(segs); i++ {
		li := len(lines) - 1
		if try := append(lines[li], segs[i]); base(li)+segsWidth(try) <= avail {
			lines[li] = try
			continue
		}
		if len(lines) < maxLines {
			lines = append(lines, nil)
			i--
			continue
		}
		more = true
		break
	}
	last := len(lines) - 1
	if more {
		for len(lines[last]) > 0 && base(last)+segsWidth(lines[last])+pieceWidth(barMore(true)) > avail {
			lines[last] = lines[last][:len(lines[last])-1]
		}
	}
	out := make([][]piece, len(lines))
	for li, segs := range lines {
		var ps []piece
		if li == 0 {
			ps = append(ps, head...)
		}
		for j, s := range segs {
			if j > 0 {
				ps = append(ps, piece{text: barSep, style: dimStyle()})
			}
			ps = append(ps, s.pieces()...)
		}
		if more && li == last {
			ps = append(ps, barMore(len(segs) > 0)...)
		}
		out[li] = ps
	}
	return out
}

// barNote is the bar while a message is on the message line: the message,
// word-wrapped over the lines, in its colour (an error in the error colour).
// A message longer than that is cut at the end.
func (m *Model) barNote(avail, maxLines int) [][]piece {
	text, style := m.msg, errorStyle()
	if text == "" {
		text, style = m.info, infoStyle()
	}
	ls := strings.Split(ansi.Wrap(text, max(avail, 1), " "), "\n")
	if len(ls) > maxLines {
		ls = append(ls[:maxLines-1], strings.Join(ls[maxLines-1:], " "))
	}
	out := make([][]piece, len(ls))
	for i, l := range ls {
		out[i] = []piece{{text: ansi.Truncate(l, avail, "…"), style: style}}
	}
	return out
}

// barView draws the bar: the top rule when the float has two rows or more, then
// the lines of barLines, each as wide as the float.
func (m *Model) barView() string {
	var out []string
	if m.barTop() == 1 {
		out = append(out, borderStyle().Render(strings.Repeat("─", m.width)))
	}
	lines := m.barLines(max(m.width-2, 0))
	for i := 0; i < m.barKeyRows(); i++ {
		s := ""
		if i < len(lines) {
			for _, p := range lines[i] {
				s += p.style.Render(p.text)
			}
		}
		s = ansi.Truncate(" "+s, m.width, "")
		out = append(out, s+strings.Repeat(" ", max(m.width-lipgloss.Width(s), 0)))
	}
	pal := theme.Current()
	for i, l := range out {
		out[i] = pal.Paint(l)
	}
	return strings.Join(out, "\n")
}

// barClick runs the key drawn at (x, y) in the bar, as a tap on a key does.
// The rule is inert; the bar has no margin for a tap to miss in, so a column
// is one of the bar's pieces or nothing.
func (m *Model) barClick(x, y int) tea.Cmd {
	li := y - m.barTop()
	if li < 0 || li >= m.barKeyRows() {
		return nil
	}
	lines := m.barLines(max(m.width-2, 0))
	if li >= len(lines) {
		return nil
	}
	k := keyAt(lines[li], x-1)
	if k == "" {
		return nil
	}
	m.filtering = false
	return m.key(k, tea.KeyMsg{})
}

// keyAt is the key of the piece drawn at column x of a bar line, or "".
func keyAt(ps []piece, x int) string {
	col := 0
	for _, p := range ps {
		w := lipgloss.Width(p.text)
		if x >= col && x < col+w {
			return p.key
		}
		col += w
	}
	return ""
}
