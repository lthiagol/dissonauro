package actions

import (
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/lthiagol/dissonauro/internal/rex"
	"github.com/lthiagol/dissonauro/internal/view"
)

const process = `{"child":{"cwd":"/home/u"},"foreground":{"cwd":"/src/app"}}`

// fixture loads a session.view fixture and maps its labels to block ids.
func fixture(t *testing.T, name string) (string, *view.View, map[string]string) {
	t.Helper()
	raw, err := os.ReadFile("../view/testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	v, err := view.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, w := range v.Windows {
		for _, l := range w.Layers {
			for _, b := range l.Blocks {
				ids[b.Label] = b.BlockID
			}
		}
	}
	return string(raw), v, ids
}

func newCtx(viewJSON, target, self string) (*Ctx, *rex.Fake) {
	f := rex.NewFake()
	f.Responses["session.view"] = viewJSON
	f.Responses["block.method"] = process
	return &Ctx{Client: f, Target: target, Self: self}, f
}

// expect checks the recorded calls, ignoring session.view reads.
func expect(t *testing.T, f *rex.Fake, want ...rex.Call) {
	t.Helper()
	var got []rex.Call
	for _, c := range f.Calls {
		if c.Method != "session.view" {
			got = append(got, c)
		}
	}
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("calls:\n got  %#v\n want %#v", got, want)
	}
}

func call(method string, args map[string]any) rex.Call { return rex.Call{Method: method, Args: args} }

var processCall = func(b string) rex.Call {
	return call("block.method", map[string]any{"block_id": b, "method": "process"})
}

func shell(cwd string) map[string]any {
	return map[string]any{"block": map[string]any{"flavor": ShellFlavor, "options": map[string]any{"cwd": cwd}}}
}

func checkOutcome(t *testing.T, o Outcome, next Next, target string) {
	t.Helper()
	if o.Err != nil {
		t.Fatalf("error: %v", o.Err)
	}
	if o.Next != next || o.Target != target {
		t.Errorf("outcome %+v, want next %d target %q", o, next, target)
	}
}

func TestFocusMovesTargetAndKeepsKeyboard(t *testing.T) {
	js, _, id := fixture(t, "grid")
	c, f := newCtx(js, id["tl"], "block:self")
	o := Focus(view.Right)(c, "")
	checkOutcome(t, o, Stay, id["tr"])
	expect(t, f,
		call("session.focus_block", map[string]any{"block_id": id["tr"]}),
		call("session.focus_block", map[string]any{"block_id": "block:self"}),
	)
}

func TestFocusWithNoNeighbourStaysWithMessage(t *testing.T) {
	js, _, id := fixture(t, "grid")
	c, f := newCtx(js, id["tl"], "block:self")
	o := Focus(view.Left)(c, "")
	if o.Err == nil || o.Err.Error() != "no pane to the left" || o.Next != Stay {
		t.Errorf("got %+v", o)
	}
	expect(t, f)
}

func TestSwap(t *testing.T) {
	js, _, id := fixture(t, "grid")
	c, f := newCtx(js, id["br"], "s")
	checkOutcome(t, Swap(view.Up)(c, ""), Stay, "")
	expect(t, f, call("session.swap_blocks", map[string]any{"block_id": id["br"], "other_block_id": id["tr"]}))
}

func TestTabsPrevNext(t *testing.T) {
	c, f := newCtx("{}", "b", "s")
	checkOutcome(t, PreviousTab(c, ""), CloseOnly, "")
	checkOutcome(t, NextTab(c, ""), CloseOnly, "")
	expect(t, f, call("session.focus_previous_window", map[string]any{}), call("session.focus_next_window", map[string]any{}))
}

const clients = `{"clients":[
 {"client_id":"client:cli","info":{"kind":"cli"}},
 {"client_id":"client:app","info":{"kind":"app"}},
 {"client_id":"client:app2","info":{"kind":"app"}}]}`

func TestSessionPrevNextGoThroughTheApp(t *testing.T) {
	c, f := newCtx("{}", "b", "s")
	f.Responses["session.list_clients"] = clients
	checkOutcome(t, PreviousSession(c, ""), CloseOnly, "")
	checkOutcome(t, NextSession(c, ""), CloseOnly, "")
	want := []rex.DoCall{{Client: "client:app", Action: "session.previous"}, {Client: "client:app", Action: "session.next"}}
	if !reflect.DeepEqual(f.Dos, want) {
		t.Errorf("dos %#v", f.Dos)
	}
}

