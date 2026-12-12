package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/lthiagol/dissonauro/internal/icons"
)

// nerd draws with the Nerd Font set for one test.
func nerd(t *testing.T) {
	t.Helper()
	icons.Use("nerd")
	t.Cleanup(func() { icons.Use("plain") })
}

func TestNerdRootIcons(t *testing.T) {
	nerd(t)
	m, _ := newModel(t, 90, 30)
	n := icons.Nerd
	has(t, m, "j  "+n["places"]+" places", "a  "+n["agents"]+" agents",
		"n  "+n["navigation"]+" navigation", "f  "+n["floats"]+" floats",
		"l  "+n["lazygit"]+" lazygit", "d  "+n["lazydocker"]+" lazydocker")
	has(t, m, "`  "+n["scratch"]+" scratch", "w  "+n["agent alerts"]+" agent alerts", "tab  "+n["back"]+" back")
	// The hints still line up: icons are one cell, as the layout measures.
	if c1, c2 := colOf(t, m, "move focus"), colOf(t, m, "split, close"); c1 != c2 {
		t.Errorf("hints at columns %d and %d", c1, c2)
	}
}

func TestNerdPlacesIcons(t *testing.T) {
	nerd(t)
	m, _ := placesModel(t, true)
	openPlaces(t, m)
	n := icons.Nerd
	has(t, m, n[icons.Server]+" local", n[icons.Sess]+" two", n[icons.Tab]+" code",
		n[icons.Pane]+" left", n[icons.Tab]+" logs · tail", n[icons.Working]+" claude-code", n[icons.Working]+"1")
}

func TestNerdAgentIcons(t *testing.T) {
	nerd(t)
	m, _ := placesModel(t, true)
	run(m, press(m, "a"), nil)
	has(t, m, icons.Nerd[icons.Blocked]+" claude-code", icons.Nerd[icons.Working]+" claude-code")
}

// colOf is the screen column where s starts, in cells.
func colOf(t *testing.T, m *Model, s string) int {
	t.Helper()
	for _, l := range strings.Split(ansi.Strip(m.View()), "\n") {
		if i := strings.Index(l, s); i >= 0 {
			return ansi.StringWidth(l[:i])
		}
	}
	t.Fatalf("no line has %q:\n%s", s, m.View())
	return -1
}
