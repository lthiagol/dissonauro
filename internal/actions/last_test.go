package actions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lthiagol/dissonauro/internal/history"
	"github.com/lthiagol/dissonauro/internal/rex"
	"github.com/lthiagol/dissonauro/internal/view"
)

// withHistory turns the last-place history on, in a directory of the test's.
func withHistory(t *testing.T, c *Ctx) string {
	t.Helper()
	c.StateDir = t.TempDir()
	return c.StateDir
}

func lastPlaces(t *testing.T, dir string) []history.Place {
	t.Helper()
	ps, err := history.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return ps
}

// seed records a move from one block of session s1 to another, as an earlier
// overlay would have.
func seed(t *testing.T, dir, from, to string) {
	t.Helper()
	if err := history.Record(dir,
		history.Place{Server: "local", Session: "s1", Block: from},
		history.Place{Server: "local", Session: "s1", Block: to}); err != nil {
		t.Fatal(err)
	}
}

func TestJumpRecordsTheMoveFromTheTarget(t *testing.T) {
	c, _ := jumpCtx()
	dir := withHistory(t, c)
	checkOutcome(t, Jump(Place{Session: "s1", Block: "q"})(c, ""), CloseOnly, "")
	ps := lastPlaces(t, dir)
	if len(ps) != 2 || ps[0].Block != "t" || ps[0].Session != "s1" || ps[0].Server != "local" {
		t.Fatalf("left %+v", ps)
	}
	if ps[1].Block != "q" || ps[1].Session != "s1" {
		t.Errorf("arrived %+v", ps[1])
	}
}

func TestJumpRemoteRecordsTheServerLabelAndEndpoint(t *testing.T) {
	c, _, _ := remoteCtx(`{"clients":[{"client_id":"there","info":{"kind":"app","label":"ipad"},"connection_state":"connected"}]}`)
	dir := withHistory(t, c)
	Jump(Place{Server: "unix:///b.sock", ServerLabel: "box", Session: "r1", Block: "c1"})(c, "")
	ps := lastPlaces(t, dir)
	if len(ps) != 2 || ps[1].Server != "box" || ps[1].Endpoint != "unix:///b.sock" || ps[1].Block != "c1" {
		t.Errorf("recorded %+v", ps)
	}
}

func TestFailedJumpRecordsNothing(t *testing.T) {
	c, f := jumpCtx()
	dir := withHistory(t, c)
	f.Responses["session.list_clients"] = `{"clients":[]}`
	if o := Jump(Place{Session: "s2", Block: "z"})(c, ""); o.Err == nil {
		t.Fatal("no error without an app")
	}
	if ps := lastPlaces(t, dir); len(ps) != 0 {
		t.Errorf("recorded %+v", ps)
	}
}

func TestFocusRecordsTheNewPane(t *testing.T) {
	js, _, id := fixture(t, "grid")
	c, _ := newCtx(js, id["tl"], "block:self")
	dir := withHistory(t, c)
	checkOutcome(t, Focus(view.Right)(c, ""), Stay, id["tr"])
	ps := lastPlaces(t, dir)
	if len(ps) != 2 || ps[0].Block != id["tl"] || ps[1].Block != id["tr"] {
		t.Errorf("recorded %+v, want %s then %s", ps, id["tl"], id["tr"])
	}
}

// tabsActive is tabs with window 3 active and its own pane focused.
const tabsActive = `{"session_id":"s1","active_window_id":"window:3","windows":[
 {"window_id":"window:1","focused_block_id":"block:a","layers":[{"kind":"tiled","blocks":[{"block_id":"block:a"}]}]},
 {"window_id":"window:2","focused_block_id":"block:t","layers":[{"kind":"tiled","blocks":[{"block_id":"block:t"}]}]},
 {"window_id":"window:3","focused_block_id":"block:c","layers":[{"kind":"tiled","blocks":[{"block_id":"block:c"}]}]}]}`

func TestTabSwitchRecordsThePaneOfTheNewWindow(t *testing.T) {
	c, f := newCtx(tabsActive, "block:t", "s")
	dir := withHistory(t, c)
	checkOutcome(t, NextTab(c, ""), CloseOnly, "")
	expect(t, f, call("session.focus_next_window", map[string]any{}))
	ps := lastPlaces(t, dir)
	if len(ps) != 2 || ps[0].Block != "block:t" || ps[1].Block != "block:c" || ps[1].Session != "s1" {
		t.Errorf("recorded %+v", ps)
	}
}

