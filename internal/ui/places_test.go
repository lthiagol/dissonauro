package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lthiagol/dissonauro/internal/places"
	"github.com/lthiagol/dissonauro/internal/rex"
)

const (
	s1 = "session:01a260ce-7a4c-74a4-b5ad-25a0a51e8b10"
	w1 = "window:01a260ce-7a4d-71f0-9c54-6d9cbf8058a4"
)

// The local server: session "two" (the target's) with the fixture's window
// (target and other) and a "logs" tab; session "play" with one pane.
var localViews = map[string]string{
	s1: `{"session_id":"` + s1 + `","label":"two","active_window_id":"` + w1 + `","windows":[
	 {"window_id":"` + w1 + `","label":"code","focused_block_id":"` + target + `","layers":[
	  {"kind":"tiled","blocks":[{"block_id":"` + target + `","label":"left"},{"block_id":"` + other + `","label":"right"}]},
	  {"kind":"floating","blocks":[{"block_id":"` + self + `","label":"dz:overlay"}]}]},
	 {"window_id":"w2","label":"logs","layers":[{"kind":"tiled","blocks":[{"block_id":"block:logs","label":"tail"}]}]}]}`,
	"s2": `{"session_id":"s2","label":"play","active_window_id":"x","windows":[
	 {"window_id":"x","label":"main","focused_block_id":"block:play","layers":[{"kind":"tiled","blocks":[{"block_id":"block:play","label":"game"}]}]}]}`,
}

func serveSessions(f *rex.Fake, list string, views map[string]string, status map[string]string) {
	f.Responses["session.list"] = list
	f.Handler = func(session, method string, args map[string]any) (string, error, bool) {
		switch {
		case method == "session.view" && session != "":
			return views[session], nil, true
		case method == "block.method" && args["method"] == "program_status":
			if s, ok := status[args["block_id"].(string)]; ok {
				return s, nil, true
			}
			return `{"records":[]}`, nil, true
		case method == "block.method" && args["method"] == "title":
			return `{"title":""}`, nil, true
		}
		return "", nil, false
	}
}

// placesModel is the overlay on a local server with two sessions and, when
// remote is set, a host "box" with one session.
func placesModel(t *testing.T, remote bool) (*Model, *rex.Fake) {
	t.Helper()
	m, f := newModel(t, 90, 30)
	serveSessions(f, `{"sessions":[{"session_id":"`+s1+`","label":"two"},{"session_id":"s2","label":"play"}]}`,
		localViews, map[string]string{"block:play": `{"records":[{"state":"working","app":"claude-code"}]}`})
	if remote {
		b := rex.NewFake()
		serveSessions(b, `{"sessions":[{"session_id":"r1","label":"far"}]}`, map[string]string{
			"r1": `{"session_id":"r1","label":"far","windows":[{"window_id":"y","label":"t","layers":[{"kind":"tiled","blocks":[{"block_id":"block:far","label":"remote-shell"}]}]}]}`,
		}, map[string]string{"block:far": `{"records":[{"state":"blocked","app":"claude-code"}]}`})
		f.Servers = map[string]*rex.Fake{"unix:///b.sock": b}
		m.Hosts = func() ([]places.Host, error) {
			return []places.Host{{Label: "box", Server: "unix:///b.sock"}, {Label: "gone", Server: "gone"}}, nil
		}
	}
	return m, f
}

// run runs cmd and feeds what it sends back, batches included; held
// messages of the given types are returned instead of delivered.
func run(m *Model, cmd tea.Cmd, hold func(tea.Msg) bool) []tea.Msg {
	var held []tea.Msg
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			queue = append(queue, msg...)
		default:
			if hold != nil && hold(msg) {
				held = append(held, msg)
				continue
			}
			_, next := m.Update(msg)
			queue = append(queue, next)
		}
	}
	return held
}

func openPlaces(t *testing.T, m *Model) {
	t.Helper()
	run(m, press(m, "j"), nil)
}

// cursorID is the row id the cursor is on.
func cursorID(m *Model) string { return m.nav.cursor }

func TestRootHasGoToPlaces(t *testing.T) {
	m, _ := newModel(t, 90, 30)
	has(t, m, "go to", "j  places")
	if lineOf(t, m, "go to") > lineOf(t, m, "layers") {
		t.Error("go to must be above layers")
	}
}

