package rex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