func TestSwitchThatCannotReadTheArrivedPlaceClosesAndRecordsNothing(t *testing.T) {
	c, f := newCtx(jumpView, "t", "s")
	dir := withHistory(t, c)
	f.Responses["session.list"] = `{"sessions":[{"session_id":"s1"},{"session_id":"s2"}]}`
	f.Responses["session.list_clients"] = clients
	f.Handler = func(session, method string, _ map[string]any) (string, error, bool) {
		if method == "session.view" && session == "s2" {
			return "", errors.New("session.view: timeout"), true
		}
		return "", nil, false
	}
	checkOutcome(t, ShowSession(2)(c, ""), CloseOnly, "")
	if len(f.Dos) != 1 || f.Dos[0].Action != "session.select" {
		t.Fatalf("the switch was not made: %+v", f.Dos)
	}
	if ps := lastPlaces(t, dir); len(ps) != 0 {
		t.Errorf("recorded %+v", ps)
	}
}

func TestShowSessionRecordsTheSessionsActivePane(t *testing.T) {
	c, f := newCtx(jumpView, "t", "s")
	dir := withHistory(t, c)
	f.Responses["session.list"] = `{"sessions":[{"session_id":"s1"},{"session_id":"s2"}]}`
	f.Responses["session.list_clients"] = clients
	f.Handler = func(session, method string, _ map[string]any) (string, error, bool) {
		if method == "session.view" && session == "s2" {
			return `{"session_id":"s2","active_window_id":"w9","windows":[{"window_id":"w9","focused_block_id":"z"}]}`, nil, true
		}
		return "", nil, false
	}
	checkOutcome(t, ShowSession(2)(c, ""), CloseOnly, "")
	ps := lastPlaces(t, dir)
	if len(ps) != 2 || ps[0].Block != "t" || ps[1].Session != "s2" || ps[1].Block != "z" {
		t.Errorf("recorded %+v", ps)
	}
}

func TestTabBackGoesToThePreviousPlaceAndSwaps(t *testing.T) {
	c, f := jumpCtx()
	c.Target = "q"
	dir := withHistory(t, c)
	seed(t, dir, "t", "q")
	f.Responses["session.list"] = `{"sessions":[{"session_id":"s1"}]}`
	// q is in the other window, so the jump to t closes without refocusing q.
	checkOutcome(t, Back(c, ""), CloseOnly, "")
	focusedOn(t, f, "s1", "t")
	ps := lastPlaces(t, dir)
	if len(ps) != 2 || ps[0].Block != "q" || ps[1].Block != "t" {
		t.Errorf("after going back %+v", ps)
	}
}

func TestTabBackWithNoHistory(t *testing.T) {
	c, f := jumpCtx()
	withHistory(t, c)
	if o := Back(c, ""); o.Err == nil || o.Err.Error() != "no previous place" || o.Next != Stay {
		t.Errorf("got %+v", o)
	}
	expect(t, f)
}

func TestTabBackToAClosedPaneSaysItIsGone(t *testing.T) {
	c, f := jumpCtx()
	c.Target = "q"
	dir := withHistory(t, c)
	seed(t, dir, "t", "q")
	f.Responses["session.view"] = `{"session_id":"s1","windows":[{"window_id":"w1","layers":[{"kind":"tiled","blocks":[{"block_id":"q"}]}]}]}`
	f.Responses["session.list"] = `{"sessions":[{"session_id":"s1"}]}`
	o := Back(c, "")
	if o.Err == nil || o.Err.Error() != "previous place is gone" || o.Next != Stay {
		t.Fatalf("got %+v", o)
	}
	for _, m := range f.Methods() {
		if m == "session.focus_block" {
			t.Error("focused a closed pane")
		}
	}
}

func TestTabBackToAClosedSessionSaysItIsGone(t *testing.T) {
	c, f := jumpCtx()
	c.Target = "q"
	dir := withHistory(t, c)
	seed(t, dir, "t", "q")
	f.Responses["session.list"] = `{"sessions":[{"session_id":"s9"}]}`
	if o := Back(c, ""); o.Err == nil || o.Err.Error() != "previous place is gone" {
		t.Errorf("got %+v", o)
	}
}

func TestTabBackToAnUnreachableServerSaysSo(t *testing.T) {
	c, f := jumpCtx()
	dir := withHistory(t, c)
	history.Record(dir,
		history.Place{Server: "box", Endpoint: "unix:///x/box.sock", Session: "r1", Block: "c1"},
		history.Place{Server: "local", Session: "s1", Block: "t"})
	f.Servers = map[string]*rex.Fake{}
	o := Back(c, "")
	if o.Err == nil || o.Err.Error() == "previous place is gone" || !strings.Contains(o.Err.Error(), "could not be reached") {
		t.Errorf("got %+v", o)
	}
}

func TestSessionErrorIsNotGone(t *testing.T) {
	c, f := jumpCtx()
	dir := withHistory(t, c)
	seed(t, dir, "t", "q")
	f.Errors["session.list"] = errors.New("session.list: timeout")
	if o := Back(c, ""); o.Err == nil || o.Err.Error() != "session.list: timeout" {
		t.Errorf("got %+v", o)
	}
}