func TestSessionSwitchFailureStaysWithTheMessage(t *testing.T) {
	c, f := newCtx("{}", "b", "s")
	f.Responses["session.list_clients"] = clients
	f.DoErr = errors.New("session.next: remote control is off")
	o := NextSession(c, "")
	if o.Next != Stay || o.Err == nil || o.Err.Error() != "session.next: remote control is off" {
		t.Errorf("got %+v", o)
	}
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"client:cli","info":{"kind":"cli"}}]}`
	if o := NextSession(c, ""); o.Next != Stay || o.Err == nil {
		t.Errorf("no app: got %+v", o)
	}
}

func TestNewSessionOnHostOpensTheAppPicker(t *testing.T) {
	c, f := newCtx("{}", "b", "s")
	f.Responses["session.list_clients"] = clients
	checkOutcome(t, NewSessionOnHost(c, ""), CloseOnly, "")
	want := []rex.DoCall{{Client: "client:app", Action: "session.new.on_host"}}
	if !reflect.DeepEqual(f.Dos, want) {
		t.Errorf("dos %#v", f.Dos)
	}
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"client:cli","info":{"kind":"cli"}}]}`
	if o := NewSessionOnHost(c, ""); o.Next != Stay || o.Err == nil {
		t.Errorf("no app: got %+v", o)
	}
}

func TestCollapseOtherSessionsKeepsTheTargetsSession(t *testing.T) {
	c, f := newCtx(`{"session_id":"session:cur","windows":[]}`, "b", "s")
	f.Responses["session.list_clients"] = clients
	checkOutcome(t, CollapseOtherSessions(c, ""), Close, "")
	want := []rex.DoCall{{Client: "client:app", Action: "session.collapse_others", Args: map[string]string{"session_id": "session:cur"}}}
	if !reflect.DeepEqual(f.Dos, want) {
		t.Errorf("dos %#v", f.Dos)
	}
	f.DoErr = errors.New("session.collapse_others: remote control is off")
	if o := CollapseOtherSessions(c, ""); o.Next != Stay || o.Err == nil || o.Err.Error() != "session.collapse_others: remote control is off" {
		t.Errorf("failure: got %+v", o)
	}
}

func TestSplits(t *testing.T) {
	for _, tc := range []struct {
		f   Func
		dir string
	}{{SplitRight, "horizontal"}, {SplitDown, "vertical"}} {
		c, f := newCtx("{}", "block:t", "s")
		f.Responses["session.new_split"] = `{"block_ids":["block:new"]}`
		checkOutcome(t, tc.f(c, ""), Close, "block:new")
		expect(t, f, processCall("block:t"), call("session.new_split", map[string]any{
			"anchor_id": "block:t", "direction": tc.dir, "side": "after", "layout": shell("/src/app"),
		}))
	}
}

func TestCwdFallsBack(t *testing.T) {
	c, f := newCtx("{}", "block:t", "s")
	f.Responses["block.method"] = `{"child":{"cwd":"/home/u"},"foreground":null}`
	if got := c.Cwd(); got != "/home/u" {
		t.Errorf("child fallback: %q", got)
	}
	f.Responses["block.method"] = `{}`
	if got := c.Cwd(); got != "" {
		t.Errorf("nothing: %q", got)
	}
	f.Errors["block.method"] = errors.New("boom")
	if got := c.Cwd(); got != "" {
		t.Errorf("error: %q", got)
	}
}

func TestSplitRunsWhenCwdLookupFails(t *testing.T) {
	c, f := newCtx("{}", "block:t", "s")
	f.Errors["block.method"] = errors.New("boom")
	f.Responses["session.new_split"] = `{"block_ids":["block:new"]}`
	checkOutcome(t, SplitRight(c, ""), Close, "block:new")
	expect(t, f, processCall("block:t"), call("session.new_split", map[string]any{
		"anchor_id": "block:t", "direction": "horizontal", "side": "after",
		"layout": map[string]any{"block": map[string]any{"flavor": ShellFlavor}},
	}))
}

