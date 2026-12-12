package theme

import (
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/lthiagol/dissonauro/internal/icons"
)

// truecolor draws with 24-bit colours for one test, as a terminal with them.
func truecolor(t *testing.T) {
	t.Helper()
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })
}

// fields are the palette's role names and colours.
func fields(p Palette) map[string]string {
	v := reflect.ValueOf(p)
	m := map[string]string{}
	for i := 0; i < v.NumField(); i++ {
		m[v.Type().Field(i).Name] = v.Field(i).String()
	}
	return m
}

// Terminal leaves these roles to the terminal: it draws them plain, as before.
var terminalPlain = []string{"Heading", "Text", "Base", "Blocked", "StateError", "Working", "Done", "Idle"}

func TestPalettesHaveEveryRole(t *testing.T) {
	for name, f := range map[string]map[string]string{"macchiato": fields(Macchiato), "terminal": fields(Terminal)} {
		for role, c := range f {
			plain := name == "terminal" && contains(terminalPlain, role)
			if (c == "") != plain {
				t.Errorf("%s %s = %q", name, role, c)
			}
		}
	}
	if Macchiato.Info != "#a6da95" || Terminal.Info != "2" {
		t.Errorf("info is not Macchiato green or terminal green: %q %q", Macchiato.Info, Terminal.Info)
	}
	if Macchiato.Key != "#c6a0f6" || Macchiato.Base != "#24273a" || Macchiato.Dim != "#6e738d" || Macchiato.Blocked != "#ed8796" {
		t.Errorf("macchiato roles are not the Catppuccin ones: %+v", Macchiato)
	}
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func TestStateColours(t *testing.T) {
	want := map[string]string{icons.Blocked: "#ed8796", icons.Error: "#ee99a0", icons.Working: "#eed49f", icons.Done: "#a6da95", icons.Idle: "#6e738d", "weird": "#6e738d"}
	for state, c := range want {
		if got := Macchiato.StateColour(state); got != c {
			t.Errorf("%s is %s, want %s", state, got, c)
		}
	}
	if got := Terminal.StateColour(icons.Blocked); got != "" {
		t.Errorf("terminal blocked is %q", got)
	}
}

func TestUse(t *testing.T) {
	defer Use("macchiato")
	if err := Use("emoji"); err == nil || err.Error() != `unknown theme "emoji" (want macchiato or terminal)` {
		t.Errorf("Use(emoji) = %v", err)
	}
	if Current() != Macchiato {
		t.Error("the default is not Macchiato")
	}
	if err := Use("terminal"); err != nil || Current() != Terminal {
		t.Errorf("terminal: %v", err)
	}
}

func TestPaintTerminalIsPlain(t *testing.T) {
	truecolor(t)
	if got := Terminal.Paint("a\x1b[0mb"); got != "a\x1b[0mb" {
		t.Errorf("terminal painted %q", got)
	}
}

func TestPaintSetsTheBackgroundAfterEveryReset(t *testing.T) {
	truecolor(t)
	bg := "48;2;36;39;58"
	got := Macchiato.Paint("x\x1b[1my\x1b[0mz")
	if !strings.HasPrefix(got, "\x1b[") || !strings.Contains(got, bg) {
		t.Fatalf("no background: %q", got)
	}
	if !strings.HasSuffix(got, "\x1b[0m") {
		t.Errorf("line does not end in a reset: %q", got)
	}
	if n := strings.Count(got, bg); n != 2 {
		t.Errorf("background set %d times, want 2 (at the start and after the one reset): %q", n, got)
	}
	if !strings.Contains(got, "\x1b[0m\x1b[38;2;202;211;245;48;2;36;39;58m") {
		t.Errorf("text colour is not set again after the reset: %q", got)
	}
}

func TestPaintWithoutColoursChangesNothing(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.Ascii)
	defer lipgloss.SetColorProfile(prev)
	if got := Macchiato.Paint("plain text"); got != "plain text" {
		t.Errorf("painted %q without colours", got)
	}
}
