package rex

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeRex writes a shell script standing in for the rex binary.
func fakeRex(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "rex")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCallArgv(t *testing.T) {
	c := &CLI{Session: "block:1", Bin: fakeRex(t, `printf '%s|' "$@"`)}
	out, err := c.Call("session.focus_block", map[string]string{"block_id": "block:2"})
	if err != nil {
		t.Fatal(err)
	}
	want := `api|call|-s|block:1|session.focus_block|{"block_id":"block:2"}|`
	if string(out) != want {
		t.Fatalf("got %s, want %s", out, want)
	}
}

func TestCallNoArgs(t *testing.T) {
	c := &CLI{Session: "block:1", Bin: fakeRex(t, `printf '%s|' "$@"`)}
	out, _ := c.Call("session.view", nil)
	if string(out) != "api|call|-s|block:1|session.view|" {
		t.Fatalf("got %s", out)
	}
}

func TestDoArgv(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	c := &CLI{Bin: fakeRex(t, `printf '%s|' "$@" > `+log)}
	if err := c.Do("client:9", "session.select", map[string]string{"session_id": "session:3"}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(log)
	if string(got) != "-C|client:9|do|session.select|session_id=session:3|" {
		t.Fatalf("got %s", got)
	}
	if err := c.Do("client:9", "session.new.on_host", nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(log); string(got) != "-C|client:9|do|session.new.on_host|" {
		t.Fatalf("got %s", got)
	}
}

func TestErrorIsStderrOnOneLine(t *testing.T) {
	c := &CLI{Session: "b", Bin: fakeRex(t, "echo 'Error: client target \"x\" not found' >&2\necho 'more' >&2\nexit 3")}
	err := c.Do("x", "session.next", nil)
	if err == nil {
		t.Fatal("want error")
	}
	if got := err.Error(); got != `session.next: client target "x" not found; more` || strings.Contains(got, "\n") {
		t.Fatalf("got %q", got)
	}
}

func TestAtTargetsServerAndSession(t *testing.T) {
	bin := fakeRex(t, `printf '%s|' "$@"`)
	c := (&CLI{Session: "block:1", Bin: bin}).At("box", "session:9")
	out, err := c.Call("session.view", nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "-S|box|api|call|-s|session:9|session.view|" {
		t.Fatalf("got %s", out)
	}
	out, _ = (&CLI{Bin: bin}).At("box", "").Call("client.list", nil)
	if string(out) != "-S|box|api|call|client.list|" {
		t.Fatalf("no session: got %s", out)
	}
	if err := (&CLI{Bin: fakeRex(t, `printf '%s|' "$@" >&2; exit 1`)}).At("box", "").Do("client:1", "session.select", map[string]string{"session_id": "s"}); err == nil || !strings.Contains(err.Error(), "-S|box|-C|client:1|do|session.select|session_id=s|") {
		t.Fatalf("Do: %v", err)
	}
}

func TestNoAutostartArgv(t *testing.T) {
	bin := fakeRex(t, `printf '%s|' "$@"`)
	out, _ := (&CLI{Bin: bin, NoAutostart: true}).Call("server.status", nil)
	if string(out) != "--autostart=false|api|call|server.status|" {
		t.Fatalf("got %s", out)
	}
	out, _ = (&CLI{Bin: bin, Server: "box", NoAutostart: true}).Call("hosts.list", nil)
	if string(out) != "--autostart=false|-S|box|api|call|hosts.list|" {
		t.Fatalf("with server: got %s", out)
	}
	// At keeps the default: a call on another server may start that one.
	out, _ = (&CLI{Bin: bin, NoAutostart: true}).At("box", "").Call("hosts.list", nil)
	if string(out) != "-S|box|api|call|hosts.list|" {
		t.Fatalf("At: got %s", out)
	}
}

// A call ends when its context is done, before its timeout: a watcher's
// SIGTERM must not wait for a server that does not answer.
func TestCallEndsWhenItsContextIsDone(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	c := &CLI{Bin: fakeRex(t, `exec sleep 10`), Ctx: ctx, Timeout: time.Minute}
	time.AfterFunc(50*time.Millisecond, cancel)
	start := time.Now()
	_, err := c.Call("session.list", nil)
	if err == nil || err.Error() != "session.list: stopped" {
		t.Fatalf("got %v, want stopped", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("call took %v after its context was done", took)
	}
}

func TestAtTimesOut(t *testing.T) {
	c := (&CLI{Bin: fakeRex(t, `exec sleep 10`)}).At("box", "").(*CLI)
	c.Timeout = 100 * time.Millisecond
	_, err := c.Call("session.list", nil)
	if err == nil || !strings.Contains(err.Error(), "no answer within") {
		t.Fatalf("got %v", err)
	}
}
