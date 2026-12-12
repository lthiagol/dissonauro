package main

import (
	"slices"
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
