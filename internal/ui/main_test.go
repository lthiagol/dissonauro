package ui

import (
	"os"
	"testing"

	"github.com/lthiagol/dissonauro/internal/icons"
	"github.com/lthiagol/dissonauro/internal/theme"
)

// The tests draw with the plain set, the look before Nerd Font icons;
// nerd_test.go switches to the nerd set where it checks the icons. They draw
// with the terminal's palette too, the look before Catppuccin: macchiato_test.go
// switches to Macchiato where it checks the colours.
func TestMain(m *testing.M) {
	icons.Use("plain")
	theme.Use("terminal")
	os.Exit(m.Run())
}
