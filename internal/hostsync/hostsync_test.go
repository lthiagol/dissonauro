package hostsync

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/lthiagol/dissonauro/internal/rex"
)

func TestDiff(t *testing.T) {
	c := Entry{Label: "c", Endpoints: []string{"unix://c"}}
	stale := Entry{Label: "stale", Endpoints: []string{"unix://gone"}, ID: "host:s"}
	storedC := Entry{Label: "c", Endpoints: []string{"unix://c"}, ID: "host:c"}
	storedCOther := Entry{Label: "c", Endpoints: []string{"unix://c2"}, ID: "host:c"}
	for _, tc := range []struct {
		name   string
		target []Entry
		have   []Entry
		prune  bool
		add    []string
		change []string
		remove []string
	}{
		{"missing is added", []Entry{c}, nil, false, []string{"c"}, nil, nil},
		{"other endpoint is changed", []Entry{c}, []Entry{storedCOther}, false, nil, []string{"c"}, nil},
		{"stale is kept without prune", []Entry{c}, []Entry{storedC, stale}, false, nil, nil, nil},
		{"prune removes stale", []Entry{c}, []Entry{storedC, stale}, true, nil, nil, []string{"stale"}},
		{"prune still adds and changes", []Entry{c}, []Entry{storedCOther, stale}, true, nil, []string{"c"}, []string{"stale"}},
		{"same list is in sync", []Entry{c}, []Entry{storedC}, false, nil, nil, nil},
		{"label case is a change", []Entry{c}, []Entry{{Label: "C", Endpoints: []string{"unix://c"}, ID: "host:c"}}, false, nil, []string{"c"}, nil},
		{"empty target keeps all without prune", nil, []Entry{storedC}, false, nil, nil, nil},
		{"empty target removes all with prune", nil, []Entry{storedC}, true, nil, nil, []string{"c"}},
	} {
		p := Diff(tc.target, tc.have, tc.prune)
		if got := labels(p.Add); !reflect.DeepEqual(got, tc.add) {
			t.Errorf("%s: add %v, want %v", tc.name, got, tc.add)
		}
		if got := labels(p.Change); !reflect.DeepEqual(got, tc.change) {
			t.Errorf("%s: change %v, want %v", tc.name, got, tc.change)
		}
		if got := labels(p.Remove); !reflect.DeepEqual(got, tc.remove) {
			t.Errorf("%s: remove %v, want %v", tc.name, got, tc.remove)
		}
	}
}

func labels(es []Entry) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.Label)
	}
	return out
}

func TestDiffKeepsTheStoredIDOfAChangedHost(t *testing.T) {
	p := Diff([]Entry{{Label: "c", Endpoints: []string{"unix://c"}, ID: "host:source"}},
		[]Entry{{Label: "c", Endpoints: []string{"unix://old"}, ID: "host:mine"}}, false)
	if len(p.Change) != 1 || p.Change[0].ID != "host:mine" || !reflect.DeepEqual(p.Change[0].Endpoints, []string{"unix://c"}) {
		t.Errorf("change = %+v, want the stored id with the source endpoints", p.Change)
	}
}

func TestTargetSkipsTheHostItself(t *testing.T) {
	src := []reached{
		{Reach: "box", Entry: Entry{Label: "box", Endpoints: []string{"unix://b"}}},
		{Reach: "c", Entry: Entry{Label: "c", Endpoints: []string{"unix://c"}}},
		// Named by an endpoint the box also has: it is the box too.
		{Reach: "alias", Entry: Entry{Label: "alias", Endpoints: []string{"unix://b"}}},
	}
	if got := labels(target(src, src[0])); !reflect.DeepEqual(got, []string{"c"}) {
		t.Errorf("target for box = %v, want [c]", got)
	}
	// A label is matched ignoring case, as rex does: "C" is c itself.
	src[1].Label = "C"
	if got := labels(target(src, src[1])); !reflect.DeepEqual(got, []string{"box", "alias"}) {
		t.Errorf("target for c = %v, want [box alias]", got)
	}
}