func TestPlacesOpensOnTheTarget(t *testing.T) {
	m, _ := placesModel(t, false)
	openPlaces(t, m)
	has(t, m, "› places", "1 ", "two", "code", "left", "right", "logs · tail", "2 ", "play", "game", "◐ claude-code", "◐1", "esc back")
	lacks(t, m, "dz:overlay", "local")
	if want := "0/" + s1 + "/" + w1 + "/" + target; cursorID(m) != want {
		t.Fatalf("cursor %q, want %q", cursorID(m), want)
	}
}

func TestCursorSkipsHeadings(t *testing.T) {
	m, _ := placesModel(t, false)
	openPlaces(t, m)
	var seen []string
	for range 5 {
		press(m, "j")
		seen = append(seen, cursorID(m))
	}
	want := []string{other, "block:logs", "block:play", "block:play", "block:play"}
	for i, w := range want {
		if !strings.HasSuffix(seen[i], "/"+w) {
			t.Fatalf("step %d: cursor %q, want …/%s (all %v)", i, seen[i], w, seen)
		}
	}
	press(m, "k", "k", "k", "k")
	if !strings.HasSuffix(cursorID(m), "/"+target) {
		t.Fatalf("back up: %q", cursorID(m))
	}
}

func TestFoldsAreStopsAndOpen(t *testing.T) {
	m, _ := placesModel(t, false)
	openPlaces(t, m)
	press(m, " ")
	if cursorID(m) != "0/"+s1+"/"+w1 {
		t.Fatalf("space folds the tab: cursor %q", cursorID(m))
	}
	lacks(t, m, "left")
	press(m, "h")
	if cursorID(m) != "0/"+s1 {
		t.Fatalf("h on a folded tab folds the session: %q", cursorID(m))
	}
	lacks(t, m, "logs")
	press(m, "j")
	if !strings.HasSuffix(cursorID(m), "/block:play") {
		t.Fatalf("j from a folded session: %q", cursorID(m))
	}
	press(m, "k", "l")
	if !strings.HasPrefix(cursorID(m), "0/"+s1+"/") {
		t.Fatalf("l opens and enters: %q", cursorID(m))
	}
	has(t, m, "logs")
	press(m, "x")
	lacks(t, m, "logs", "game")
	press(m, "x")
	has(t, m, "logs", "game")
}

func TestFilterOpensFolds(t *testing.T) {
	m, _ := placesModel(t, false)
	openPlaces(t, m)
	press(m, "x")
	lacks(t, m, "tail")
	press(m, "/")
	typeText(m, "tail")
	has(t, m, "tail  two › logs")
	lacks(t, m, "play", "right")
	if !strings.HasSuffix(cursorID(m), "/block:logs") {
		t.Fatalf("cursor while filtered: %q", cursorID(m))
	}
}

func TestFilterEnterJumpsWhileTyping(t *testing.T) {
	m, _ := placesModel(t, false)
	openPlaces(t, m)
	press(m, "/")
	typeText(m, "tail")
	if !quits(press(m, "enter")) {
		t.Fatalf("enter while typing did not jump to the best match: %v", m.msg)
	}
}