func TestSplitWithoutCwdSendsNoOptions(t *testing.T) {
	c, f := newCtx("{}", "block:t", "s")
	f.Responses["block.method"] = `{}`
	f.Responses["session.new_split"] = `{"block_ids":["block:new"]}`
	SplitRight(c, "")
	got := f.Calls[1].Args["layout"]
	want := map[string]any{"block": map[string]any{"flavor": ShellFlavor}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("layout %#v", got)
	}
}

func TestPaneOneShots(t *testing.T) {
	cases := []struct {
		name  string
		f     Func
		input string
		next  Next
		want  rex.Call
	}{
		{"close", ClosePane, "", CloseOnly, call("block.close", map[string]any{"block_id": "block:t"})},
		{"zoom", Zoom, "", Close, call("session.zoom_block", map[string]any{"block_id": "block:t"})},
		{"rename", RenamePane, "logs", Close, call("session.set_block_label", map[string]any{"block_id": "block:t", "label": "logs"})},
		{"clear", ClearPane, "", Close, call("block.method", map[string]any{"block_id": "block:t", "method": "clear"})},
		{"pass through", PassThrough, "", Close, call("block.method", map[string]any{"block_id": "block:t", "method": "write", "args": map[string]any{"data": "\x01"}})},
		{"float", FloatPane, "", Close, call("session.float_block", map[string]any{"block_id": "block:t", "bounds": []any{0.05, 0.05, 0.9, 0.9}})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, f := newCtx("{}", "block:t", "s")
			checkOutcome(t, tc.f(c, tc.input), tc.next, "")
			expect(t, f, tc.want)
		})
	}
}

func TestResize(t *testing.T) {
	js, _, id := fixture(t, "grid")
	cases := []struct {
		d             view.Direction
		dir           string
		before, after string
		ratio         float64
	}{
		{view.Right, "horizontal", "tl", "tr", 0.55},
		{view.Left, "horizontal", "tl", "tr", 0.45},
		{view.Down, "vertical", "tr", "br", 0.55},
		{view.Up, "vertical", "tr", "br", 0.45},
	}
	for _, tc := range cases {
		c, f := newCtx(js, id["br"], "s")
		checkOutcome(t, Resize(tc.d)(c, ""), Stay, "")
		expect(t, f, call("session.resize_pane", map[string]any{
			"direction": tc.dir, "before_block_id": id[tc.before], "after_block_id": id[tc.after], "ratio": tc.ratio,
		}))
	}
}

func TestResizeClamps(t *testing.T) {
	js, v, _ := fixture(t, "two")
	left := v.Windows[0].Layers[0].Blocks[0].BlockID
	c, f := newCtx(js, left, "s")
	f.Responses["session.view"] = replaceRatio(t, js, "0.88")
	Resize(view.Right)(c, "")
	if r := f.Calls[len(f.Calls)-1].Args["ratio"]; r != 0.9 {
		t.Errorf("ratio %v, want clamped 0.9", r)
	}
	f.Responses["session.view"] = replaceRatio(t, js, "0.12")
	Resize(view.Left)(c, "")
	if r := f.Calls[len(f.Calls)-1].Args["ratio"]; r != 0.1 {
		t.Errorf("ratio %v, want clamped 0.1", r)
	}
}

func TestResizeBeyondClampStaysPut(t *testing.T) {
	js, v, _ := fixture(t, "two")
	left := v.Windows[0].Layers[0].Blocks[0].BlockID
	c, f := newCtx(replaceRatio(t, js, "0.95"), left, "s")
	checkOutcome(t, Resize(view.Right)(c, ""), Stay, "")
	expect(t, f)
	c, f = newCtx(replaceRatio(t, js, "0.05"), left, "s")
	checkOutcome(t, Resize(view.Left)(c, ""), Stay, "")
	expect(t, f)
}

func replaceRatio(t *testing.T, js, ratio string) string {
	t.Helper()
	const old = `"ratio": 0.5`
	for i := 0; i+len(old) <= len(js); i++ {
		if js[i:i+len(old)] == old {
			return js[:i] + `"ratio": ` + ratio + js[i+len(old):]
		}
	}
	t.Fatal("no ratio in fixture")
	return ""
}

func TestResizeWithoutSplit(t *testing.T) {
	js, v, _ := fixture(t, "one")
	c, f := newCtx(js, v.Windows[0].FocusedBlockID, "s")
	if o := Resize(view.Right)(c, ""); o.Err == nil || o.Next != Stay {
		t.Errorf("got %+v", o)
	}
	expect(t, f)
}

