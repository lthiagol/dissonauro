package update

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	for _, c := range []struct {
		exit   int
		screen string
		want   string
	}{
		{0, "wrote /x/dissonauro\nupdated v0.1.0 → v0.2.0\n", "updated to v0.2.0"},
		{0, "already at v0.2.0\n", "already v0.2.0"},
		{127, "sh: 1: dissonauro: not found\n", "not installed: run " + InstallLine + " there"},
		{1, "dissonauro update: cannot reach the releases: timeout\n\n", "failed: cannot reach the releases: timeout"},
		{1, "", "failed: exit status 1"},
		{0, "this is a dev build: not updating (use --force to replace it with the latest release)\n",
			"this is a dev build: not updating (use --force to replace it with the latest release)"},
	} {
		if got := Classify(c.exit, c.screen); got != c.want {
			t.Errorf("Classify(%d, %q) = %q, want %q", c.exit, c.screen, got, c.want)
		}
	}
}

// fakeRex answers rex commands per server ("" is the local one) and records
// them.
type fakeRex struct {
	calls []string
	hosts string
	// status is server.status's answer on this server (its host_id).
	status string
	down   map[string]bool
	exit   map[string]string // server -> wait --json output
	scr    map[string]string
	// lost: new fails after the server made the session; killErr: kill fails.
	lost    map[string]bool
	killErr map[string]string
	// waiting, when set, is told when wait starts and wait then blocks.
	waiting chan struct{}
	block   chan struct{}
}

func (f *fakeRex) run(args ...string) ([]byte, error) {
	f.calls = append(f.calls, strings.Join(args, " "))
	if args[0] == "hosts" {
		return []byte(f.hosts), nil
	}
	server := ""
	if len(args) > 2 && args[1] == "-S" {
		server, args = args[2], args[3:]
	} else {
		args = args[1:]
	}
	switch args[0] {
	case "api":
		return []byte(f.status), nil
	case "new":
		if f.down[server] {
			return nil, errors.New(`host "` + server + `" could not be reached: dial failed`)
		}
		if f.lost[server] {
			return nil, errors.New("timed out")
		}
		return []byte(`{"session_id":"session:1","initial_windows":[{"block_ids":["block:1"]}]}`), nil
	case "wait":
		if f.waiting != nil {
			f.waiting <- struct{}{}
			<-f.block
		}
		return []byte(f.exit[server]), errors.New("exit status")
	case "kill":
		if e := f.killErr[server]; e != "" {
			return nil, errors.New(e)
		}
	case "capture":
		return []byte(f.scr[server]), nil
	}
	return nil, nil
}

func TestAll(t *testing.T) {
	f := &fakeRex{
		hosts: `{"home":{"label":"","this_machine":true},"hosts":[{"label":"bee","endpoints":["tcp://b"]},{"label":"dead","endpoints":["tcp://dead"]},{"label":"cee","endpoints":["tcp://c"]},{"label":"nowhere","endpoints":[]}],"warnings":[]}`,
		down:  map[string]bool{"tcp://dead": true},
		exit:  map[string]string{"unix:///sb/l.sock": `{"exit_code":0}`, "tcp://b": `{"exit_code":0}`, "tcp://c": `{"exit_code":127}`},
		scr:   map[string]string{"unix:///sb/l.sock": "updated v1 → v2\n", "tcp://b": "already at v2\n"},
	}
	var out bytes.Buffer
	err := All(AllOptions{Rex: f.run, Args: []string{"--check"}, Env: []string{"DZ_BASE_URL=http://x"}, Out: &out, Local: "unix:///sb/l.sock", Label: "dz-t"})
	if err != nil {
		t.Fatal(err)
	}
	want := "local: updated to v2\nbee: already v2\ndead: unreachable\ncee: not installed: run " + InstallLine + " there\nnowhere: no endpoint\n"
	if out.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", out.String(), want)
	}
	joined := strings.Join(f.calls, "\n")
	for _, s := range []string{
		"--autostart=false -S unix:///sb/l.sock new dz-t --keep-open --json --env DZ_BASE_URL=http://x -- dissonauro update --check",
		"--autostart=false -S tcp://b kill dz-t",
		"--autostart=false -S unix:///sb/l.sock kill dz-t",
		"hosts list --json",
	} {
		if !strings.Contains(joined, s) {
			t.Errorf("no call %q in:\n%s", s, joined)
		}
	}
	if strings.Contains(joined, "-S tcp://dead kill") || strings.Contains(joined, "-S nowhere") {
		t.Errorf("killed a session on an unreachable host:\n%s", joined)
	}
}

