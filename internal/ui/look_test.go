package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/lthiagol/dissonauro/internal/theme"
)

// truecolor draws with 24-bit colours for one test, as a terminal with them.
func truecolor(t *testing.T) {
	t.Helper()
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })
}

// drawn is the screen's inside lines, frame and colours taken out, trimmed.
func drawn(m *Model) []string {
	var ls []string
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	for _, l := range lines[1 : len(lines)-1] {
		ls = append(ls, strings.TrimSpace(strings.Trim(l, "│")))
	}
	return ls
}

func hasLine(ls []string, want string) bool {
	for _, l := range ls {
		if l == want {
			return true
		}
	}
	return false
}

func TestBreadcrumbNamesEveryScreen(t *testing.T) {
	m, _ := newModel(t, 90, 30)
	has(t, m, "╭─ dissonauro ─")
	press(m, "p")
	has(t, m, "╭─ dissonauro › panes ─")
	press(m, "esc", "esc")
	press(m, "j")
	has(t, m, "╭─ dissonauro › places ─")
	press(m, "esc")
	press(m, "a")
	has(t, m, "╭─ dissonauro › agents ─")
}

func TestBreadcrumbTruncatesFromTheLeft(t *testing.T) {
	m, _ := newModel(t, 20, 10)
	press(m, "p")
	has(t, m, "╭─ …")
	if !strings.Contains(m.View(), "╭─ …onauro › panes ╮") {
		t.Errorf("the end of the path is cut:\n%s", m.View())
	}
	for i, l := range strings.Split(ansi.Strip(m.View()), "\n") {
		if w := ansi.StringWidth(l); w != 20 {
			t.Errorf("line %d is %d wide: %q", i, w, l)
		}
	}
}

func TestLayerSectionsAreHeadedAndFilterKeepsThem(t *testing.T) {
	m, _ := newModel(t, 90, 30)
	press(m, "p")
	ls := drawn(m)
	for _, h := range []string{"split", "move", "size", "pane"} {
		if !hasLine(ls, h) {
			t.Errorf("no heading %q:\n%s", h, m.View())
		}
	}
	if !hasLine(ls, "size") || !hasLine(ls, "v  split right") {
		t.Errorf("rows are not under their headings:\n%s", m.View())
	}
	press(m, "/")
	typeText(m, "resize")
	ls = drawn(m)
	if !hasLine(ls, "size") || hasLine(ls, "split") || hasLine(ls, "pane") {
		t.Errorf("filter kept headings without matches:\n%s", m.View())
	}
}

func TestTapOnSectionHeadingDoesNothing(t *testing.T) {
	m, f := newModel(t, 90, 30)
	press(m, "p")
	if cmd := tap(m, 10, lineOf(t, m, "split")); cmd != nil {
		t.Error("tap on a heading gave a command")
	}
	if len(methods(f)) != 0 {
		t.Errorf("calls %v", methods(f))
	}
	has(t, m, "› panes")
}

func TestMacchiatoPaintsKeysAndTheWholeFloat(t *testing.T) {
	truecolor(t)
	useTheme(t, "macchiato")
	m, _ := newModel(t, 60, 12)
	press(m, "p")
	v := m.View()
	if !strings.Contains(v, "\x1b[38;2;198;160;246mv\x1b[0m") {
		t.Errorf("key v is not mauve:\n%q", v)
	}
	for i, l := range strings.Split(v, "\n") {
		if !strings.HasPrefix(l, "\x1b[38;2;202;211;245;48;2;36;39;58m") {
			t.Errorf("line %d does not start on the base background: %q", i, l)
		}
		if !strings.HasSuffix(l, "\x1b[0m") {
			t.Errorf("line %d does not end in a reset: %q", i, l)
		}
		if w := ansi.StringWidth(l); w != 60 {
			t.Errorf("line %d is %d wide", i, w)
		}
	}
	if !strings.Contains(v, "\x1b[38;2;91;96;120m") {
		t.Error("the frame is not drawn in the border colour")
	}
	if !strings.Contains(v, "\x1b[38;2;183;189;248mdissonauro › panes") {
		t.Error("the breadcrumb is not drawn in the accent colour")
	}
}

func TestMacchiatoAgentStatesAreColoured(t *testing.T) {
	truecolor(t)
	useTheme(t, "macchiato")
	m, _ := agentsModel(t, true)
	run(m, press(m, "a"), nil)
	v := m.View()
	// box's blocked agent is the first row: red, then the name.
	if !strings.Contains(v, "\x1b[38;2;237;135;150m◉") {
		t.Errorf("blocked is not red:\n%q", v)
	}
	if !strings.Contains(v, "\x1b[38;2;166;218;149m●") {
		t.Errorf("done is not green:\n%q", v)
	}
	if !strings.Contains(ansi.Strip(v), "◉ claude-code") {
		t.Errorf("the symbol moved off the name:\n%s", ansi.Strip(v))
	}
}

func TestMacchiatoHeadingIsBoldBlue(t *testing.T) {
	truecolor(t)
	useTheme(t, "macchiato")
	m, _ := newModel(t, 60, 30)
	// The blue is #8aadf4; lipgloss's conversion truncates its last channel to 243.
	if !strings.Contains(m.View(), "\x1b[1;38;2;138;173;243mlayers") {
		t.Errorf("layers heading is not bold blue:\n%q", m.View())
	}
}

func TestTerminalPaletteDrawsNoBackground(t *testing.T) {
	truecolor(t)
	useTheme(t, "terminal")
	m, _ := newModel(t, 60, 12)
	press(m, "p")
	v := m.View()
	if strings.Contains(v, "48;2;") || strings.Contains(v, "38;2;") {
		t.Errorf("terminal palette drew a hex colour:\n%q", v)
	}
	if !strings.Contains(v, "\x1b[35mv\x1b[0m") {
		t.Errorf("key v is not the terminal's magenta:\n%q", v)
	}
}

// useTheme draws with the named palette for one test.
func useTheme(t *testing.T, name string) {
	t.Helper()
	if err := theme.Use(name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { theme.Use("terminal") })
}