func TestNewSessionCreatesAndShowsIt(t *testing.T) {
	c, f := newCtx("{}", "block:t", "s")
	f.Responses["session.create"] = `{"session_id":"session:new"}`
	f.Responses["session.list_clients"] = clients
	checkOutcome(t, NewSession(c, "work"), CloseOnly, "")
	expect(t, f, processCall("block:t"),
		call("session.create", map[string]any{"label": "work", "initial_windows": []any{map[string]any{"layout": shell("/src/app")}}}),
		call("session.list_clients", map[string]any{}),
	)
	want := []rex.DoCall{{Client: "client:app", Action: "session.select", Args: map[string]string{"session_id": "session:new"}}}
	if !reflect.DeepEqual(f.Dos, want) {
		t.Errorf("dos %#v", f.Dos)
	}
}

func TestRenameSession(t *testing.T) {
	c, f := newCtx("{}", "block:t", "s")
	checkOutcome(t, RenameSession(c, "web"), Close, "")
	expect(t, f, call("session.set_label", map[string]any{"label": "web"}))
}

func TestCloseSessionAsks(t *testing.T) {
	c, f := newCtx("{}", "block:t", "s")
	checkOutcome(t, CloseSession(c, "n"), Stay, "")
	expect(t, f)
	checkOutcome(t, CloseSession(c, "y"), CloseOnly, "")
	expect(t, f, call("session.destroy", map[string]any{}))
}

// The overlay's own update sessions are not numbered: session 2 is the second
// session the navigatrs list, whatever update runs in.
func TestShowSessionSkipsTheUpdateSessions(t *testing.T) {
	c, f := newCtx("{}", "block:t", "s")
	f.Responses["session.list"] = `{"sessions":[{"session_id":"session:u","label":"dz-update-12-ab"},` +
		`{"session_id":"session:a","label":"a"},{"session_id":"session:w","label":"dz-watch"}]}`
	f.Responses["session.list_clients"] = clients
	checkOutcome(t, ShowSession(2)(c, ""), CloseOnly, "")
	if len(f.Dos) != 1 || f.Dos[0].Args["session_id"] != "session:w" {
		t.Errorf("dos %#v: session 2 is dz-watch, the second listed", f.Dos)
	}
	if o := ShowSession(3)(c, ""); o.Err == nil {
		t.Errorf("session 3: want no such session, got %+v", o)
	}
}

func TestShowSession(t *testing.T) {
	c, f := newCtx("{}", "block:t", "s")
	f.Responses["session.list"] = `{"sessions":[{"session_id":"session:a","label":"a"},{"session_id":"session:b","label":"b"}]}`
	f.Responses["session.list_clients"] = clients
	checkOutcome(t, ShowSession(2)(c, ""), CloseOnly, "")
	if len(f.Dos) != 1 || f.Dos[0].Args["session_id"] != "session:b" || f.Dos[0].Action != "session.select" {
		t.Errorf("dos %#v", f.Dos)
	}
	if o := ShowSession(3)(c, ""); o.Err == nil || o.Next != Stay {
		t.Errorf("out of range: %+v", o)
	}
}

// tabs is a view of three windows, the target in the middle one.
const tabs = `{"windows":[
 {"window_id":"window:1","layers":[{"kind":"tiled","blocks":[{"block_id":"block:a"}]}]},
 {"window_id":"window:2","layers":[{"kind":"tiled","blocks":[{"block_id":"block:t"}]}]},
 {"window_id":"window:3","layers":[{"kind":"tiled","blocks":[{"block_id":"block:c"}]}]}]}`

func TestTabActions(t *testing.T) {
	c, f := newCtx(tabs, "block:t", "s")
	checkOutcome(t, NewTab(c, ""), CloseOnly, "")
	expect(t, f, processCall("block:t"), call("session.new_window", map[string]any{"layout": shell("/src/app")}))

	c, f = newCtx(tabs, "block:t", "s")
	checkOutcome(t, RenameTab(c, "db"), Close, "")
	expect(t, f, call("session.set_window_label", map[string]any{"window_id": "window:2", "label": "db"}))

	c, f = newCtx(tabs, "block:t", "s")
	checkOutcome(t, CloseTab(c, ""), CloseOnly, "")
	expect(t, f, call("session.close_window", map[string]any{"window_id": "window:2"}))

	c, f = newCtx(tabs, "block:t", "s")
	checkOutcome(t, GoTab(3)(c, ""), CloseOnly, "")
	expect(t, f, call("session.focus_window", map[string]any{"window_id": "window:3"}))
	if o := GoTab(4)(c, ""); o.Err == nil {
		t.Error("tab 4 should fail")
	}
}

