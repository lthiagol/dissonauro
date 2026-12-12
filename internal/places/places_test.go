package places

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/lthiagol/dissonauro/internal/rex"
)

// server answers like a Rex server holding sessions, each a view JSON.
// status and titles are by block id; a block missing from them fails.
func server(sessions [][2]string, views map[string]string, status, titles map[string]string) *rex.Fake {
	f := rex.NewFake()
	list := `{"sessions":[`
	for i, s := range sessions {
		if i > 0 {
			list += ","
		}
		list += fmt.Sprintf(`{"session_id":%q,"label":%q}`, s[0], s[1])
	}
	f.Responses["session.list"] = list + "]}"
	f.Handler = func(session, method string, args map[string]any) (string, error, bool) {
		switch method {
		case "session.view":
			v, ok := views[session]
			if !ok {
				return "", errors.New("no view"), true
			}
			return v, nil, true
		case "block.method":
			b, _ := args["block_id"].(string)
			src := titles
			if args["method"] == "program_status" {
				src = status
			}
			r, ok := src[b]
			if !ok {
				return "", errors.New("failed"), true
			}
			return r, nil, true
		}
		return "", nil, false
	}
	return f
}

const viewA = `{"session_id":"s1","label":"work","active_window_id":"w1","windows":[
 {"window_id":"w1","label":"code","focused_block_id":"b2","layers":[
  {"kind":"tiled","layout":{"split":{"direction":"horizontal","before":{"block_id":"b2"},"after":{"block_id":"b1"}}},
   "blocks":[{"block_id":"b1","label":"shell"},{"block_id":"b2","label":"editor"}]},
  {"kind":"floating","blocks":[{"block_id":"ov","label":"dz:overlay"}]},
  {"kind":"floating","blocks":[{"block_id":"lg","label":"dz:lazygit"}]}]}]}`

const viewB = `{"session_id":"r1","label":"remote","active_window_id":"x1","windows":[
 {"window_id":"x1","label":"main","layers":[{"kind":"tiled","layout":{"block_id":"c1"},"blocks":[{"block_id":"c1","label":"shell"}]}]}]}`

func TestReadServer(t *testing.T) {
	f := server([][2]string{{"s1", "work"}}, map[string]string{"s1": viewA},
		map[string]string{"b1": `{"records":[{"state":"blocked","app":"claude-code","msg":"approve?"}]}`, "b2": `{"records":[]}`},
		map[string]string{"b1": `{"title":"fix tests"}`, "lg": `{"title":""}`})
	s := Read(f, Host{Label: LocalLabel}, "ov")
	if s.Unreachable || len(s.Sessions) != 1 {
		t.Fatalf("got %+v", s)
	}
	ss := s.Sessions[0]
	if ss.Label != "work" || ss.ActiveWindow != "w1" || len(ss.Windows) != 1 {
		t.Fatalf("session %+v", ss)
	}
	ps := ss.Windows[0].Panes
	if len(ps) != 3 {
		t.Fatalf("panes %+v (the overlay must be skipped)", ps)
	}
	if ps[0].BlockID != "b2" || ps[1].BlockID != "b1" || ps[2].BlockID != "lg" || !ps[2].Float || ps[0].Float {
		t.Fatalf("order or floats: %+v", ps)
	}
	if ps[1].Agent == nil || ps[1].Agent.State != "blocked" || ps[1].Agent.App != "claude-code" || ps[1].Title != "fix tests" {
		t.Fatalf("b1 %+v", ps[1])
	}
	// b2: no records, title failed; lg: status failed.
	if ps[0].Agent != nil || ps[0].Title != "" || ps[0].Name() != "editor" || ps[2].Agent != nil {
		t.Fatalf("failures must leave fields empty: %+v", ps)
	}
	for _, c := range f.Calls {
		if c.Method == "block.method" && c.Args["block_id"] == "ov" {
			t.Fatal("the overlay's block was read")
		}
		if c.Method == "session.view" && c.Session != "s1" {
			t.Fatalf("session.view on %q", c.Session)
		}
	}
	if got := Count(ss.Panes()).String(); got != "◉1" {
		t.Fatalf("tally %q", got)
	}
}

