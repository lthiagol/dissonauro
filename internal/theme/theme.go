// Package theme is the overlay's palettes: every colour it draws, by role
// (docs/overlay.md, "The look"). Two sets share the roles: Macchiato (the
// Catppuccin colours, the default) and Terminal (the terminal's ANSI colours,
// the look before palettes). The UI asks a role, never a literal colour; the
// palette is chosen once at start (Use), as the icon set is.
package theme

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/lthiagol/dissonauro/internal/icons"
)

// Palette maps roles to colours. A colour is "#rrggbb" or an ANSI index
// "0"–"15"; "" is the terminal's own colour, which draws nothing.
type Palette struct {
	// Key is a row's key and the numbers before rows; Accent the target's
	// underline and the breadcrumb.
	Key, Accent string
	// Heading is a section's title, Text the plain words, Dim the hints and
	// the footer, Border the frame.
	Heading, Text, Dim, Border string
	// Error is the message line; Info the note an action leaves on it when it
	// succeeds and the overlay stays.
	Error, Info string
	// Base is the background of the whole float; "" paints none.
	Base string
	// The agent states, as icons.Urgency names them.
	Blocked, StateError, Working, Done, Idle string
}

// Macchiato is Catppuccin Macchiato. The float is painted with Base, so it
// looks the same over any terminal theme.
var Macchiato = Palette{
	Key:        "#c6a0f6", // mauve
	Accent:     "#b7bdf8", // lavender
	Heading:    "#8aadf4", // blue
	Text:       "#cad3f5", // text
	Dim:        "#6e738d", // overlay0
	Border:     "#5b6078", // surface2
	Error:      "#ed8796", // red
	Info:       "#a6da95", // green
	Base:       "#24273a", // base
	Blocked:    "#ed8796", // red
	StateError: "#ee99a0", // maroon
	Working:    "#eed49f", // yellow
	Done:       "#a6da95", // green
	Idle:       "#6e738d", // overlay0
}

// Terminal is the terminal's ANSI palette, as the overlay drew before: the
// Rex theme applies, and no background is painted.
var Terminal = Palette{
	Key:    "5",
	Accent: "5",
	Dim:    "8",
	Border: "8",
	Error:  "1",
	Info:   "2",
}

var current = Macchiato

// Palettes are the palettes by the name --theme, DZ_THEME and setup take.
var Palettes = map[string]Palette{"macchiato": Macchiato, "terminal": Terminal}

// Use chooses the palette by name; called once at start.
func Use(name string) error {
	p, ok := Palettes[name]
	if !ok {
		return fmt.Errorf("unknown theme %q (want macchiato or terminal)", name)
	}
	current = p
	return nil
}

// Current is the palette in use.
func Current() Palette { return current }

// StateColour is the colour of an agent state's symbol; an unknown state gets
// idle's, as icons.State draws it.
func (p Palette) StateColour(state string) string {
	switch state {
	case icons.Blocked:
		return p.Blocked
	case icons.Error:
		return p.StateError
	case icons.Working:
		return p.Working
	case icons.Done:
		return p.Done
	}
	return p.Idle
}

// Fg is a style in colour c; "" is no colour.
func Fg(c string) lipgloss.Style {
	if c == "" {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(c))
}

const reset = "\x1b[0m"

// Paint draws one line of the screen on the palette's text colour and base
// background. A styled part ends with a reset that drops both, so they are
// set again after each reset; that makes the plain words, the spaces and the
// frame take them too. A line is painted whole, so it must be as wide as the
// frame. Nothing is added when the palette paints none, or the terminal has
// no colours.
func (p Palette) Paint(line string) string {
	base := lipgloss.NewStyle()
	if p.Text != "" {
		base = base.Foreground(lipgloss.Color(p.Text))
	}
	if p.Base != "" {
		base = base.Background(lipgloss.Color(p.Base))
	}
	// Rendering a probe gives the codes that start a style: the text in front
	// of the probe, which has no codes of its own.
	pre, _, _ := strings.Cut(base.Render("x"), "x")
	if pre == "" {
		return line
	}
	return pre + strings.ReplaceAll(line, reset, reset+pre) + reset
}