func TestMoveTab(t *testing.T) {
	c, f := newCtx(tabs, "block:t", "s")
	checkOutcome(t, MoveTabBack(c, ""), Stay, "")
	expect(t, f, call("session.move_window", map[string]any{"window_id": "window:2", "before_window_id": "window:1"}))

	// Forward from the second of three: to the end, so no before_window_id.
	c, f = newCtx(tabs, "block:t", "s")
	checkOutcome(t, MoveTabForward(c, ""), Stay, "")
	expect(t, f, call("session.move_window", map[string]any{"window_id": "window:2"}))

	// Forward from the first: before the third.
	c, f = newCtx(tabs, "block:a", "s")
	MoveTabForward(c, "")
	expect(t, f, call("session.move_window", map[string]any{"window_id": "window:1", "before_window_id": "window:3"}))

	// Already at either end: nothing.
	c, f = newCtx(tabs, "block:a", "s")
	MoveTabBack(c, "")
	c.Target = "block:c"
	MoveTabForward(c, "")
	expect(t, f)
}

func TestNewFloat(t *testing.T) {
	c, f := newCtx("{}", "block:t", "s")
	checkOutcome(t, NewFloat(c, ""), CloseOnly, "")
	expect(t, f, processCall("block:t"), call("session.new_layer", map[string]any{
		"bounds": []any{0.05, 0.05, 0.9, 0.9}, "focus": true, "layout": shell("/src/app"),
	}))
}

func TestMinimizeFloatsSkipsTheOverlayAndMinimized(t *testing.T) {
	js, v, id := fixture(t, "floats")
	fs := v.Windows[0].Floats()
	c, f := newCtx(js, id["shell"], "block:overlay")
	checkOutcome(t, MinimizeFloats(c, ""), Close, "")
	expect(t, f, call("session.set_layer_state", map[string]any{"layer_id": fs[1].LayerID, "state": "minimized"}))

	// With dz:two standing in for the overlay, nothing is left to minimize.
	c, f = newCtx(js, id["shell"], id["dz:two"])
	MinimizeFloats(c, "")
	expect(t, f)
}

func TestShowFloat(t *testing.T) {
	js, v, id := fixture(t, "floats")
	fs := v.Windows[0].Floats()
	c, f := newCtx(js, id["shell"], "block:overlay")
	checkOutcome(t, ShowFloat(1)(c, ""), CloseOnly, "")
	expect(t, f, call("session.set_layer_state", map[string]any{"layer_id": fs[0].LayerID, "state": "normal", "focus": true}))

	// The overlay's own float is not counted.
	c, f = newCtx(js, id["shell"], id["dz:one"])
	ShowFloat(1)(c, "")
	expect(t, f, call("session.set_layer_state", map[string]any{"layer_id": fs[1].LayerID, "state": "normal", "focus": true}))
	if o := ShowFloat(2)(c, ""); o.Err == nil {
		t.Error("float 2 should not exist")
	}
}

func TestToggleToolNone(t *testing.T) {
	js, _, id := fixture(t, "floats")
	c, f := newCtx(js, id["shell"], "s")
	checkOutcome(t, ToggleTool("hunk", []string{"hunk", "diff"})(c, ""), CloseOnly, "")
	expect(t, f, processCall(id["shell"]), call("session.new_layer", map[string]any{
		"bounds": []any{0.05, 0.05, 0.9, 0.9}, "focus": true,
		"layout": map[string]any{"block": map[string]any{
			"flavor": ShellFlavor, "label": "dz:hunk",
			"options": map[string]any{"command": []any{"hunk", "diff"}, "cwd": "/src/app"},
		}},
	}))
}

func TestToggleToolMinimized(t *testing.T) {
	js, v, id := fixture(t, "floats")
	c, f := newCtx(js, id["shell"], "s")
	checkOutcome(t, ToggleTool("one", []string{"one"})(c, ""), CloseOnly, "")
	expect(t, f, call("session.set_layer_state", map[string]any{
		"layer_id": v.Windows[0].Floats()[0].LayerID, "state": "normal", "focus": true,
	}))
}