// lists is a source of three servers: box (which holds a stale host), c and
// d, which already holds what the source says. Servers are keyed by their
// endpoints, which is how they are reached.
func lists(t *testing.T) (*rex.Fake, map[string]*rex.Fake) {
	t.Helper()
	local := rex.NewFake()
	local.Responses["hosts.list"] = `{"hosts":[
		{"label":"box","endpoints":["unix://b"],"id":"host:box-src"},
		{"label":"c","endpoints":["unix://c"],"id":"host:c-src"},
		{"label":"d","endpoints":["unix://d"],"id":"host:d-src"}]}`
	servers := map[string]*rex.Fake{
		"unix://b": rex.NewFake(),
		"unix://c": rex.NewFake(),
		"unix://d": rex.NewFake(),
	}
	servers["unix://b"].Responses["hosts.list"] = `{"hosts":[
		{"label":"stale","endpoints":["unix://gone"],"id":"host:s","updated_at":"2026-01-01T00:00:00Z"}]}`
	servers["unix://d"].Responses["hosts.list"] = `{"hosts":[
		{"label":"box","endpoints":["unix://b"],"id":"host:1"},
		{"label":"c","endpoints":["unix://c"],"id":"host:2"}]}`
	local.Servers = servers
	return local, servers
}

func TestSyncWritesTheDifference(t *testing.T) {
	local, servers := lists(t)
	var out bytes.Buffer
	if err := Sync(Options{Local: local, Prune: true, Out: &out}); err != nil {
		t.Fatal(err)
	}
	want := "box: synced (+2 ~0 -1)\nc: synced (+2 ~0 -0)\nd: already in sync\n"
	if out.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", out.String(), want)
	}
	// box loses its stale host and gets c and d; the removal comes first.
	if got := servers["unix://b"].Methods(); !reflect.DeepEqual(got, []string{"hosts.list", "hosts.remove", "hosts.put", "hosts.put"}) {
		t.Fatalf("box calls %v", got)
	}
	if rm := servers["unix://b"].Calls[1].Args; !reflect.DeepEqual(rm, map[string]any{"id": "host:s"}) {
		t.Errorf("remove args %v", rm)
	}
	// A new host is put without an id, so the server makes one; the server's
	// own fields do not go along.
	put := servers["unix://b"].Calls[2].Args["host"].(map[string]any)
	if _, has := put["id"]; has {
		t.Errorf("new host sent with an id: %v", put)
	}
	if _, has := put["updated_at"]; has {
		t.Errorf("new host sent with updated_at: %v", put)
	}
	if put["label"] != "c" || !reflect.DeepEqual(put["endpoints"], []any{"unix://c"}) {
		t.Errorf("put of c = %v", put)
	}
	// c never gets its own entry.
	for _, call := range servers["unix://c"].Calls {
		if call.Method == "hosts.put" && call.Args["host"].(map[string]any)["label"] == "c" {
			t.Errorf("c was given its own entry: %v", call.Args)
		}
	}
	if got := servers["unix://d"].Methods(); !reflect.DeepEqual(got, []string{"hosts.list"}) {
		t.Errorf("d was written to: %v", got)
	}
}

func TestSyncDryRunWritesNothing(t *testing.T) {
	local, servers := lists(t)
	var out bytes.Buffer
	if err := Sync(Options{Local: local, DryRun: true, Prune: true, Out: &out}); err != nil {
		t.Fatal(err)
	}
	want := "box: would sync (+2 ~0 -1)\n  + c unix://c\n  + d unix://d\n  - stale unix://gone\n" +
		"c: would sync (+2 ~0 -0)\n  + box unix://b\n  + d unix://d\n" +
		"d: already in sync\n"
	if out.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", out.String(), want)
	}
	for name, s := range servers {
		for _, m := range s.Methods() {
			if m != "hosts.list" {
				t.Errorf("dry run called %s on %s", m, name)
			}
		}
	}
}

