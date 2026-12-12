package actions

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/lthiagol/dissonauro/internal/layouts"
	"github.com/lthiagol/dissonauro/internal/rex"
)

const shellFlavor = "com.superlogical.terminal.shell"

// devLayout is the file the create tests start from: two tabs, a split inside
// a split, a command and a cwd, and a float.
const devLayout = `{"layouts":[{"name":"dev","tabs":[
 {"name":"code","layout":{"split":"right","ratio":0.6,
    "a":{"command":["nvim"],"cwd":"/srv/app"},
    "b":{"split":"down","a":{"label":"server"},"b":{"command":["tail","-f","/var/log/app"]}}},
  "floats":[{"bounds":[0.1,0.1,0.8,0.8],"layout":{"label":"dz:scratch"}}]},
 {"layout":{"cwd":"/var/log"}}
]}]}`

// layoutCtx is a Ctx whose layouts file holds raw, with an app attached and
// session.create answering two windows.
func layoutCtx(t *testing.T, raw string) (*Ctx, *rex.Fake) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "layouts.json")
	if raw != "" {
		if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c, f := newCtx(`{"session_id":"session:cur","windows":[]}`, "block:t", "b:self")
	c.LayoutsFile = path
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"client:app","info":{"kind":"app"}}]}`
	f.Responses["session.create"] = `{"session_id":"session:new","initial_windows":[` +
		`{"window_id":"win:a","block_ids":[],"revision":1},{"window_id":"win:b","block_ids":[],"revision":2}]}`
	return c, f
}

// jsonArgs is a call's arguments as the Fake records them, from the JSON the
// test writes.
func jsonArgs(t *testing.T, js string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(js), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// calls are the recorded calls other than session.view reads, with their
// sessions.
func calls(f *rex.Fake) []rex.Call {
	var cs []rex.Call
	for _, c := range f.Calls {
		if c.Method != "session.view" {
			cs = append(cs, c)
		}
	}
	return cs
}

const devCreate = `{"label":"work","initial_windows":[
 {"window_label":"code","layout":{"split":{"direction":"horizontal","ratio":0.6,
   "before":{"block":{"flavor":"` + shellFlavor + `","options":{"command":["nvim"],"cwd":"/srv/app"}}},
   "after":{"split":{"direction":"vertical","ratio":0.5,
     "before":{"block":{"flavor":"` + shellFlavor + `","label":"server"}},
     "after":{"block":{"flavor":"` + shellFlavor + `","options":{"command":["tail","-f","/var/log/app"]}}}}}}}},
 {"layout":{"block":{"flavor":"` + shellFlavor + `","options":{"cwd":"/var/log"}}}}]}`

func TestNewSessionFromLayoutCreatesTheTabsAndTheFloats(t *testing.T) {
	c, f := layoutCtx(t, devLayout)
	o := NewSessionFromLayout("dev")(c, "work")
	checkOutcome(t, o, CloseOnly, "")
	want := []rex.Call{
		{Method: "session.create", Args: jsonArgs(t, devCreate)},
		{Method: "session.new_layer", Session: "session:new", Args: jsonArgs(t,
			`{"window_id":"win:a","bounds":[0.1,0.1,0.8,0.8],"layout":{"block":{"flavor":"`+shellFlavor+`","label":"dz:scratch"}}}`)},
		{Method: "session.list_clients", Args: map[string]any{}},
	}
	if got := calls(f); !reflect.DeepEqual(got, want) {
		t.Errorf("calls:\n got  %#v\n want %#v", got, want)
	}
	wantDo := rex.DoCall{Client: "client:app", Action: "session.select", Args: map[string]string{"session_id": "session:new"}}
	if len(f.Dos) != 1 || !reflect.DeepEqual(f.Dos[0], wantDo) {
		t.Errorf("dos %#v", f.Dos)
	}
}

func TestNewSessionFromLayoutWithoutANameLetsRexPickOne(t *testing.T) {
	c, f := layoutCtx(t, devLayout)
	NewSessionFromLayout("dev")(c, "  ")
	if args := calls(f)[0].Args; args["label"] != nil {
		t.Errorf("label %v: a blank name leaves the label out", args["label"])
	}
}

func TestNewSessionFromLayoutDestroysTheSessionWhenAFloatFails(t *testing.T) {
	c, f := layoutCtx(t, devLayout)
	f.Errors["session.new_layer"] = errors.New("session.new_layer: bounds do not fit")
	o := NewSessionFromLayout("dev")(c, "work")
	if o.Next != Stay || o.Err == nil || !strings.Contains(o.Err.Error(), "bounds do not fit") {
		t.Fatalf("outcome %+v", o)
	}
	last := calls(f)[len(calls(f))-1]
	if last.Method != "session.destroy" || last.Session != "session:new" {
		t.Errorf("last call %+v: want session:new destroyed", last)
	}
	if len(f.Dos) != 0 {
		t.Errorf("dos %#v: nothing is shown when the session is not whole", f.Dos)
	}
}

func TestNewSessionFromLayoutSaysWhenTheHalfBuiltSessionStays(t *testing.T) {
	c, f := layoutCtx(t, devLayout)
	f.Errors["session.new_layer"] = errors.New("session.new_layer: bounds do not fit")
	f.Errors["session.destroy"] = errors.New("session.destroy: timed out")
	o := NewSessionFromLayout("dev")(c, "work")
	for _, want := range []string{"bounds do not fit", "could not be removed", "timed out"} {
		if o.Err == nil || !strings.Contains(o.Err.Error(), want) {
			t.Errorf("error %v: want it to say %q", o.Err, want)
		}
	}
}

func TestNewSessionFromLayoutRefusesWhatIsNotThere(t *testing.T) {
	c, f := layoutCtx(t, devLayout)
	o := NewSessionFromLayout("nope")(c, "x")
	if o.Next != Stay || o.Err == nil || !strings.Contains(o.Err.Error(), `no layout "nope"`) {
		t.Errorf("outcome %+v", o)
	}
	if n := len(calls(f)); n != 0 {
		t.Errorf("%d calls for a layout that is not there", n)
	}

	c, _ = layoutCtx(t, "")
	c.LayoutsFile = ""
	if o := NewSessionFromLayout("dev")(c, "x"); o.Err == nil {
		t.Error("no layouts file: want an error")
	}

	c, _ = layoutCtx(t, `{"layouts":[{"name":"dev","tabz":[]}]}`)
	if o := NewSessionFromLayout("dev")(c, "x"); o.Err == nil || !strings.Contains(o.Err.Error(), c.LayoutsFile) {
		t.Errorf("a bad file: outcome %+v, want the error to name the file", o)
	}
}

// workView is the session to save: a tab with a split (the left pane runs
// nvim, the right one a shell), a float with the dz:scratch shell, the overlay's
// own float, the agent alerts float, and a second tab with no label and one
// pane that cannot be read.
const workView = `{"session_id":"session:cur","label":"work","active_window_id":"win:1","windows":[
 {"window_id":"win:1","label":"code","focused_block_id":"b:left","layers":[
   {"layer_id":"l:1","kind":"tiled","bounds":[0,0,1,1],"layout":{"rect":[0,0,1,1],"split":{"split_id":"s:1",
     "direction":"horizontal","ratio":0.6,
     "before":{"rect":[0,0,0.6,1],"block_id":"b:left"},"after":{"rect":[0.6,0,0.4,1],"block_id":"b:right"}}},
     "blocks":[{"block_id":"b:left","label":"shell"},{"block_id":"b:right","label":"server"}]},
   {"layer_id":"l:2","kind":"floating","bounds":[0.1,0.1,0.8,0.8],"layout":{"rect":[0.1,0.1,0.8,0.8],"block_id":"b:scratch"},
     "blocks":[{"block_id":"b:scratch","label":"dz:scratch"}]},
   {"layer_id":"l:3","kind":"floating","bounds":[0.15,0.15,0.7,0.7],"layout":{"rect":[0.15,0.15,0.7,0.7],"block_id":"b:self"},
     "blocks":[{"block_id":"b:self","label":"dz:overlay"}]},
   {"layer_id":"l:5","kind":"floating","bounds":[0.6,0.8,0.4,0.2],"layout":{"rect":[0.6,0.8,0.4,0.2],"block_id":"b:alert"},
     "blocks":[{"block_id":"b:alert","label":"dz:alert"}]}
 ]},
 {"window_id":"win:2","label":"Window 0a1b2c3d","focused_block_id":"b:tail","layers":[
   {"layer_id":"l:4","kind":"tiled","bounds":[0,0,1,1],"layout":{"rect":[0,0,1,1],"block_id":"b:tail"},
     "blocks":[{"block_id":"b:tail","label":"shell"}]}
 ]}
]}`

// workProcs answers the process reads of workView's panes.
func workProcs(f *rex.Fake) {
	procs := map[string]string{
		"b:left":    `{"foreground":{"argv0":"nvim","cwd":"/srv/app"},"child":{"argv0":"-zsh","cwd":"/srv/app"}}`,
		"b:right":   `{"foreground":{"argv0":"-zsh","cwd":"/srv/api"}}`,
		"b:scratch": `{"foreground":{"argv0":"-bash","cwd":"/srv/scratch"}}`,
	}
	f.Handler = func(_, method string, args map[string]any) (string, error, bool) {
		if method != "block.method" {
			return "", nil, false
		}
		id, _ := args["block_id"].(string)
		if id == "b:tail" {
			return "", errors.New("block.method: no answer"), true
		}
		return procs[id], nil, true
	}
}

func TestSaveLayoutWritesTheSessionAsALayout(t *testing.T) {
	c, f := layoutCtx(t, "")
	f.Responses["session.view"] = workView
	workProcs(f)
	o := SaveLayout(c, "  work ")
	checkOutcome(t, o, Stay, "")
	if o.Info != "saved layout work" {
		t.Errorf("info %q", o.Info)
	}
	got, err := layouts.Load(c.LayoutsFile)
	if err != nil {
		t.Fatal(err)
	}
	want := layouts.Layout{Name: "work", Tabs: []layouts.Tab{
		{Name: "code",
			Layout: &layouts.Node{Split: "right", Ratio: 0.6,
				A: &layouts.Node{Cwd: "/srv/app", Command: []string{"nvim"}},
				B: &layouts.Node{Label: "server", Cwd: "/srv/api"}},
			Floats: []layouts.Float{{Bounds: []float64{0.1, 0.1, 0.8, 0.8}, Layout: &layouts.Node{Label: "dz:scratch", Cwd: "/srv/scratch"}}}},
		{Layout: &layouts.Node{}},
	}}
	if l := got.Find("work"); l == nil || !reflect.DeepEqual(*l, want) {
		t.Errorf("saved %+v, want %+v", got, want)
	}
}

func TestSaveLayoutReplacesTheSameNameAndKeepsTheOthers(t *testing.T) {
	c, f := layoutCtx(t, `{"layouts":[{"name":"a","tabs":[{"layout":{}}]},{"name":"work","tabs":[{"layout":{}},{"layout":{}}]}]}`)
	f.Responses["session.view"] = workView
	workProcs(f)
	SaveLayout(c, "work")
	got, _ := layouts.Load(c.LayoutsFile)
	var names []string
	for _, l := range got.Layouts {
		names = append(names, l.Name)
	}
	if !reflect.DeepEqual(names, []string{"a", "work"}) || len(got.Find("work").Tabs) != 2 {
		t.Errorf("names %v, work %+v", names, got.Find("work"))
	}
}

func TestSaveLayoutKeepsTheFileWhenItCannotBeRead(t *testing.T) {
	const bad = `{"layouts": [}`
	c, f := layoutCtx(t, bad)
	f.Responses["session.view"] = workView
	workProcs(f)
	if o := SaveLayout(c, "work"); o.Err == nil || o.Next != Stay {
		t.Fatalf("outcome %+v: want the error on the message line", o)
	}
	raw, _ := os.ReadFile(c.LayoutsFile)
	if string(raw) != bad {
		t.Errorf("the file was changed: %q", raw)
	}
}

func TestSaveLayoutNeedsAName(t *testing.T) {
	c, f := layoutCtx(t, "")
	f.Responses["session.view"] = workView
	if o := SaveLayout(c, "  "); o.Err == nil {
		t.Error("a blank name: want an error")
	}
	if _, err := os.Stat(c.LayoutsFile); err == nil {
		t.Error("a blank name wrote the file")
	}
}

// Saving a session and starting one from the layout it saved gives exactly the
// session.create and float calls that the session's own layout asks for.
func TestSavedLayoutStartsTheSameSession(t *testing.T) {
	c, f := layoutCtx(t, "")
	f.Responses["session.view"] = workView
	workProcs(f)
	SaveLayout(c, "work")

	c2, f2 := layoutCtx(t, "")
	raw, _ := os.ReadFile(c.LayoutsFile)
	if err := os.WriteFile(c2.LayoutsFile, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	NewSessionFromLayout("work")(c2, "copy")
	want := []rex.Call{
		{Method: "session.create", Args: jsonArgs(t, `{"label":"copy","initial_windows":[
 {"window_label":"code","layout":{"split":{"direction":"horizontal","ratio":0.6,
   "before":{"block":{"flavor":"`+shellFlavor+`","options":{"command":["nvim"],"cwd":"/srv/app"}}},
   "after":{"block":{"flavor":"`+shellFlavor+`","label":"server","options":{"cwd":"/srv/api"}}}}}},
 {"layout":{"block":{"flavor":"`+shellFlavor+`"}}}]}`)},
		{Method: "session.new_layer", Session: "session:new", Args: jsonArgs(t,
			`{"window_id":"win:a","bounds":[0.1,0.1,0.8,0.8],"layout":{"block":{"flavor":"`+shellFlavor+`","label":"dz:scratch","options":{"cwd":"/srv/scratch"}}}}`)},
		{Method: "session.list_clients", Args: map[string]any{}},
	}
	if got := calls(f2); !reflect.DeepEqual(got, want) {
		t.Errorf("calls:\n got  %#v\n want %#v", got, want)
	}
}

// A pane's cwd of ~ or ~/… is the server's home, which Rex does not expand; a
// cwd that is not home-relative is kept as it is.
func TestNewSessionFromLayoutExpandsHomeInCwd(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	c, f := layoutCtx(t, `{"layouts":[{"name":"home","tabs":[{"layout":{"split":"right",
	  "a":{"cwd":"~/src/app"},"b":{"cwd":"/srv/api"}}}]}]}`)
	f.Responses["session.create"] = `{"session_id":"session:new","initial_windows":[{"window_id":"win:a","block_ids":[]}]}`
	NewSessionFromLayout("home")(c, "x")
	js, _ := json.Marshal(calls(f)[0].Args)
	for _, want := range []string{`"cwd":"` + home + `/src/app"`, `"cwd":"/srv/api"`} {
		if !strings.Contains(string(js), want) {
			t.Errorf("session.create %s: want %s", js, want)
		}
	}
	if strings.Contains(string(js), "~") {
		t.Errorf("session.create %s: a ~ was sent to Rex", js)
	}
}