func TestToggleToolVisible(t *testing.T) {
	js, _, id := fixture(t, "floats")
	c, f := newCtx(js, id["shell"], "s")
	checkOutcome(t, ToggleTool("two", []string{"two"})(c, ""), CloseOnly, "")
	expect(t, f, call("session.focus_block", map[string]any{"block_id": id["dz:two"]}))
}

func TestSplitTool(t *testing.T) {
	c, f := newCtx("{}", "block:t", "s")
	f.Responses["session.new_split"] = `{"block_ids":["block:new"]}`
	checkOutcome(t, SplitTool([]string{"lazygit"})(c, ""), Close, "block:new")
	expect(t, f, processCall("block:t"), call("session.new_split", map[string]any{
		"anchor_id": "block:t", "direction": "horizontal", "side": "after",
		"layout": map[string]any{"block": map[string]any{
			"flavor": ShellFlavor, "options": map[string]any{"command": []any{"lazygit"}, "cwd": "/src/app"},
		}},
	}))
}

func TestErrorsStay(t *testing.T) {
	c, f := newCtx("{}", "block:t", "s")
	f.Errors["session.zoom_block"] = errors.New("session.zoom_block: not_found")
	o := Zoom(c, "")
	if o.Next != Stay || o.Err == nil || o.Err.Error() != "session.zoom_block: not_found" {
		t.Errorf("got %+v", o)
	}
}

// uneven is a tab of one large pane and two small ones stacked beside it.
const uneven = `{"windows":[{"window_id":"window:w","layers":[{"layer_id":"layer:tiled","kind":"tiled",
 "layout":{"rect":[0,0,1,1],"split":{"direction":"horizontal","ratio":0.7,
  "before":{"rect":[0,0,0.7,1],"block_id":"block:big"},
  "after":{"rect":[0.7,0,0.3,1],"split":{"direction":"vertical","ratio":0.5,
   "before":{"rect":[0.7,0,0.3,0.5],"block_id":"block:a"},
   "after":{"rect":[0.7,0.5,0.3,0.5],"block_id":"block:b"}}}}},
 "blocks":[{"block_id":"block:big"},{"block_id":"block:a"},{"block_id":"block:b"}]}]}]}`

func TestMoveToNewTab(t *testing.T) {
	js, _, id := fixture(t, "floats")
	c, f := newCtx(js, id["shell"], "s")
	f.Responses["session.new_window"] = `{"window_id":"window:new","block_ids":["block:shell"],"revision":3}`
	checkOutcome(t, MoveToNewTab(c, ""), CloseOnly, "")
	expect(t, f,
		processCall(id["shell"]),
		call("session.new_window", map[string]any{"layout": shell("/src/app")}),
		call("session.move_block", map[string]any{"block_id": id["shell"], "anchor_block_id": "block:shell", "direction": "horizontal", "side": "after"}),
		call("block.close", map[string]any{"block_id": "block:shell"}),
	)
}

func TestMoveToNewTabFailedMoveClosesTheNewWindow(t *testing.T) {
	js, _, id := fixture(t, "floats")
	c, f := newCtx(js, id["shell"], "s")
	f.Responses["session.new_window"] = `{"window_id":"window:new","block_ids":["block:shell"],"revision":3}`
	f.Errors["session.move_block"] = errors.New("session.move_block: conflict")
	o := MoveToNewTab(c, "")
	if o.Next != Stay || o.Err == nil || o.Err.Error() != "session.move_block: conflict" {
		t.Fatalf("got %+v", o)
	}
	expect(t, f,
		processCall(id["shell"]),
		call("session.new_window", map[string]any{"layout": shell("/src/app")}),
		call("session.move_block", map[string]any{"block_id": id["shell"], "anchor_block_id": "block:shell", "direction": "horizontal", "side": "after"}),
		call("session.close_window", map[string]any{"window_id": "window:new"}),
	)
}

