package watch

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lthiagol/dissonauro/internal/rex"
)

const (
	noFloatView = `{"session_id":"s1","windows":[{"window_id":"w1","layers":[{"kind":"tiled","blocks":[{"block_id":"b1","label":"T"}]}]}]}`
	floatView   = `{"session_id":"s1","windows":[{"window_id":"w1","layers":[{"kind":"tiled","blocks":[{"block_id":"b1","label":"T"}]},{"kind":"float","blocks":[{"block_id":"f1","label":"dz:alert"}]}]}]}`
	appClients  = `{"clients":[{"client_id":"cli","info":{"kind":"cli"}},{"client_id":"app1","info":{"kind":"app","label":"ipad"}}]}`
	titleAnswer = `{"title":"build"}`
)

func notifier(f *rex.Fake, log *bytes.Buffer) *Notifier {
	return &Notifier{
		Client: func(string) rex.Client { return f },
		Dir:    "/state",
		Exe:    "/bin/dissonauro",
		Env:    map[string]string{"REX_SERVER": "unix:///sock"},
		Log:    log,
	}
}

// newFake is a server where the session has no float yet, the pane is titled
// build and an app shows the session.
func newFake() *rex.Fake {
	f := rex.NewFake()
	f.Responses["session.view"] = noFloatView
	f.Responses["session.list_clients"] = appClients
	f.Responses["block.method"] = titleAnswer
	return f
}

func alert(block string) Alert {
	return Alert{Session: "s1", Block: block, State: "blocked", App: "dzdemo"}
}

func calls(f *rex.Fake, method string) []rex.Call {
	var out []rex.Call
	for _, c := range f.Calls {
		if c.Method == method {
			out = append(out, c)
		}
	}
	return out
}

func TestNotifyQueuesMarksAndOpensTheFloat(t *testing.T) {
	dir := t.TempDir()
	f := newFake()
	var log bytes.Buffer
	n := notifier(f, &log)
	n.Dir = dir
	n.Notify(alert("b1"))

	q, err := Queue(dir, "s1")
	if err != nil || len(q) != 1 || q[0].Block != "b1" || q[0].Title != "build" || q[0].State != "blocked" {
		t.Errorf("queue %+v, err %v", q, err)
	}
	if len(f.Dos) != 1 || f.Dos[0].Client != "app1" || f.Dos[0].Action != "client.tab.unread" || f.Dos[0].Args["block_id"] != "b1" {
		t.Errorf("dos %+v", f.Dos)
	}
	nl := calls(f, "session.new_layer")
	if len(nl) != 1 {
		t.Fatalf("new_layer calls %d, want 1", len(nl))
	}
	a := nl[0].Args
	layout := a["layout"].(map[string]any)["block"].(map[string]any)
	opts := layout["options"].(map[string]any)
	if a["focus"] != false || a["session_id"] != "s1" || layout["label"] != FloatLabel {
		t.Errorf("float args %+v", a)
	}
	if cmd := opts["command"].([]any); len(cmd) != 6 || cmd[0] != "/bin/dissonauro" || cmd[1] != "alert" || cmd[5] != "s1" {
		t.Errorf("float command %v", cmd)
	}
	if env := opts["env"].(map[string]any); env["REX_SERVER"] != "unix:///sock" {
		t.Errorf("float env %v", env)
	}
	if log.Len() != 0 {
		t.Errorf("log: %s", log.String())
	}
}

// The alert float draws with the look the watcher was given.
func TestNotifyPassesTheLookToTheFloat(t *testing.T) {
	f := newFake()
	var log bytes.Buffer
	n := notifier(f, &log)
	n.Dir = t.TempDir()
	n.Theme, n.Icons = "terminal", "plain"
	n.Notify(alert("b1"))
	nl := calls(f, "session.new_layer")
	if len(nl) != 1 {
		t.Fatalf("new_layer calls %d, want 1", len(nl))
	}
	opts := nl[0].Args["layout"].(map[string]any)["block"].(map[string]any)["options"].(map[string]any)
	want := []any{"/bin/dissonauro", "alert", "--state-dir", n.Dir, "--session", "s1", "--theme", "terminal", "--icons", "plain"}
	if cmd := opts["command"].([]any); !reflect.DeepEqual(cmd, want) {
		t.Errorf("float command %v, want %v", cmd, want)
	}
}

