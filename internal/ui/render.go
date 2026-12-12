package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/lthiagol/dissonauro/internal/fuzzy"
	"github.com/lthiagol/dissonauro/internal/icons"
	"github.com/lthiagol/dissonauro/internal/layers"
	"github.com/lthiagol/dissonauro/internal/theme"
)

// The styles of the palette's roles, read as each piece is drawn: the theme
// is chosen before the first screen (theme.Use).

func keyStyle() lipgloss.Style     { return theme.Fg(theme.Current().Key) }
func accentStyle() lipgloss.Style  { return theme.Fg(theme.Current().Accent) }
func headingStyle() lipgloss.Style { return theme.Fg(theme.Current().Heading).Bold(true) }
func dimStyle() lipgloss.Style     { return theme.Fg(theme.Current().Dim) }
func borderStyle() lipgloss.Style  { return theme.Fg(theme.Current().Border) }
func errorStyle() lipgloss.Style   { return theme.Fg(theme.Current().Error) }
func infoStyle() lipgloss.Style    { return theme.Fg(theme.Current().Info) }

// stateStyle colours an agent state's symbol.
func stateStyle(state string) lipgloss.Style { return theme.Fg(theme.Current().StateColour(state)) }

// row is one line of a list: key, label and hint in aligned columns.
type row struct {
	key, label, hint string
	// also are more keys and words the filter matches (a tool's split key).
	also []string
}

// rank is how well the row matches q: its best score over its key, label,
// hint and also words; ok is false when none of them matches.
func (r row) rank(q string) (score int, ok bool) {
	if q == "" {
		return 0, true
	}
	for _, s := range append([]string{r.key, r.label, r.hint}, r.also...) {
		if m, hit := fuzzy.Find(q, s); hit && (!ok || m.Score > score) {
			score, ok = m.Score, true
		}
	}
	return score, ok
}

// matching are the rows the filter keeps: best first while filtering, ties in
// their order.
func (m *Model) matching(rs []row) []row {
	type ranked struct {
		row   row
		score int
	}
	var hits []ranked
	for _, r := range rs {
		if score, ok := r.rank(m.filter); ok {
			hits = append(hits, ranked{r, score})
		}
	}
	if m.filter != "" {
		sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	}
	out := make([]row, len(hits))
	for i, h := range hits {
		out[i] = h.row
	}
	return out
}

// section is a heading and its rows; one with no rows is not drawn.
type section struct {
	title string
	rows  []row
}

func (m *Model) sections() []section {
	if m.layer != nil {
		// Items are grouped by section, in the order each section first comes.
		var out []section
		at := map[string]int{}
		for _, it := range m.layer.Items {
			i, ok := at[it.Section]
			if !ok {
				i = len(out)
				at[it.Section] = i
				out = append(out, section{title: it.Section})
			}
			r := row{key: it.Key, label: it.Desc}
			r.hint = m.itemHint(it)
			out[i].rows = append(out[i].rows, r)
		}
		return out
	}
	var ls, ts []row
	for _, l := range m.root.Layers {
		ls = append(ls, row{key: l.Key, label: icons.Prefix(l.ID) + l.Title, hint: l.Hint})
	}
	tools := m.root.Tools
	for i := 0; i < len(tools); i++ {
		r := row{key: tools[i].Key, label: icons.Prefix(tools[i].Desc) + tools[i].Desc}
		if tools[i].Hint != nil {
			r.hint = tools[i].Hint()
		}
		// A tool and its split variant share a row, as in managr.
		if i+1 < len(tools) && tools[i+1].Desc == tools[i].Desc+" in a split" {
			r.hint = tools[i+1].Key + " in a split"
			r.also = []string{tools[i+1].Key}
			i++
		}
		ts = append(ts, r)
	}
	sessions, agents := m.rootHints()
	goTo := []row{{key: "j", label: icons.Prefix("places") + "places", hint: sessions},
		{key: "a", label: icons.Prefix("agents") + "agents", hint: agents},
		{key: "tab", label: icons.Prefix("back") + "back", hint: m.backHint()}}
	return []section{{"go to", goTo}, {"layers", ls}, {"tools", ts}}
}

