package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lthiagol/dissonauro/internal/history"
	"github.com/lthiagol/dissonauro/internal/places"
)

// two.json's session and its other pane, which sits beside the target.
const (
	twoSession = "session:01a260ce-7a4c-74a4-b5ad-25a0a51e8b10"
	twoOther   = "block:01a260ce-7a70-7939-9621-26b45bb5027e"
)

// pressTab sends the tab key, which keyMsg does not spell out.
func pressTab(m *Model) tea.Cmd {
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	return cmd
}

func TestRootTabWithoutHistorySaysSo(t *testing.T) {
	m, f := newModel(t, 90, 30)
	m.ctx.StateDir = t.TempDir()
	if quits(pressTab(m)) {
		t.Error("tab closed the overlay with no place to go to")
	}
	has(t, m, "no previous place")
	if len(methods(f)) != 0 {
		t.Errorf("calls %v", methods(f))
	}
}

func TestRootTabGoesBackAndCloses(t *testing.T) {
	m, f := newModel(t, 90, 30)
	dir := t.TempDir()
	m.ctx.StateDir = dir
	if err := history.Record(dir,
		history.Place{Server: "local", Session: twoSession, Block: twoOther},
		history.Place{Server: "local", Session: twoSession, Block: target}); err != nil {
		t.Fatal(err)
	}
	f.Responses["session.list"] = `{"sessions":[{"session_id":"` + twoSession + `"}]}`
	if !quits(pressTab(m)) {
		t.Fatal("tab did not close the overlay")
	}
	focused := ""
	for _, c := range f.Calls {
		if c.Method == "session.focus_block" {
			focused, _ = c.Args["block_id"].(string)
		}
	}
	if focused != twoOther {
		t.Errorf("last focus %q, want %q: calls %v", focused, twoOther, methods(f))
	}
	ps, _ := history.Load(dir)
	if len(ps) != 2 || ps[0].Block != target || ps[1].Block != twoOther {
		t.Errorf("history %+v: tab must swap the two places", ps)
	}
}

func TestRootTabToAClosedPaneStaysOpen(t *testing.T) {
	m, f := newModel(t, 90, 30)
	dir := t.TempDir()
	m.ctx.StateDir = dir
	history.Record(dir,
		history.Place{Server: "local", Session: twoSession, Block: "block:gone"},
		history.Place{Server: "local", Session: twoSession, Block: target})
	f.Responses["session.list"] = `{"sessions":[{"session_id":"` + twoSession + `"}]}`
	if quits(pressTab(m)) {
		t.Error("tab closed the overlay although the place is gone")
	}
	has(t, m, "previous place is gone")
	if !strings.Contains(strings.Join(methods(f), " "), "session.list") {
		t.Errorf("calls %v", methods(f))
	}
}

func TestRootBacktickOpensTheScratchFloat(t *testing.T) {
	m, f := newModel(t, 90, 30)
	if !quits(press(m, "`")) {
		t.Fatal("` did not close the overlay")
	}
	// The cwd lookup comes first; the new float is the last call.
	if got := strings.Join(methods(f), " "); got != "block.method session.new_layer" {
		t.Fatalf("calls %s", got)
	}
	layout, _ := f.Calls[len(f.Calls)-1].Args["layout"].(map[string]any)
	block, _ := layout["block"].(map[string]any)
	if block["label"] != "dz:scratch" {
		t.Errorf("layout %v", layout)
	}
}

// recordBack is a history in which the last move left twoOther for target, so
// tab from target goes back to twoOther.
func recordBack(t *testing.T, m *Model) string {
	t.Helper()
	dir := t.TempDir()
	m.ctx.StateDir = dir
	if err := history.Record(dir,
		history.Place{Server: "local", Session: twoSession, Block: twoOther},
		history.Place{Server: "local", Session: twoSession, Block: target}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRootBackRowNamesThePreviousPane(t *testing.T) {
	m, _ := newModel(t, 90, 30)
	recordBack(t, m)
	m.hints = &navigatr{servers: []serverSlot{{loaded: true, data: places.Server{Label: "local",
		Sessions: []places.Session{{ID: twoSession, Windows: []places.Window{{Panes: []places.Pane{
			{BlockID: twoOther, Label: "shell", Title: "logs"}}}}}}}}}}
	y := lineOf(t, m, "tab  back")
	if line := strings.Split(m.View(), "\n")[y]; !strings.Contains(line, "logs") {
		t.Errorf("back row %q does not name the previous pane", line)
	}
}

func TestRootTabRowTapGoesBack(t *testing.T) {
	m, f := newModel(t, 90, 30)
	recordBack(t, m)
	f.Responses["session.list"] = `{"sessions":[{"session_id":"` + twoSession + `"}]}`
	if !quits(tap(m, 20, lineOf(t, m, "tab  back"))) {
		t.Fatal("tap on the back row did not close the overlay")
	}
	if got := methods(f); got[len(got)-1] != "session.focus_block" {
		t.Errorf("calls %v: the back row must focus the previous pane", got)
	}
}

func TestRootScratchRowTapOpensTheFloat(t *testing.T) {
	m, f := newModel(t, 90, 30)
	if !quits(tap(m, 20, lineOf(t, m, "scratch"))) {
		t.Fatal("tap on the scratch row did not close the overlay")
	}
	if got := methods(f); got[len(got)-1] != "session.new_layer" {
		t.Errorf("calls %v: the scratch row must open the float", got)
	}
}