// A host is reached by its first endpoint, and one with none is listed as
// having no endpoint, so update --all does not visit it.
func TestHostsReachByEndpoint(t *testing.T) {
	run := func(...string) ([]byte, error) {
		return []byte(`{"hosts":[{"label":"bee","endpoints":["unix:///sb/x.sock","unix:///sb/bee.sock"]},{"label":"nowhere","endpoints":null}]}`), nil
	}
	hosts, err := Others("", run, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []Host{{Label: "bee", Server: "unix:///sb/x.sock"}, {Label: "nowhere", NoEndpoint: true}}
	if !reflect.DeepEqual(hosts, want) {
		t.Errorf("hosts = %+v, want %+v", hosts, want)
	}
}

func TestAllHostsListFails(t *testing.T) {
	err := All(AllOptions{Rex: func(...string) ([]byte, error) { return nil, errors.New("no home") }, Out: &bytes.Buffer{}})
	if err == nil || err.Error() != "cannot list the hosts: no home" {
		t.Errorf("err = %v", err)
	}
}

func TestAllNoLocalServerNamed(t *testing.T) {
	f := &fakeRex{hosts: `{"hosts":[]}`, exit: map[string]string{"": `{"exit_code":0}`}, scr: map[string]string{"": "already at v2\n"}}
	var out bytes.Buffer
	if err := All(AllOptions{Rex: f.run, Out: &out}); err != nil {
		t.Fatal(err)
	}
	if out.String() != "local: already v2\n" || strings.Contains(strings.Join(f.calls, "\n"), "-S") {
		t.Errorf("output %q, calls:\n%s", out.String(), strings.Join(f.calls, "\n"))
	}
}

func TestAllHostsFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "hosts")
	os.WriteFile(file, []byte("# sandbox\nbee unix:///sb/bee.sock\n\n"), 0o644)
	f := &fakeRex{exit: map[string]string{"unix:///sb/bee.sock": `{"exit_code":0}`, "": `{"exit_code":0}`},
		scr: map[string]string{"unix:///sb/bee.sock": "already at v2\n", "": "already at v2\n"}}
	var out bytes.Buffer
	if err := All(AllOptions{Rex: f.run, Out: &out, HostsFile: file}); err != nil {
		t.Fatal(err)
	}
	if out.String() != "local: already v2\nbee: already v2\n" {
		t.Errorf("output %q", out.String())
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c, "hosts") {
			t.Errorf("ran rex %s with a hosts file", c)
		}
	}
}

func TestHostsFileBadLine(t *testing.T) {
	file := filepath.Join(t.TempDir(), "hosts")
	os.WriteFile(file, []byte("bee\n"), 0o644)
	if _, err := HostsFromFile(file); err == nil {
		t.Error("no error for a line without an endpoint")
	}
}

// An interrupt while a host's command runs kills its session, then exits.
func TestAllInterruptKillsSession(t *testing.T) {
	f := &fakeRex{hosts: `{"hosts":[]}`, waiting: make(chan struct{}), block: make(chan struct{}),
		killErr: map[string]string{"": "timed out"}}
	sig := make(chan os.Signal, 1)
	exited := make(chan int, 1)
	// The failed kill is told on stderr, which the test reads through a pipe.
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = w
	defer func() { os.Stderr = stderr }()
	go All(AllOptions{Rex: f.run, Out: &bytes.Buffer{}, Interrupt: sig, Exit: func(c int) { exited <- c }, Label: "dz-t"})
	<-f.waiting
	sig <- os.Interrupt
	if c := <-exited; c != 130 {
		t.Errorf("exit %d, want 130", c)
	}
	if last := f.calls[len(f.calls)-1]; last != "--autostart=false kill dz-t" {
		t.Errorf("last call %q, want the kill", last)
	}
	os.Stderr = stderr
	w.Close()
	msg, _ := io.ReadAll(r)
	if want := "local: interrupted; could not close session dz-t: timed out\n"; string(msg) != want {
		t.Errorf("stderr %q, want %q", msg, want)
	}
}

// The real `rex hosts list --json` of a machine without hosts, and one entry
// with a label and one without.
func TestHosts(t *testing.T) {
	empty := `{"home": {"label": "", "endpoint": "unix:///run/user/1000/rex/server.sock", "this_machine": true, "reached": true}, "hosts": [], "warnings": []}`
	for in, want := range map[string]int{
		empty: 0,
		`{"home":{},"hosts":[{"label":"bee","endpoints":["tcp://b:1"]},{"endpoint":"tcp://x"}]}`: 1,
	} {
		h, err := Others("", func(...string) ([]byte, error) { return []byte(in), nil }, "")
		if err != nil || len(h) != want {
			t.Errorf("%s: hosts %v, err %v", in, h, err)
		}
		if want == 1 && h[0] != (Host{Label: "bee", Server: "tcp://b:1"}) {
			t.Errorf("host %v", h[0])
		}
	}
}