func TestSwapLargest(t *testing.T) {
	c, f := newCtx(uneven, "block:a", "s")
	checkOutcome(t, SwapLargest(c, ""), Close, "")
	expect(t, f, call("session.swap_blocks", map[string]any{"block_id": "block:a", "other_block_id": "block:big"}))

	// The largest pane, or one of several equal largest ones, stays put.
	c, f = newCtx(uneven, "block:big", "s")
	checkOutcome(t, SwapLargest(c, ""), Close, "")
	expect(t, f)
	js, _, id := fixture(t, "grid")
	c, f = newCtx(js, id["tr"], "s")
	checkOutcome(t, SwapLargest(c, ""), Close, "")
	expect(t, f)

	c, f = newCtx(uneven, "block:gone", "s")
	if o := SwapLargest(c, ""); o.Next != Stay || o.Err == nil {
		t.Errorf("target not in the layout: got %+v", o)
	}
	expect(t, f)
}

func TestUnfloatJoinsTheLargestPane(t *testing.T) {
	js, _, id := fixture(t, "floats")
	c, f := newCtx(js, id["dz:two"], "block:overlay")
	checkOutcome(t, Unfloat(c, ""), Close, "")
	expect(t, f, call("session.move_block", map[string]any{
		"block_id": id["dz:two"], "anchor_block_id": id["shell"], "direction": "horizontal", "side": "after",
	}))

	c, f = newCtx(js, id["shell"], "block:overlay")
	if o := Unfloat(c, ""); o.Next != Stay || o.Err == nil || o.Err.Error() != "the target pane is not in a float" {
		t.Errorf("tiled target: got %+v", o)
	}
	expect(t, f)
}

func TestRaiseFloatKeepsTheOverlayOnTop(t *testing.T) {
	js, v, id := fixture(t, "floats")
	fs := v.Windows[0].Floats()
	c, f := newCtx(js, id["dz:one"], id["dz:two"])
	checkOutcome(t, RaiseFloat(c, ""), Stay, "")
	expect(t, f,
		call("session.raise_layer", map[string]any{"layer_id": fs[0].LayerID}),
		call("session.raise_layer", map[string]any{"layer_id": fs[1].LayerID}),
	)

	// Without the overlay's float in view, only the target's float is raised.
	c, f = newCtx(js, id["dz:one"], "block:overlay")
	checkOutcome(t, RaiseFloat(c, ""), Stay, "")
	expect(t, f, call("session.raise_layer", map[string]any{"layer_id": fs[0].LayerID}))
}

func TestLowerFloat(t *testing.T) {
	js, v, id := fixture(t, "floats")
	c, f := newCtx(js, id["dz:two"], "block:overlay")
	checkOutcome(t, LowerFloat(c, ""), Stay, "")
	expect(t, f, call("session.lower_layer", map[string]any{"layer_id": v.Windows[0].Floats()[1].LayerID}))
}

func TestFloatActionsNeedAFloat(t *testing.T) {
	js, _, id := fixture(t, "floats")
	for name, fn := range map[string]Func{
		"raise":    RaiseFloat,
		"lower":    LowerFloat,
		"minimize": ToggleFloatMinimized,
		"close":    CloseFloat,
		"resize":   FloatResize(SmallFloat),
	} {
		c, f := newCtx(js, id["shell"], "block:overlay")
		if o := fn(c, ""); o.Next != Stay || o.Err == nil || o.Err.Error() != "the target pane is not in a float" {
			t.Errorf("%s on a tiled pane: got %+v", name, o)
		}
		expect(t, f)
	}
	js2, _, id2 := fixture(t, "floats")
	c, f := newCtx(js2, id2["dz:one"], id2["dz:one"])
	if o := CloseFloat(c, ""); o.Err == nil {
		t.Errorf("the overlay's own float: got %+v", o)
	}
	expect(t, f)
}

func TestToggleFloatMinimized(t *testing.T) {
	js, v, id := fixture(t, "floats")
	fs := v.Windows[0].Floats()
	c, f := newCtx(js, id["dz:two"], "block:overlay")
	checkOutcome(t, ToggleFloatMinimized(c, ""), CloseOnly, "")
	expect(t, f, call("session.set_layer_state", map[string]any{"layer_id": fs[1].LayerID, "state": "minimized"}))

	// dz:one is minimized in the fixture: this restores it and focuses it.
	c, f = newCtx(js, id["dz:one"], "block:overlay")
	checkOutcome(t, ToggleFloatMinimized(c, ""), CloseOnly, "")
	expect(t, f, call("session.set_layer_state", map[string]any{"layer_id": fs[0].LayerID, "state": "normal", "focus": true}))
}