// line is one line inside the frame. key is the key of the row drawn on it,
// so a click on the line does what that key does; "" for anything else.
type line struct {
	text, key string
	// row is the navigatr row drawn on it, for a tap.
	row string
}

// body is the scrolling part of the screen, fitted to the frame.
func (m *Model) body() []line {
	if m.nav != nil {
		return m.navLines()
	}
	if m.help {
		return m.helpLines()
	}
	return m.sectionLines(m.sections())
}

// sectionLines draws the rows of secs that match the filter, each section
// under its heading; a section with no matching row is not drawn.
func (m *Model) sectionLines(secs []section) []line {
	cw := m.contentWidth()
	labelW := 0
	for _, s := range secs {
		for _, r := range s.rows {
			labelW = max(labelW, lipgloss.Width(r.label))
		}
	}
	var lines []line
	for _, s := range secs {
		var rows []line
		for _, r := range m.matching(s.rows) {
			rows = append(rows, line{text: fitRow(r, labelW, cw), key: r.key})
		}
		if len(rows) == 0 {
			continue
		}
		if len(lines) > 0 {
			lines = append(lines, line{})
		}
		if s.title != "" {
			lines = append(lines, line{text: headingStyle().Render(cut(s.title, cw))})
		}
		lines = append(lines, rows...)
	}
	if len(lines) == 0 && m.filter != "" {
		lines = append(lines, line{text: dimStyle().Render(cut("nothing matches", cw))})
	}
	return lines
}

// fitRow draws a row in cw columns. What does not fit goes in managr's
// order: the hint by whole phrases, then the label by whole words; nothing is
// cut mid-word or with an ellipsis.
func fitRow(r row, labelW, cw int) string {
	label, hint := r.label, r.hint
	width := func() int {
		w := lipgloss.Width(r.key) + 2 + lipgloss.Width(label)
		if hint != "" {
			w = lipgloss.Width(r.key) + 2 + labelW + 2 + lipgloss.Width(hint)
		}
		return w
	}
	if width() > cw {
		hint = longestPrefix(phrases(r.hint), func(h string) bool {
			return lipgloss.Width(r.key)+2+labelW+2+lipgloss.Width(h) <= cw
		})
	}
	if width() > cw {
		label = longestPrefix(words(r.label), func(l string) bool {
			return lipgloss.Width(r.key)+2+lipgloss.Width(l) <= cw
		})
	}
	s := keyStyle().Render(r.key) + "  " + label
	if hint != "" {
		s += strings.Repeat(" ", labelW-lipgloss.Width(label)) + "  " + dimStyle().Render(hint)
	}
	return ansi.Truncate(s, cw, "")
}

// phrases are the prefixes of a hint that end at a comma or an " and ".
func phrases(s string) []string {
	var ps []string
	for i := range s {
		if strings.HasPrefix(s[i:], ", ") || strings.HasPrefix(s[i:], " and ") {
			ps = append(ps, s[:i])
		}
	}
	return append(ps, s)
}

// words are the prefixes of s that end at a space.
func words(s string) []string {
	var ws []string
	for i := range s {
		if s[i] == ' ' {
			ws = append(ws, s[:i])
		}
	}
	return append(ws, s)
}

// longestPrefix is the longest of the ascending prefixes that fits, or "".
func longestPrefix(prefixes []string, fits func(string) bool) string {
	best := ""
	for _, p := range prefixes {
		if fits(p) {
			best = p
		}
	}
	return best
}

func cut(s string, w int) string { return ansi.Truncate(s, max(w, 0), "") }

// header is the fixed part above the list: the root's context line and a
// blank line, or a layer's hint.
func (m *Model) header() []string {
	cw := m.contentWidth()
	if m.help || (m.nav != nil && !m.nav.search) {
		return nil
	}
	if m.layer != nil {
		if h := longestPrefix(phrases(m.layer.Hint), func(h string) bool { return lipgloss.Width(h) <= cw }); h != "" {
			return []string{dimStyle().Render(h), ""}
		}
		return nil
	}
	if c := m.contextLine(cw); c != "" {
		return []string{c, ""}
	}
	return nil
}