func TestSyncHostLines(t *testing.T) {
	local, servers := lists(t)
	delete(servers, "unix://b") // box does not answer
	servers["unix://c"].Errors["hosts.put"] = errors.New("hosts.put: conflict: no")
	var out bytes.Buffer
	if err := Sync(Options{Local: local, Out: &out}); err != nil {
		t.Fatal(err)
	}
	want := "box: unreachable\nc: failed: hosts.put: conflict: no\nd: already in sync\n"
	if out.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", out.String(), want)
	}
}

// Without Prune a sync only adds and changes: the stale host stays, in the dry
// run's output as in the writes.
func TestSyncKeepsExtraWithoutPrune(t *testing.T) {
	local, servers := lists(t)
	var out bytes.Buffer
	if err := Sync(Options{Local: local, DryRun: true, Out: &out}); err != nil {
		t.Fatal(err)
	}
	if want := "box: would sync (+2 ~0 -0)\n  + c unix://c\n  + d unix://d\n" +
		"c: would sync (+2 ~0 -0)\n  + box unix://b\n  + d unix://d\n" +
		"d: already in sync\n"; out.String() != want {
		t.Errorf("dry run:\n%s\nwant:\n%s", out.String(), want)
	}
	out.Reset()
	if err := Sync(Options{Local: local, Out: &out}); err != nil {
		t.Fatal(err)
	}
	if want := "box: synced (+2 ~0 -0)\nc: synced (+2 ~0 -0)\nd: already in sync\n"; out.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", out.String(), want)
	}
	for _, c := range servers["unix://b"].Calls {
		if c.Method == "hosts.remove" {
			t.Errorf("a sync without prune removed %v", c.Args)
		}
	}
}

func TestSyncHostsFileReachesByEndpoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(path, []byte("# two servers\nbox unix://b\nc unix://c\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	local := rex.NewFake()
	local.Servers = map[string]*rex.Fake{"unix://b": rex.NewFake(), "unix://c": rex.NewFake()}
	var out bytes.Buffer
	if err := Sync(Options{Local: local, HostsFile: path, Out: &out}); err != nil {
		t.Fatal(err)
	}
	if want := "box: synced (+1 ~0 -0)\nc: synced (+1 ~0 -0)\n"; out.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", out.String(), want)
	}
	put := local.Servers["unix://b"].Calls[len(local.Servers["unix://b"].Calls)-1].Args["host"]
	if want := map[string]any{"label": "c", "endpoints": []any{"unix://c"}}; !reflect.DeepEqual(put, want) {
		t.Errorf("put = %v, want %v", put, want)
	}
	for _, m := range local.Methods() {
		if m == "hosts.list" {
			t.Errorf("a hosts file still read this server's list: %v", local.Methods())
		}
	}
}