// A kill that fails is told on the host's line.
func TestAllKillFails(t *testing.T) {
	f := &fakeRex{hosts: `{"hosts":[]}`, exit: map[string]string{"": `{"exit_code":0}`},
		scr: map[string]string{"": "updated v1 → v2\n"}, killErr: map[string]string{"": "timed out"}}
	var out bytes.Buffer
	All(AllOptions{Rex: f.run, Out: &out, Label: "dz-t"})
	if want := "local: updated to v2; could not close session dz-t: timed out\n"; out.String() != want {
		t.Errorf("output %q, want %q", out.String(), want)
	}
}

// A lost reply to new still kills the session by its label.
func TestAllNewReplyLost(t *testing.T) {
	f := &fakeRex{hosts: `{"hosts":[]}`, lost: map[string]bool{"": true}}
	var out bytes.Buffer
	All(AllOptions{Rex: f.run, Out: &out, Label: "dz-t"})
	if out.String() != "local: failed: timed out\n" || f.calls[len(f.calls)-1] != "--autostart=false kill dz-t" {
		t.Errorf("output %q, calls:\n%s", out.String(), strings.Join(f.calls, "\n"))
	}
}

// Without a label given, each run gets its own.
func TestAllUniqueLabel(t *testing.T) {
	f := &fakeRex{hosts: `{"hosts":[]}`, exit: map[string]string{"": `{"exit_code":0}`}}
	All(AllOptions{Rex: f.run, Out: &bytes.Buffer{}})
	if !strings.Contains(f.calls[1], "new dz-update-") || strings.Contains(f.calls[1], "new dz-update ") {
		t.Errorf("new call %q", f.calls[1])
	}
}

// The host that is this server is not visited twice: its host_id is the one
// server.status reports here, or its endpoint is REX_SERVER.
func TestAllDropsThisServer(t *testing.T) {
	f := &fakeRex{
		status: `{"host_id":"local-id"}`,
		hosts: `{"hosts":[{"label":"me","endpoints":["tcp://me"],"host_id":"local-id"},` +
			`{"label":"twin","endpoints":["unix:///sb/l.sock"]},{"label":"bee","endpoints":["tcp://b"]}]}`,
		exit: map[string]string{"unix:///sb/l.sock": `{"exit_code":0}`, "tcp://b": `{"exit_code":0}`},
		scr:  map[string]string{"unix:///sb/l.sock": "already at v2\n", "tcp://b": "already at v2\n"},
	}
	var out bytes.Buffer
	if err := All(AllOptions{Rex: f.run, Out: &out, Local: "unix:///sb/l.sock", Label: "dz-t"}); err != nil {
		t.Fatal(err)
	}
	if want := "local: already v2\nbee: already v2\n"; out.String() != want {
		t.Errorf("output %q, want %q", out.String(), want)
	}
}

// Others leaves out this server by host_id or REX_SERVER, in a hosts list and
// in a hosts file, and a hosts file never runs rex.
func TestOthersLeavesOutThisServer(t *testing.T) {
	f := &fakeRex{status: `{"host_id":"local-id"}`,
		hosts: `{"hosts":[{"label":"me","endpoints":["tcp://me"],"host_id":"local-id"},` +
			`{"label":"twin","endpoints":["tcp://x","unix:///sb/l.sock"]},{"label":"bee","endpoints":["tcp://b"]}]}`}
	got, err := Others("", f.run, "unix:///sb/l.sock")
	if err != nil {
		t.Fatal(err)
	}
	if want := []Host{{Label: "bee", Server: "tcp://b"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("hosts %+v, want %+v", got, want)
	}

	file := filepath.Join(t.TempDir(), "hosts")
	os.WriteFile(file, []byte("me unix:///sb/l.sock\nbee unix:///sb/bee.sock\n"), 0o644)
	none := func(args ...string) ([]byte, error) { t.Fatalf("rex %v ran with a hosts file", args); return nil, nil }
	got, err = Others(file, none, "unix:///sb/l.sock")
	if err != nil {
		t.Fatal(err)
	}
	if want := []Host{{Label: "bee", Server: "unix:///sb/bee.sock"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("file hosts %+v, want %+v", got, want)
	}
}

// With REX_SERVER unset the hosts list's this_machine mark is this server, even
// with no host_id to match; with REX_SERVER set the mark is the CLI's machine,
// which may not be REX_SERVER's server, so it is not used.
func TestOthersThisMachineMark(t *testing.T) {
	f := &fakeRex{
		hosts: `{"hosts":[{"label":"me","endpoints":["tcp://me"],"this_machine":true},{"label":"bee","endpoints":["tcp://b"]}]}`}
	got, err := Others("", f.run, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := []Host{{Label: "bee", Server: "tcp://b"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("REX_SERVER unset: hosts %+v, want %+v", got, want)
	}
	got, err = Others("", f.run, "unix:///sb/l.sock")
	if err != nil {
		t.Fatal(err)
	}
	if want := []Host{{Label: "me", Server: "tcp://me"}, {Label: "bee", Server: "tcp://b"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("REX_SERVER set: hosts %+v, want %+v", got, want)
	}
}