// contextLine is `session › tab › pane` of the target, giving up parts whole
// from the right; no line when the session alone does not fit.
func (m *Model) contextLine(cw int) string {
	if m.view == nil {
		return ""
	}
	parts := []string{m.view.Label}
	if w, _ := m.view.Locate(m.ctx.Target); w != nil {
		parts = append(parts, w.Label)
		if b := m.targetBlock(); b != nil {
			parts = append(parts, b.Label)
		}
	}
	for n := len(parts); n > 0; n-- {
		if s := strings.Join(parts[:n], " › "); lipgloss.Width(s) <= cw && parts[0] != "" {
			return s
		}
	}
	return ""
}

// footer names the keys that work on this screen.
func (m *Model) footer() []string {
	switch {
	case m.prompt != nil && m.prompt.item.Ask == layers.AskConfirm:
		return []string{"y yes", "n no"}
	case m.prompt != nil:
		return []string{"enter run", "esc cancel"}
	case m.filtering:
		return []string{"enter keep", "esc clear"}
	}
	esc := "esc close"
	back := !m.onRoot() || m.expanded
	if m.filter != "" {
		esc = "esc clear filter"
	} else if back {
		esc = "esc back"
	}
	f := []string{esc}
	if back {
		f = append(f, "⌫ back")
	}
	// On the root, / opens the search; elsewhere it filters the list.
	slash := "/ filter"
	if m.onRoot() {
		slash = "/ search"
	}
	return append(f, slash, "ctrl+c close")
}

// tail is what goes under the list: the filter and the message.
func (m *Model) tail() []string {
	cw := m.contentWidth()
	var t []string
	if m.filtering || m.filter != "" {
		cursor := ""
		if m.filtering {
			cursor = "█"
		}
		t = append(t, cutLeft("/"+m.filter+cursor, cw))
	}
	return append(t, m.msgLines()...)
}

// msgLines is the message line, word-wrapped to the frame so every word is on
// screen: one string per row it takes. A word wider than the frame is broken
// where the row ends. An error is drawn in the error colour, a note in the
// info one.
func (m *Model) msgLines() []string {
	text, style := m.msg, errorStyle()
	if text == "" {
		text, style = m.info, infoStyle()
	}
	if text == "" {
		return nil
	}
	var ls []string
	for _, s := range strings.Split(ansi.Wrap(text, m.contentWidth(), " "), "\n") {
		ls = append(ls, style.Render(s))
	}
	return ls
}

// cutLeft keeps the end of s, where the user is typing.
func cutLeft(s string, w int) string {
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r)) > w {
		r = r[1:]
	}
	return string(r)
}

func (m *Model) contentWidth() int { return max(m.width-4, 0) }

// budget is how many list rows fit between the chrome.
func (m *Model) budget() int {
	return max(m.height-2-len(m.header())-len(m.tail()), 0)
}

func (m *Model) promptLines() []string {
	cw := m.contentWidth()
	p := m.prompt
	if p.item.Ask == layers.AskConfirm {
		return []string{cut(p.item.Prompt+" (y/n)", cw)}
	}
	return []string{cut(p.item.Prompt, cw), "", cutLeft("> "+string(p.value)+"█", cw)}
}

func plain(ss []string) []line {
	ls := make([]line, len(ss))
	for i, s := range ss {
		ls[i] = line{text: s}
	}
	return ls
}

// inside is the height-2 lines between the borders and the list position for
// the bottom border. View draws it and a click is looked up in it, so what
// is hit is what was drawn.
func (m *Model) inside() ([]line, string) {
	lines := plain(m.header())
	pos := ""
	if m.prompt != nil {
		lines = append(lines, plain(m.promptLines())...)
		if m.msg != "" {
			lines = append(lines, line{})
			lines = append(lines, plain(m.msgLines())...)
		}
	} else {
		body := m.body()
		b := m.budget()
		end := min(m.offset+b, len(body))
		lines = append(lines, body[min(m.offset, end):end]...)
		for len(lines) < m.height-2-len(m.tail()) {
			lines = append(lines, line{})
		}
		lines = append(lines, plain(m.tail())...)
		if len(body) > b {
			pos = fmt.Sprintf("%d/%d", end, len(body))
		}
	}
	for len(lines) < m.height-2 {
		lines = append(lines, line{})
	}
	return lines[:m.height-2], pos
}