func TestReadMultiServerAndUnreachable(t *testing.T) {
	local := server([][2]string{{"s1", "work"}}, map[string]string{"s1": viewA}, nil, nil)
	local.Servers = map[string]*rex.Fake{
		"unix:///b.sock": server([][2]string{{"r1", "remote"}}, map[string]string{"r1": viewB},
			map[string]string{"c1": `{"records":[{"state":"working","app":"claude-code"}]}`}, nil),
	}
	b := Read(local, Host{Label: "box", Server: "unix:///b.sock"}, "ov")
	if b.Unreachable || len(b.Sessions) != 1 || b.Sessions[0].Windows[0].Panes[0].Agent.State != "working" {
		t.Fatalf("box %+v", b)
	}
	gone := Read(local, Host{Label: "gone", Server: "gone"}, "ov")
	if !gone.Unreachable || gone.Label != "gone" || gone.Err == "" {
		t.Fatalf("gone %+v", gone)
	}
}

// The sessions update runs in (dz-update-…) are not listed, so the navigatrs,
// the search and the session counts skip them. Other dz- sessions are listed.
func TestReadHidesUpdatesSessions(t *testing.T) {
	f := server([][2]string{{"s1", "work"}, {"w1", "dz-watch"}, {"u1", "dz-update-12-ab"}},
		map[string]string{"s1": viewA}, nil, nil)
	s := Read(f, Host{Label: LocalLabel}, "ov")
	if len(s.Sessions) != 2 || s.Sessions[0].ID != "s1" || s.Sessions[1].ID != "w1" {
		t.Fatalf("sessions %+v, want work and dz-watch", s.Sessions)
	}
	for _, c := range f.Calls {
		if c.Method == "session.view" && c.Session == "u1" {
			t.Errorf("read the hidden session %q", c.Session)
		}
	}
}

// A host with no endpoint is not called: it is a server saying it has none.
func TestReadNoEndpoint(t *testing.T) {
	f := rex.NewFake()
	s := Read(f, Host{Label: "nowhere", NoEndpoint: true}, "")
	if !s.Unreachable || !s.NoEndpoint || s.Err != "no endpoint" || s.Label != "nowhere" {
		t.Fatalf("got %+v", s)
	}
	if got := f.Methods(); len(got) != 0 {
		t.Errorf("called a host with no endpoint: %v", got)
	}
}

func TestReadTimesOut(t *testing.T) {
	old := Timeout
	Timeout = 50 * time.Millisecond
	defer func() { Timeout = old }()
	f := rex.NewFake()
	f.Handler = func(_, method string, _ map[string]any) (string, error, bool) {
		if method == "session.list" {
			time.Sleep(time.Second)
		}
		return "", nil, false
	}
	start := time.Now()
	s := Read(f, Host{Label: "slow"}, "")
	if !s.Unreachable || time.Since(start) > 500*time.Millisecond {
		t.Fatalf("got %+v after %v", s, time.Since(start))
	}
}

func TestHostsFile(t *testing.T) {
	p := t.TempDir() + "/hosts"
	if err := writeFile(p, "box unix:///b.sock\n"); err != nil {
		t.Fatal(err)
	}
	hs, err := Hosts(p, func(...string) ([]byte, error) { t.Fatal("rex hosts list was run"); return nil, nil }, "")
	if err != nil || len(hs) != 1 || hs[0].Label != "box" || hs[0].Server != "unix:///b.sock" {
		t.Fatalf("got %v %v", hs, err)
	}
}

// This server is listed in its own hosts list, by its host_id or its endpoint
// (REX_SERVER): it is not read a second time.
func TestHostsDropsThisServer(t *testing.T) {
	run := func(args ...string) ([]byte, error) {
		if args[0] == "hosts" {
			return []byte(`{"hosts":[{"label":"me","endpoints":["tcp://me"],"host_id":"local-id"},` +
				`{"label":"twin","endpoints":["unix:///me.sock"]},{"label":"box","endpoints":["unix:///b.sock"]}]}`), nil
		}
		return []byte(`{"host_id":"local-id"}`), nil
	}
	hs, err := Hosts("", run, "unix:///me.sock")
	if err != nil || len(hs) != 1 || hs[0].Label != "box" {
		t.Fatalf("got %v %v, want only box", hs, err)
	}
}

func writeFile(p, s string) error { return os.WriteFile(p, []byte(s), 0o644) }
