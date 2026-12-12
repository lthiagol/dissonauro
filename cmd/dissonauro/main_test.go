package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lthiagol/dissonauro/internal/alert"
	"github.com/lthiagol/dissonauro/internal/history"
	"github.com/lthiagol/dissonauro/internal/icons"
	"github.com/lthiagol/dissonauro/internal/rex"
	"github.com/lthiagol/dissonauro/internal/theme"
	"github.com/lthiagol/dissonauro/internal/watch"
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

func TestUseStyle(t *testing.T) {
	cases := []struct{ flag, env, want string }{
		{"", "", "panel"},
		{"bar", "", "bar"},
		{"", "bar", "bar"},
		{"panel", "bar", "panel"},
	}
	for _, c := range cases {
		got, err := useStyle(c.flag, c.env)
		if err != nil || got != c.want {
			t.Errorf("useStyle(%q, %q) = %q, %v; want %q", c.flag, c.env, got, err, c.want)
		}
	}
	if _, err := useStyle("strip", ""); err == nil || err.Error() != `unknown style "strip" (want panel or bar)` {
		t.Errorf("err %v", err)
	}
	if _, err := useStyle("", "strip"); err == nil {
		t.Error("DZ_STYLE=strip was accepted")
	}
}

func TestParseBarBounds(t *testing.T) {
	got, err := parseBarBounds("0,0.8,1,0.2")
	if err != nil || !slices.Equal(got, []float64{0, 0.8, 1, 0.2}) {
		t.Errorf("parseBarBounds = %v, %v", got, err)
	}
	if got, err := parseBarBounds(""); got != nil || err != nil {
		t.Errorf("empty = %v, %v; want none", got, err)
	}
	for _, bad := range []string{"0,0.8,1", "0,0.8,1,x", "0,0.8,1,0", "0,NaN,1,0.2", "0,0.8,1,Inf"} {
		if _, err := parseBarBounds(bad); err == nil {
			t.Errorf("parseBarBounds(%q) was accepted", bad)
		}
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

// The sync's calls on this server never start one: a stopped server is an
// error, as update --all reads it. Calls on the other hosts keep rex's default.
func TestHostsSyncLocalCallsDoNotAutostart(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "argv")
	// A stand-in rex on PATH: it logs its arguments, one call per line, and
	// answers the calls the sync makes. It never runs the real rex.
	script := "#!/bin/sh\n" +
		"printf '%s|' \"$@\" >> '" + log + "'\necho >> '" + log + "'\n" +
		"case \"$*\" in\n" +
		"*server.status*) echo '{\"host_id\":\"local-id\"}' ;;\n" +
		"*hosts.list*) echo '{\"hosts\":[]}' ;;\n" +
		"*) echo '{}' ;;\n" +
		"esac\n"
	if err := os.WriteFile(filepath.Join(dir, "rex"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	hosts := filepath.Join(dir, "hosts")
	if err := os.WriteFile(hosts, []byte("box unix://b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("REX_SERVER", "")
	if code := runHosts([]string{"sync", "--hosts-file", hosts}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if lines[0] != "--autostart=false|api|call|server.status|" {
		t.Errorf("first call %q, want this server's status without autostart", lines[0])
	}
	for _, l := range lines {
		if !strings.HasPrefix(l, "-S|") && !strings.HasPrefix(l, "--autostart=false|") {
			t.Errorf("local call %q starts a server", l)
		}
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

func TestParseStates(t *testing.T) {
	got, err := parseStates("blocked, done")
	if err != nil || len(got) != 2 || got[0] != "blocked" || got[1] != "done" {
		t.Errorf("states %v, err %v", got, err)
	}
	if _, err := parseStates("blocked,sleeping"); err == nil {
		t.Errorf("an unknown state was taken")
	}
}

func TestPick(t *testing.T) {
	cases := []struct{ flag, env, want string }{
		{"plain", "nerd", "plain"},
		{"", "terminal", "terminal"},
		{"", "", "macchiato"},
	}
	for _, c := range cases {
		if got := pick(c.flag, c.env, "macchiato"); got != c.want {
			t.Errorf("pick(%q, %q): %q, want %q", c.flag, c.env, got, c.want)
		}
	}
}

// The watcher the overlay controls draws its alert floats with the overlay's look.
func TestAlertControlCarriesTheLook(t *testing.T) {
	c, err := alertControl(t.TempDir(), "terminal", "plain")
	if err != nil {
		t.Fatal(err)
	}
	if c.Theme != "terminal" || c.Icons != "plain" {
		t.Errorf("control look %q %q, want terminal plain", c.Theme, c.Icons)
	}
}

// An alert jump is not a move in the last place: enter on the float leaves
// last.json as the overlay recorded it.
func TestAlertJumpLeavesLastPlaceAlone(t *testing.T) {
	dir := t.TempDir()
	left := history.Place{Server: history.LocalLabel, Session: "session:s0", Block: "b0"}
	arrived := history.Place{Server: history.LocalLabel, Session: "session:s1", Block: "b9"}
	if err := history.Record(dir, left, arrived); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(dir, history.File))
	if err != nil {
		t.Fatal(err)
	}
	const self, session = "block:alert", "session:s1"
	if err := watch.Push(dir, session, watch.Queued{Block: "b1", State: "blocked", Title: "build", Time: time.Now()}); err != nil {
		t.Fatal(err)
	}
	f := rex.NewFake()
	f.Responses["session.view"] = `{"session_id":"session:s1","windows":[
 {"window_id":"w1","layers":[{"kind":"tiled","blocks":[{"block_id":"block:alert"},{"block_id":"b1"}]}]}]}`
	m, err := alert.New(alertCtx(f, self), dir, session)
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	after, err := os.ReadFile(filepath.Join(dir, history.File))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("last.json changed by an alert jump:\nbefore %s\nafter  %s", before, after)
	}
}