func (m *Model) View() string {
	if m.width < 4 {
		return ""
	}
	if m.Bar && !m.wantsPanel() {
		return m.barView()
	}
	if m.height < 2 {
		return ""
	}
	lines, pos := m.inside()

	out := []string{m.topBorder(m.crumb())}
	cw := m.contentWidth()
	side := borderStyle().Render("│")
	for _, ln := range lines {
		l := ansi.Truncate(ln.text, cw, "")
		out = append(out, side+" "+l+strings.Repeat(" ", cw-lipgloss.Width(l))+" "+side)
	}
	out = append(out, m.bottomBorder(pos))
	pal := theme.Current()
	for i, l := range out {
		out[i] = pal.Paint(l)
	}
	return strings.Join(out, "\n")
}

// crumb is the screen's path, drawn in the top border.
func (m *Model) crumb() string {
	switch {
	case m.nav != nil && m.nav.pick != nil:
		return "dissonauro › " + m.nav.pick.title
	case m.nav != nil && m.nav.agents:
		return "dissonauro › agents"
	case m.nav != nil && m.nav.search:
		return "dissonauro › search"
	case m.nav != nil:
		return "dissonauro › places"
	case m.help:
		return "dissonauro › keys"
	case m.layer != nil:
		return "dissonauro › " + m.layer.Title
	}
	return "dissonauro"
}

// topBorder is the frame's top with the path in it, `╭─ dissonauro › panes ─╮`.
// A path too long for the frame loses its left end to a "…".
func (m *Model) topBorder(path string) string {
	frame := borderStyle()
	inner := m.width - 2
	room := inner - 3
	if room <= 0 {
		return frame.Render("╭" + strings.Repeat("─", inner) + "╮")
	}
	if lipgloss.Width(path) > room {
		path = "…" + cutLeft(path, room-1)
	}
	rest := inner - 3 - lipgloss.Width(path)
	return frame.Render("╭─ ") + accentStyle().Render(path) + frame.Render(" "+strings.Repeat("─", rest)+"╮")
}

// shownFooter is the footer parts that fit beside right in the bottom border.
func (m *Model) shownFooter(right string) []string {
	f := m.footer()
	for n := len(f); n > 0; n-- {
		s := "─ " + strings.Join(f[:n], " · ") + " "
		if lipgloss.Width(s)+lipgloss.Width(right) <= m.width-2 {
			return f[:n]
		}
	}
	return nil
}

// posRight is the right end of the bottom border: the position, if any.
func (m *Model) posRight(pos string) string {
	right := "─"
	if pos != "" {
		right = " " + pos + " ─"
	}
	if lipgloss.Width(right)+1 > m.width-2 {
		right = ""
	}
	return right
}

// footerAt is the key of the footer part drawn at column x, or "".
// The bottom border starts "╰─ ", parts are joined by " · ".
func (m *Model) footerAt(x int) string {
	_, pos := m.inside()
	col := 3
	for _, part := range m.shownFooter(m.posRight(pos)) {
		w := lipgloss.Width(part)
		if x >= col && x < col+w {
			return footerKey(part)
		}
		col += w + 3
	}
	return ""
}

// footerKey is the key a footer part names: its first word.
func footerKey(part string) string {
	k, _, _ := strings.Cut(part, " ")
	if k == "⌫" {
		return "backspace"
	}
	return k
}

// bottomBorder holds the footer on the left and the position on the right;
// footer parts go from the right when they do not fit. The frame is drawn in
// the border colour, the words in the dim one.
func (m *Model) bottomBorder(pos string) string {
	inner := m.width - 2
	right := m.posRight(pos)
	f := m.shownFooter(right)
	frame := borderStyle()
	left := ""
	s := frame.Render("╰")
	if len(f) > 0 {
		left = "─ " + strings.Join(f, " · ") + " "
		s += frame.Render("─ ") + dimStyle().Render(strings.Join(f, " · ")) + frame.Render(" ")
	}
	fill := max(inner-lipgloss.Width(left)-lipgloss.Width(right), 0)
	s += frame.Render(strings.Repeat("─", fill))
	switch {
	case right == "":
	case pos != "":
		s += dimStyle().Render(" "+pos+" ") + frame.Render("─")
	default:
		s += frame.Render("─")
	}
	return s + frame.Render("╯")
}