func TestCloseFloat(t *testing.T) {
	js, v, id := fixture(t, "floats")
	c, f := newCtx(js, id["dz:two"], "block:overlay")
	checkOutcome(t, CloseFloat(c, ""), CloseOnly, "")
	expect(t, f, call("session.close_layer", map[string]any{"layer_id": v.Windows[0].Floats()[1].LayerID}))
}

func TestFloatSizePresets(t *testing.T) {
	js, v, id := fixture(t, "floats")
	id2 := v.Windows[0].Floats()[1].LayerID
	for _, tc := range []struct {
		name   string
		bounds []float64
	}{
		{"small", []float64{0.3, 0.3, 0.4, 0.4}},
		{"centered", []float64{0.15, 0.15, 0.7, 0.7}},
		{"large", []float64{0.05, 0.05, 0.9, 0.9}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, f := newCtx(js, id["dz:two"], "block:overlay")
			want := []any{tc.bounds[0], tc.bounds[1], tc.bounds[2], tc.bounds[3]}
			checkOutcome(t, FloatResize(tc.bounds)(c, ""), Close, "")
			expect(t, f, call("session.resize_layer", map[string]any{"layer_id": id2, "bounds": want}))
		})
	}
}

func TestMoveTabToNewWindowAsksTheApp(t *testing.T) {
	c, f := newCtx("{}", "b", "s")
	f.Responses["session.list_clients"] = clients
	checkOutcome(t, MoveTabToNewWindow(c, ""), CloseOnly, "")
	want := []rex.DoCall{{Client: "client:app", Action: "client.tab.move_to_new_window"}}
	if !reflect.DeepEqual(f.Dos, want) {
		t.Errorf("dos %#v", f.Dos)
	}
}

func TestHostActionsNameTheHostToTheApp(t *testing.T) {
	c, f := newCtx("{}", "b", "s")
	f.Responses["session.list_clients"] = clients
	checkOutcome(t, ConnectHost(c, " box "), CloseOnly, "")
	checkOutcome(t, DisconnectHost(c, "box"), CloseOnly, "")
	checkOutcome(t, ForwardPort(c, ""), CloseOnly, "")
	want := []rex.DoCall{
		{Client: "client:app", Action: "client.host.connect", Args: map[string]string{"host": "box"}},
		{Client: "client:app", Action: "client.host.disconnect", Args: map[string]string{"host": "box"}},
		{Client: "client:app", Action: "client.host.forward_port"},
	}
	if !reflect.DeepEqual(f.Dos, want) {
		t.Errorf("dos %#v", f.Dos)
	}

	// Nothing is sent for an empty name, and without an app nothing is sent.
	if o := ConnectHost(c, "  "); o.Next != Stay || o.Err == nil {
		t.Errorf("empty name: got %+v", o)
	}
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"client:cli","info":{"kind":"cli"}}]}`
	if o := ForwardPort(c, ""); o.Next != Stay || o.Err == nil {
		t.Errorf("no app: got %+v", o)
	}
	if len(f.Dos) != 3 {
		t.Errorf("dos %#v", f.Dos)
	}
}

func TestReloadConfig(t *testing.T) {
	c, f := newCtx("{}", "b", "s")
	f.Responses["server.config_reload"] = `{"generation":2,"diagnostics":[]}`
	// A clean reload says so and stays: the overlay closes only on esc.
	o := ReloadConfig(c, "")
	checkOutcome(t, o, Stay, "")
	if o.Info != "config reloaded" {
		t.Errorf("clean reload says %q", o.Info)
	}
	// The reload is server-wide: it goes to the server without a session.
	if len(f.Calls) != 1 || f.Calls[0].Method != "server.config_reload" || f.Calls[0].Session != "" {
		t.Errorf("calls %+v", f.Calls)
	}

	f.Responses["server.config_reload"] = `{"generation":3,"diagnostics":[{"severity":"error","message":"rex.bind: expected a string"},{"severity":"warning","message":"unused"}]}`
	if o := ReloadConfig(c, ""); o.Next != Stay || o.Err == nil || o.Err.Error() != "config: rex.bind: expected a string; unused" {
		t.Errorf("problems: got %+v", o)
	}

	f.Errors["server.config_reload"] = errors.New("server.config_reload: 403")
	if o := ReloadConfig(c, ""); o.Next != Stay || o.Err == nil || o.Err.Error() != "server.config_reload: 403" {
		t.Errorf("failure: got %+v", o)
	}
}