func TestNotifyWithoutAnAppOnlyQueuesAndOpens(t *testing.T) {
	f := newFake()
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"cli","info":{"kind":"cli"}}]}`
	var log bytes.Buffer
	n := notifier(f, &log)
	n.Dir = t.TempDir()
	n.Notify(alert("b1"))
	if len(f.Dos) != 0 {
		t.Errorf("marked unread with no app: %+v", f.Dos)
	}
	if len(calls(f, "session.new_layer")) != 1 || log.Len() != 0 {
		t.Errorf("float or log wrong; log %q", log.String())
	}
}

func TestNotifyKeepsOneFloatPerSession(t *testing.T) {
	f := newFake()
	f.Responses["session.view"] = floatView
	var log bytes.Buffer
	n := notifier(f, &log)
	n.Dir = t.TempDir()
	n.Notify(alert("b1"))
	n.Notify(alert("b2"))
	if got := len(calls(f, "session.new_layer")); got != 0 {
		t.Errorf("new_layer calls %d with a float open, want 0", got)
	}
	if q, _ := Queue(n.Dir, "s1"); len(q) != 2 {
		t.Errorf("queue %+v, want both alerts queued", q)
	}
}

func TestNotifyTitleFallsBackToTheApp(t *testing.T) {
	f := newFake()
	f.Responses["block.method"] = `{"title":""}`
	var log bytes.Buffer
	n := notifier(f, &log)
	n.Dir = t.TempDir()
	n.Notify(alert("b1"))
	if q, _ := Queue(n.Dir, "s1"); len(q) != 1 || q[0].Title != "dzdemo" {
		t.Errorf("queue %+v, want the app as its title", q)
	}
}

func TestNotifyLogsAFailedStepAndRunsTheRest(t *testing.T) {
	f := newFake()
	f.Errors["session.list_clients"] = errors.New("boom")
	var log bytes.Buffer
	n := notifier(f, &log)
	n.Dir = t.TempDir()
	n.Notify(alert("b1"))
	if !strings.Contains(log.String(), "could not find the app: boom") {
		t.Errorf("log %q", log.String())
	}
	if len(calls(f, "session.new_layer")) != 1 {
		t.Errorf("the float was not opened after the failed step")
	}
	if q, _ := Queue(n.Dir, "s1"); len(q) != 1 {
		t.Errorf("queue %+v", q)
	}
}

func TestFollowNotifiesEachChangeOnce(t *testing.T) {
	f := newFake()
	var opened bool
	f.Handler = func(session, method string, args map[string]any) (string, error, bool) {
		switch {
		case method == "session.new_layer":
			opened = true
			return "{}", nil, true
		case method == "session.view" && opened:
			return floatView, nil, true
		}
		return "", nil, false
	}
	var log bytes.Buffer
	n := notifier(f, &log)
	n.Dir = t.TempDir()
	tr := NewTracker(time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC), []string{"blocked"})
	input := strings.Join([]string{
		statusLine,  // blocked: alert
		processLine, // not a status
		statusLine,  // blocked again: no change
		clearedLine, // cleared: no alert
		statusLine,  // blocked again: alert
		"garbage",   // not JSON: said once
	}, "\n")
	Follow(strings.NewReader(input), tr, n, &log)

	if q, _ := Queue(n.Dir, "session:s1"); len(q) != 2 {
		t.Errorf("queue %+v, want two alerts", q)
	}
	if got := len(calls(f, "session.new_layer")); got != 1 {
		t.Errorf("floats opened %d, want 1", got)
	}
	if !strings.Contains(log.String(), "cannot read an event") {
		t.Errorf("log %q", log.String())
	}
}