// unwritableCtx has a state dir that cannot be written: a file is in its place.
func unwritableCtx(t *testing.T, c *Ctx) {
	t.Helper()
	c.StateDir = filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(c.StateDir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestHistoryThatCannotBeWrittenDoesNotChangeTheMove(t *testing.T) {
	js, _, id := fixture(t, "grid")
	c, _ := newCtx(js, id["tl"], "block:self")
	unwritableCtx(t, c)
	checkOutcome(t, Focus(view.Right)(c, ""), Stay, id["tr"])
	if c.StateDir != "" {
		t.Errorf("StateDir %q: history must be off for the rest of the run", c.StateDir)
	}
}

func TestTabSwitchClosesWhenHistoryCannotBeWritten(t *testing.T) {
	c, f := newCtx(tabsActive, "block:t", "s")
	unwritableCtx(t, c)
	checkOutcome(t, NextTab(c, ""), CloseOnly, "")
	expect(t, f, call("session.focus_next_window", map[string]any{}))
	if c.StateDir != "" {
		t.Errorf("StateDir %q: history must be off for the rest of the run", c.StateDir)
	}
}

func TestGoingToTheActiveTabRecordsNothing(t *testing.T) {
	// The target is the active window's pane: the move is to where it already is.
	c, _ := newCtx(tabsActive, "block:c", "s")
	dir := withHistory(t, c)
	seed(t, dir, "t", "q")
	checkOutcome(t, GoTab(3)(c, ""), CloseOnly, "")
	ps := lastPlaces(t, dir)
	if len(ps) != 2 || ps[0].Block != "t" || ps[1].Block != "q" {
		t.Errorf("history changed to %+v", ps)
	}
}

// scratch floats: one visible in the tab, one minimized in the tab.
const scratchVisible = `{"session_id":"s1","active_window_id":"w","windows":[{"window_id":"w","focused_block_id":"t",
 "layers":[{"layer_id":"L0","kind":"tiled","blocks":[{"block_id":"t"}]},
 {"layer_id":"LS","kind":"floating","blocks":[{"block_id":"bs","label":"dz:scratch"}]}]}]}`

const scratchMinimized = `{"session_id":"s1","active_window_id":"w","windows":[{"window_id":"w","focused_block_id":"t",
 "layers":[{"layer_id":"L0","kind":"tiled","blocks":[{"block_id":"t"}]},
 {"layer_id":"LS","kind":"floating","state":"minimized","blocks":[{"block_id":"bs","label":"dz:scratch"}]}]}]}`

// scratchOpen is the layout ToggleScratch sends for a new scratch shell in /src/app.
func scratchOpen() map[string]any {
	return map[string]any{
		"bounds": []any{0.1, 0.1, 0.8, 0.8}, "focus": true,
		"layout": map[string]any{"block": map[string]any{
			"flavor": ShellFlavor, "label": "dz:scratch",
			"options": map[string]any{"cwd": "/src/app"},
		}},
	}
}

func TestToggleScratchOpensAShellInTheTargetsCwd(t *testing.T) {
	c, f := newCtx(jumpView, "t", "s")
	checkOutcome(t, ToggleScratch(c, ""), CloseOnly, "")
	expect(t, f, processCall("t"), call("session.new_layer", scratchOpen()))
}

func TestToggleScratchMinimizesAVisibleOneAndFocusesTheTarget(t *testing.T) {
	c, f := newCtx(scratchVisible, "t", "s")
	checkOutcome(t, ToggleScratch(c, ""), Close, "")
	expect(t, f, call("session.set_layer_state", map[string]any{"layer_id": "LS", "state": "minimized"}))
}

func TestToggleScratchFromTheFloatOnlyMinimizes(t *testing.T) {
	// The target is the float itself: it is hidden and nothing is focused.
	c, f := newCtx(scratchVisible, "bs", "s")
	checkOutcome(t, ToggleScratch(c, ""), CloseOnly, "")
	expect(t, f, call("session.set_layer_state", map[string]any{"layer_id": "LS", "state": "minimized"}))
}

func TestToggleScratchRestoresAMinimizedOne(t *testing.T) {
	c, f := newCtx(scratchMinimized, "t", "s")
	checkOutcome(t, ToggleScratch(c, ""), CloseOnly, "")
	expect(t, f, call("session.set_layer_state", map[string]any{"layer_id": "LS", "state": "normal", "focus": true}))
}

func TestToggleScratchIsPerTab(t *testing.T) {
	// The scratch float is in another window: the target's tab has none.
	const other = `{"session_id":"s1","active_window_id":"w1","windows":[
 {"window_id":"w1","focused_block_id":"t","layers":[{"layer_id":"L0","kind":"tiled","blocks":[{"block_id":"t"}]}]},
 {"window_id":"w2","focused_block_id":"bs","layers":[{"layer_id":"LS","kind":"floating","blocks":[{"block_id":"bs","label":"dz:scratch"}]}]}]}`
	c, f := newCtx(other, "t", "s")
	checkOutcome(t, ToggleScratch(c, ""), CloseOnly, "")
	expect(t, f, processCall("t"), call("session.new_layer", scratchOpen()))
}