// While the query is typed, down moves the cursor to the next match, and enter
// runs the row it is on, not the best match.
func TestFilterDownMovesTheCursorBeforeEnter(t *testing.T) {
	m, f := placesModel(t, false)
	openPlaces(t, m)
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"app1","info":{"kind":"app"}}]}`
	press(m, "/")
	typeText(m, "e")
	rows := m.navRows()
	if len(rows) < 2 {
		t.Fatalf("want two matches, got %d", len(rows))
	}
	press(m, "down")
	if cursorID(m) != rows[1].id {
		t.Fatalf("cursor %q, want the second match %q", cursorID(m), rows[1].id)
	}
	f.Calls = nil
	press(m, "enter")
	var focused bool
	for _, c := range f.Calls {
		focused = focused || c.Method == "session.focus_block" && c.Args["block_id"] == rows[1].place.Block
	}
	if !focused {
		t.Fatalf("enter did not jump to %q: calls %#v", rows[1].place.Block, f.Calls)
	}
}

// A host with no endpoint is one row that says so.
func TestPlacesShowAHostWithNoEndpoint(t *testing.T) {
	m, _ := placesModel(t, false)
	m.Hosts = func() ([]places.Host, error) {
		return []places.Host{{Label: "nowhere", NoEndpoint: true}}, nil
	}
	openPlaces(t, m)
	has(t, m, "nowhere", "no endpoint")
	lacks(t, m, "unreachable")
}

func TestServersArriveWithoutMovingTheCursor(t *testing.T) {
	m, _ := placesModel(t, true)
	held := run(m, press(m, "j"), func(msg tea.Msg) bool {
		s, ok := msg.(serverMsg)
		return ok && s.index == 1
	})
	has(t, m, "local", "box", "loading…", "gone", "unreachable")
	press(m, "j")
	moved := cursorID(m)
	for _, h := range held {
		m.Update(h)
	}
	has(t, m, "far", "remote-shell", "◉ claude-code")
	lacks(t, m, "loading…")
	if cursorID(m) != moved {
		t.Fatalf("cursor moved on arrival: %q, was %q", cursorID(m), moved)
	}
	// 1–9 number only this server's sessions.
	for _, r := range m.navRows() {
		if r.text == "far" && r.num != 0 {
			t.Errorf("a remote session is numbered %d", r.num)
		}
	}
}

func TestCursorGoesToTargetWhenThisServerArrivesLast(t *testing.T) {
	m, _ := placesModel(t, true)
	held := run(m, press(m, "j"), func(msg tea.Msg) bool {
		s, ok := msg.(serverMsg)
		return ok && s.index == 0
	})
	for _, h := range held {
		m.Update(h)
	}
	if !strings.HasSuffix(cursorID(m), "/"+target) {
		t.Fatalf("cursor %q", cursorID(m))
	}
}

func TestTapOnPaneRowJumps(t *testing.T) {
	m, f := placesModel(t, false)
	openPlaces(t, m)
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"app1","info":{"kind":"app"}}]}`
	cmd := tap(m, 20, lineOf(t, m, "game"))
	if !quits(cmd) {
		t.Fatalf("no close: %v", m.msg)
	}
	var focused bool
	for _, c := range f.Calls {
		if c.Method == "session.focus_block" && c.Session == "s2" && c.Args["block_id"] == "block:play" {
			focused = true
		}
	}
	if !focused || len(f.Dos) != 1 || f.Dos[0].Args["session_id"] != "s2" {
		t.Fatalf("calls %#v dos %#v", f.Calls, f.Dos)
	}
}

func TestDigitJumpsToSession(t *testing.T) {
	m, f := placesModel(t, false)
	openPlaces(t, m)
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"app1","info":{"kind":"app"}}]}`
	if !quits(press(m, "2")) {
		t.Fatalf("no close: %v", m.msg)
	}
	if len(f.Dos) != 1 || f.Dos[0].Args["session_id"] != "s2" {
		t.Fatalf("dos %#v", f.Dos)
	}
}

func TestRemoteJumpNotConnectedStays(t *testing.T) {
	m, f := placesModel(t, true)
	openPlaces(t, m)
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"app1","info":{"kind":"app","label":"ipad"}}]}`
	tap(m, 20, lineOf(t, m, "remote-shell"))
	has(t, m, "ipad is not connected to box: connect it in the app", "› places")
}

// actingCalls lists the methods called after the first n calls, reads
// excluded.
func actingCalls(f *rex.Fake, n int) []string {
	var out []string
	for _, c := range f.Calls[n:] {
		if c.Method != "session.list" && c.Method != "session.view" && c.Method != "block.method" {
			out = append(out, c.Method)
		}
	}
	return out
}

func TestPlacesSwallowsRootKeys(t *testing.T) {
	m, f := placesModel(t, false)
	openPlaces(t, m)
	n, dos := len(f.Calls), len(f.Dos)
	for _, k := range []string{"b", "p", "s"} {
		run(m, press(m, k), nil)
	}
	if got := actingCalls(f, n); len(got) != 0 || len(f.Dos) != dos {
		t.Fatalf("root keys acted in places: %v %#v", got, f.Dos[dos:])
	}
	if m.layer != nil {
		t.Fatal("a root layer opened under places")
	}
	has(t, m, "› places")
}

func TestEnterOnFoldedServerMovesInside(t *testing.T) {
	m, _ := placesModel(t, true)
	openPlaces(t, m)
	m.nav.folded["1"] = true
	m.nav.cursor = "1"
	press(m, "enter")
	if !strings.HasPrefix(cursorID(m), "1/") {
		t.Fatalf("cursor %q, want inside box", cursorID(m))
	}
	press(m, "j")
	if !strings.HasPrefix(cursorID(m), "1/") {
		t.Fatalf("j left box: %q", cursorID(m))
	}
}