// This server is in its own list (its host_id is local-id). Sync must never
// write it: the others get it as an entry and keep it on the next run.
func TestSyncNeverWritesThisServer(t *testing.T) {
	local := rex.NewFake()
	local.Responses["server.status"] = `{"host_id":"local-id"}`
	local.Responses["hosts.list"] = `{"hosts":[
		{"label":"a","endpoints":["unix://a"],"host_id":"local-id","id":"host:a"},
		{"label":"b","endpoints":["unix://b"],"id":"host:b"}]}`
	self := rex.NewFake()
	b := rex.NewFake()
	local.Servers = map[string]*rex.Fake{"unix://a": self, "unix://b": b}
	var out bytes.Buffer
	if err := Sync(Options{Local: local, Out: &out}); err != nil {
		t.Fatal(err)
	}
	if want := "a: this server\nb: synced (+1 ~0 -0)\n"; out.String() != want {
		t.Errorf("first run:\n%s\nwant:\n%s", out.String(), want)
	}
	if got := self.Methods(); len(got) != 0 {
		t.Errorf("this server was called: %v", got)
	}
	if got := b.Methods(); !reflect.DeepEqual(got, []string{"hosts.list", "server.status", "hosts.put"}) {
		t.Fatalf("b calls %v", got)
	}
	// b keeps this server's entry, as the source names it.
	if put := b.Calls[2].Args["host"].(map[string]any); put["label"] != "a" || !reflect.DeepEqual(put["endpoints"], []any{"unix://a"}) {
		t.Errorf("put of a = %v", put)
	}
	// The second run finds a on b, as the first run put it there.
	b.Responses["hosts.list"] = `{"hosts":[{"label":"a","endpoints":["unix://a"],"host_id":"local-id","id":"host:new"}]}`
	out.Reset()
	if err := Sync(Options{Local: local, Out: &out}); err != nil {
		t.Fatal(err)
	}
	if want := "a: this server\nb: already in sync\n"; out.String() != want {
		t.Errorf("second run:\n%s\nwant:\n%s", out.String(), want)
	}
	if got := b.Methods(); !reflect.DeepEqual(got, []string{"hosts.list", "server.status", "hosts.put", "hosts.list", "server.status"}) {
		t.Errorf("second run wrote to b: %v", got)
	}
}

// A server that has no host_id in the list is this server by its endpoint
// (REX_SERVER), or by the host_id it reports.
func TestSyncFindsThisServerByEndpointOrStatus(t *testing.T) {
	local := rex.NewFake()
	local.Responses["server.status"] = `{"host_id":"local-id"}`
	local.Responses["hosts.list"] = `{"hosts":[
		{"label":"alias","endpoints":["unix://local"]},
		{"label":"twin","endpoints":["unix://t"]}]}`
	twin := rex.NewFake()
	twin.Responses["server.status"] = `{"host_id":"local-id"}`
	local.Servers = map[string]*rex.Fake{"unix://t": twin}
	var out bytes.Buffer
	if err := Sync(Options{Local: local, LocalServer: "unix://local", Out: &out}); err != nil {
		t.Fatal(err)
	}
	if want := "alias: this server\ntwin: this server\n"; out.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", out.String(), want)
	}
	if got := twin.Methods(); !reflect.DeepEqual(got, []string{"hosts.list", "server.status"}) {
		t.Errorf("twin calls %v: it was written to or not checked", got)
	}
}

// A host with no endpoint cannot be reached, so it is reported and not synced,
// and no other host is given it (it could not be stored there either).
func TestSyncSkipsAHostWithNoEndpoint(t *testing.T) {
	local := rex.NewFake()
	local.Responses["hosts.list"] = `{"hosts":[
		{"label":"b","endpoints":["unix://b"]},
		{"label":"nowhere","endpoints":[]}]}`
	b := rex.NewFake()
	local.Servers = map[string]*rex.Fake{"unix://b": b}
	var out bytes.Buffer
	if err := Sync(Options{Local: local, Out: &out}); err != nil {
		t.Fatal(err)
	}
	if want := "b: already in sync\nnowhere: no endpoint\n"; out.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", out.String(), want)
	}
	for _, m := range append(local.Methods(), b.Methods()...) {
		if m == "hosts.put" || m == "hosts.remove" {
			t.Errorf("wrote a list for a host with no endpoint: %v", m)
		}
	}
}

func TestSyncEmptyListAndUnreadableList(t *testing.T) {
	local := rex.NewFake()
	var out bytes.Buffer
	if err := Sync(Options{Local: local, Out: &out}); err != nil {
		t.Fatal(err)
	}
	if out.String() != "no hosts in the list: nothing to sync\n" {
		t.Errorf("empty list: %q", out.String())
	}
	local.Errors["hosts.list"] = errors.New("hosts.list: boom")
	err := Sync(Options{Local: local, Out: &out})
	if err == nil || !strings.Contains(err.Error(), "cannot list the hosts") {
		t.Errorf("unreadable list: err = %v", err)
	}
}
