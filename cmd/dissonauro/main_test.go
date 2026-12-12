package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/lthiagol/dissonauro/internal/icons"
	"github.com/lthiagol/dissonauro/internal/theme"
)

func TestUseIcons(t *testing.T) {
	defer icons.Use("nerd")
	cases := []struct {
		flag, env, want string
		bad             bool
	}{
		{"", "", icons.Nerd[icons.Idle], false},
		{"plain", "", "○", false},
		{"", "plain", "○", false},
		{"nerd", "plain", icons.Nerd[icons.Idle], false},
		{"emoji", "", "", true},
		{"", "emoji", "", true},
	}
	for _, c := range cases {
		icons.Use("nerd")
		if c.flag == "" && c.env == "" {
			icons.Use("plain") // the default must switch back to nerd
		}
		err := useIcons(c.flag, c.env)
		if (err != nil) != c.bad {
			t.Errorf("useIcons(%q, %q): %v", c.flag, c.env, err)
			continue
		}
		if !c.bad && icons.State(icons.Idle) != c.want {
			t.Errorf("useIcons(%q, %q): idle is %q, want %q", c.flag, c.env, icons.State(icons.Idle), c.want)
		}
	}
}

func TestUseTheme(t *testing.T) {
	defer theme.Use("macchiato")
	cases := []struct {
		flag, env string
		want      theme.Palette
		bad       bool
	}{
		{"", "", theme.Macchiato, false},
		{"terminal", "", theme.Terminal, false},
		{"", "terminal", theme.Terminal, false},
		{"macchiato", "terminal", theme.Macchiato, false},
		{"neon", "", theme.Macchiato, true},
		{"", "neon", theme.Macchiato, true},
	}
	for _, c := range cases {
		theme.Use("macchiato")
		err := useTheme(c.flag, c.env)
		if (err != nil) != c.bad {
			t.Errorf("useTheme(%q, %q): %v", c.flag, c.env, err)
			continue
		}
		if !c.bad && theme.Current() != c.want {
			t.Errorf("useTheme(%q, %q): palette %q, want %q", c.flag, c.env, theme.Current().Key, c.want.Key)
		}
	}
	if err := useTheme("neon", ""); err == nil || err.Error() != `unknown theme "neon" (want macchiato or terminal)` {
		t.Errorf("err %v", err)
	}
}

func TestAllOptionsNoReload(t *testing.T) {
	t.Setenv("DZ_NO_RELOAD", "")
	t.Setenv("DZ_BASE_URL", "")
	o, err := allOptions(false, false, true, "", "")
	if err != nil || !slices.Equal(o.Env, []string{"DZ_NO_RELOAD=1"}) {
		t.Errorf("env %v, err %v", o.Env, err)
	}
	if o, _ := allOptions(false, false, false, "", ""); len(o.Env) != 0 {
		t.Errorf("env %v without --no-reload", o.Env)
	}
}

func TestAllOptionsConfigDir(t *testing.T) {
	if _, err := allOptions(false, false, false, "/tmp/x", ""); err == nil || err.Error() != "--config-dir cannot be used with --all" {
		t.Errorf("err %v", err)
	}
}

func TestLastPlaceDirWritable(t *testing.T) {
	dir := t.TempDir() + "/state"
	if got, note := lastPlaceDir(dir); got != dir || note != "" {
		t.Errorf("lastPlaceDir: %q, %q; want %q and no note", got, note, dir)
	}
}

func TestLastPlaceDirUnwritableShowsANoteAndTurnsHistoryOff(t *testing.T) {
	// A file where the dir should be: the overlay runs with history off.
	file := t.TempDir() + "/file"
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got, note := lastPlaceDir(file)
	if got != "" {
		t.Errorf("dir %q, want none", got)
	}
	if !strings.HasPrefix(note, "could not save the last place") {
		t.Errorf("note %q", note)
	}
}

func TestJoinNotes(t *testing.T) {
	cases := []struct{ a, b, want string }{
		{"", "", ""},
		{"version", "", "version"},
		{"", "history", "history"},
		{"version", "history", "version; history"},
	}
	for _, c := range cases {
		if got := joinNotes(c.a, c.b); got != c.want {
			t.Errorf("joinNotes(%q, %q) = %q, want %q", c.a, c.b, got, c.want)
		}
	}
}