func TestTapOnServerHeadingToggles(t *testing.T) {
	m, _ := placesModel(t, true)
	openPlaces(t, m)
	tap(m, 20, lineOf(t, m, "box"))
	if !m.nav.folded["1"] || cursorID(m) != "1" {
		t.Fatalf("tap did not fold box: %v cursor %q", m.nav.folded, cursorID(m))
	}
	tap(m, 20, lineOf(t, m, "box"))
	if m.nav.folded["1"] || !strings.HasPrefix(cursorID(m), "1/") {
		t.Fatalf("tap did not open box: %v cursor %q", m.nav.folded, cursorID(m))
	}
}

func TestDigitIgnoresFoldsAndFilter(t *testing.T) {
	m, f := placesModel(t, true)
	openPlaces(t, m)
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"app1","info":{"kind":"app"}}]}`
	m.nav.folded["0"] = true
	if !quits(press(m, "2")) {
		t.Fatalf("no close: %v", m.msg)
	}
	if len(f.Dos) != 1 || f.Dos[0].Args["session_id"] != "s2" {
		t.Fatalf("dos %#v", f.Dos)
	}
}

func TestDigitOnUnreadSessionSaysWhy(t *testing.T) {
	m, f := placesModel(t, false)
	h := f.Handler
	f.Handler = func(session, method string, args map[string]any) (string, error, bool) {
		if method == "session.view" && session == "s2" {
			return "", errors.New("boom"), true
		}
		return h(session, method, args)
	}
	openPlaces(t, m)
	n := len(f.Calls)
	press(m, "2")
	has(t, m, "could not read session 2: boom")
	if got := actingCalls(f, n); len(got) != 0 {
		t.Fatalf("calls %v", got)
	}
	press(m, "7")
	has(t, m, "no session 7")
}

func TestSessionActivePaneIsTheTarget(t *testing.T) {
	m, f := placesModel(t, false)
	// While the overlay is open it is the focused block; the target is the
	// second pane, so a first-pane fallback would be wrong.
	views := map[string]string{"s2": localViews["s2"], s1: `{"session_id":"` + s1 + `","label":"two","active_window_id":"` + w1 + `","windows":[
	 {"window_id":"` + w1 + `","label":"code","focused_block_id":"` + self + `","layers":[
	  {"kind":"tiled","blocks":[{"block_id":"` + other + `","label":"right"},{"block_id":"` + target + `","label":"left"}]},
	  {"kind":"floating","blocks":[{"block_id":"` + self + `","label":"dz:overlay"}]}]}]}`}
	serveSessions(f, `{"sessions":[{"session_id":"`+s1+`","label":"two"},{"session_id":"s2","label":"play"}]}`, views, nil)
	openPlaces(t, m)
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"app1","info":{"kind":"app"}}]}`
	n := len(f.Calls)
	press(m, "1")
	focused := false
	for _, c := range f.Calls[n:] {
		if c.Method == "session.focus_block" {
			focused = true
			if c.Args["block_id"] != target {
				t.Fatalf("focused %v, want the target", c.Args["block_id"])
			}
		}
	}
	if !focused {
		t.Fatalf("no focus: %v", m.msg)
	}
}

// A session heading with no pane to jump to says why, by its label and
// server, whether its view failed or it has no panes.
func TestRemoteSessionWithoutPaneSaysWhy(t *testing.T) {
	cases := []struct {
		name, view, want string
		err              error
	}{
		{"view fails", "", "could not read session far on box: boom", errors.New("boom")},
		{"no panes", `{"session_id":"r1","label":"far","windows":[]}`, "session far has no panes", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, f := placesModel(t, true)
			b := f.Servers["unix:///b.sock"]
			h := b.Handler
			b.Handler = func(session, method string, args map[string]any) (string, error, bool) {
				if method == "session.view" && session == "r1" {
					return c.view, c.err, true
				}
				return h(session, method, args)
			}
			openPlaces(t, m)
			n := len(f.Calls)
			tap(m, 20, lineOf(t, m, "far"))
			has(t, m, c.want, "› places")
			if got := actingCalls(f, n); len(got) != 0 {
				t.Fatalf("calls %v", got)
			}
		})
	}
}
