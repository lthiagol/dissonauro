package watch

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// syncBuf is a log the watcher writes from its own goroutine, read by the test.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestNextWaitDoublesUpToAMinute(t *testing.T) {
	want := []time.Duration{10 * time.Second, 20 * time.Second, 40 * time.Second, time.Minute, time.Minute}
	wait := Retry
	for _, w := range want {
		wait = nextWait(wait)
		if wait != w {
			t.Fatalf("wait %v, want %v", wait, w)
		}
	}
}

// runWith runs the watcher on a fake rex script until stop is called, and
// returns its log and the fake's attempts file.
func runWith(t *testing.T, script string, o RunOptions, stop func(log *syncBuf)) (*syncBuf, string) {
	t.Helper()
	dir := t.TempDir()
	attempts := filepath.Join(t.TempDir(), "attempts")
	bin := fakeRexScript(t, strings.ReplaceAll(script, "ATTEMPTS", attempts))
	t.Setenv("PATH", filepath.Dir(bin)+":"+os.Getenv("PATH"))
	log := &syncBuf{}
	ctx, cancel := context.WithCancel(context.Background())
	o.Ctx, o.Dir, o.Log = ctx, dir, log
	o.Notifier = &Notifier{Client: Clients(ctx), Dir: dir, Log: log}
	done := make(chan error, 1)
	go func() { done <- Run(o) }()
	stop(log)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("the watcher did not end after its context was done")
	}
	return log, attempts
}

// waitFor polls until the log holds want, for up to 10 s.
func waitFor(t *testing.T, log *syncBuf, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(log.String(), want) {
		if time.Now().After(deadline) {
			t.Fatalf("log %q, want %q", log.String(), want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A server that stays away is one failure in the log, however many tries it
// takes, and the tries back off.
func TestRunLogsTheFirstFailureOnly(t *testing.T) {
	log, attempts := runWith(t, `echo x >> ATTEMPTS; echo 'Error: server down' >&2; exit 1`,
		RunOptions{Retry: time.Millisecond, Healthy: time.Hour, LogEvery: time.Hour},
		func(*syncBuf) { time.Sleep(300 * time.Millisecond) })
	if n := strings.Count(log.String(), "rex events stopped: server down"); n != 1 {
		t.Errorf("%d first-failure lines, want 1; log:\n%s", n, log.String())
	}
	if n := strings.Count(log.String(), "still stopped"); n != 0 {
		t.Errorf("%d still-stopped lines before an hour; log:\n%s", n, log.String())
	}
	b, _ := os.ReadFile(attempts)
	tries := strings.Count(string(b), "x")
	// Each try waits longer than the one before, so 300 ms holds a few tries.
	if tries < 3 || tries > 15 {
		t.Errorf("%d tries in 300 ms, want a few with a growing wait", tries)
	}
}

// Once the server is back, the watcher says so once, and the next failure is a
// new outage, logged again.
func TestRunLogsTheRecovery(t *testing.T) {
	// The first two tries fail; the third runs until it is killed.
	script := `n=$(cat ATTEMPTS.n 2>/dev/null || echo 0); echo $((n+1)) > ATTEMPTS.n
if [ "$n" -lt 2 ]; then echo 'Error: server down' >&2; exit 1; fi
exec sleep 30`
	// Healthy is long enough that the failing tries are never taken for the
	// server back, and short enough that the run waits for it only briefly.
	log, _ := runWith(t, script, RunOptions{Retry: 20 * time.Millisecond, Healthy: 300 * time.Millisecond},
		func(log *syncBuf) { waitFor(t, log, "is back") })
	s := log.String()
	if n := strings.Count(s, "rex events stopped"); n != 1 {
		t.Errorf("%d stopped lines, want 1; log:\n%s", n, s)
	}
	if n := strings.Count(s, "is back"); n != 1 {
		t.Errorf("%d recovery lines, want 1; log:\n%s", n, s)
	}
	if !strings.Contains(s, "agent alerts off") {
		t.Errorf("no stop line; log:\n%s", s)
	}
}

// A server still away is logged again once LogEvery has passed, not on every try.
func TestRunSaysAServerStillAwayEveryLogEvery(t *testing.T) {
	log, _ := runWith(t, `echo 'Error: server down' >&2; exit 1`,
		RunOptions{Retry: time.Millisecond, Healthy: time.Hour, LogEvery: 50 * time.Millisecond},
		func(*syncBuf) { time.Sleep(500 * time.Millisecond) })
	s := log.String()
	if n := strings.Count(s, "rex events stopped"); n != 1 {
		t.Errorf("%d stopped lines, want 1; log:\n%s", n, s)
	}
	if n := strings.Count(s, "still stopped since"); n < 1 || n > 9 {
		t.Errorf("%d still-stopped lines in 500 ms with LogEvery 50 ms, want a few; log:\n%s", n, s)
	}
}
