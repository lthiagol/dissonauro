package watch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// fakeLaunch stands in for Detach: a launched watcher takes the lock in dir,
// as the real one does, unless fail is set.
type fakeLaunch struct {
	dir     string
	calls   [][]string
	fail    error
	release func()
}

func (f *fakeLaunch) launch(argv []string, _ *os.File) error {
	f.calls = append(f.calls, argv)
	if f.fail != nil {
		return f.fail
	}
	release, err := Acquire(f.dir)
	f.release = release
	return err
}

func control(dir string, f *fakeLaunch) *Control {
	return &Control{Dir: dir, Exe: "/bin/dissonauro", Launch: f.launch}
}

func TestStartRunsTheWatcherWithItsStates(t *testing.T) {
	dir := t.TempDir()
	f := &fakeLaunch{dir: dir}
	c := control(dir, f)
	c.States = []string{"blocked", "done"}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer f.release()
	want := []string{"/bin/dissonauro", "watch", "--state-dir", dir, "--on", "blocked,done"}
	if len(f.calls) != 1 || !reflect.DeepEqual(f.calls[0], want) {
		t.Errorf("calls %q, want the watcher run as %q", f.calls, want)
	}
	if _, err := os.Stat(filepath.Join(dir, LogFile)); err != nil {
		t.Errorf("no log beside the lock: %v", err)
	}
}

// The watcher is started with the look the overlay has, so its alert floats
// draw with it.
func TestStartPassesTheLookToTheWatcher(t *testing.T) {
	dir := t.TempDir()
	f := &fakeLaunch{dir: dir}
	c := control(dir, f)
	c.Theme, c.Icons = "terminal", "plain"
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer f.release()
	want := []string{"/bin/dissonauro", "watch", "--state-dir", dir, "--on", "blocked", "--theme", "terminal", "--icons", "plain"}
	if len(f.calls) != 1 || !reflect.DeepEqual(f.calls[0], want) {
		t.Errorf("calls %q, want the watcher run with %q", f.calls, want)
	}
}

func TestStartLeavesARunningWatcherAlone(t *testing.T) {
	dir := t.TempDir()
	release, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	f := &fakeLaunch{dir: dir}
	if err := control(dir, f).Start(); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 0 {
		t.Errorf("launched %q with a watcher running, want none", f.calls)
	}
}

func TestStartSaysWhenTheLaunchFails(t *testing.T) {
	f := &fakeLaunch{fail: errors.New("no room")}
	err := control(t.TempDir(), f).Start()
	if err == nil || err.Error() != "could not start the watcher: no room" {
		t.Errorf("err %v", err)
	}
}

func TestStartSaysWhenTheWatcherNeverTakesTheLock(t *testing.T) {
	dir := t.TempDir()
	c := &Control{Dir: dir, Exe: "/bin/dissonauro", Launch: func([]string, *os.File) error { return nil }}
	err := c.Start()
	if err == nil || !strings.Contains(err.Error(), "the watcher did not start: see "+filepath.Join(dir, LogFile)) {
		t.Errorf("err %v", err)
	}
}

// Stop signals only a pid that is a dissonauro watch. The lock names a plain
// sleep here: Stop refuses it and leaves it running.
func TestStopRefusesAPidThatIsNotAWatcher(t *testing.T) {
	dir := t.TempDir()
	sleep := startProcess(t, "sleep", "30")
	release, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	writeLockPid(t, dir, sleep.pid())
	err = control(dir, &fakeLaunch{}).Stop()
	if err == nil || !strings.Contains(err.Error(), "not a dissonauro watch") {
		t.Errorf("err %v, want a refusal", err)
	}
	// A signal would end the sleep; give one a moment to land before looking.
	time.Sleep(100 * time.Millisecond)
	select {
	case <-sleep.exited:
		t.Errorf("the refused process was signalled and exited")
	default:
	}
}

// Stop ends a watcher: the process is named as one (argv[0] dissonauro, then
// watch), so it passes IsWatch, and it is ended. Its lock goes with it.
func TestStopEndsTheWatcherItSignals(t *testing.T) {
	dir := t.TempDir()
	watcher := startWatcher(t, standInSleep)
	release, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	writeLockPid(t, dir, watcher.pid())
	waitForWatch(t, watcher.pid())
	// The process dying is what drops the lock, as the real watcher's does.
	go func() {
		<-watcher.exited
		release()
	}()
	if err := control(dir, &fakeLaunch{}).Stop(); err != nil {
		t.Fatal(err)
	}
	if Running(dir) {
		t.Errorf("still running after stop")
	}
}

// Stop ends a watcher that is blocked in a rex call: the call ends with the
// watcher's context, so the watcher exits within the 3 s Stop waits.
func TestStopEndsAWatcherBlockedInACall(t *testing.T) {
	dir := t.TempDir()
	mark := filepath.Join(t.TempDir(), "called")
	// The fake rex reports a blocked pane for `rex events`, and for any other
	// call it marks that it was called and hangs, as a server that stopped
	// answering does.
	fake := fakeRexScript(t, `case "$1" in
  --autostart=false) echo '`+blockedLine+`'; exit 0 ;;
esac
touch '`+mark+`'
exec sleep 30`)
	launch := standInLaunch(t, standInWatch, "PATH="+filepath.Dir(fake)+":"+os.Getenv("PATH"))
	c := &Control{Dir: dir, Exe: "/bin/dissonauro", Launch: launch}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if pid := Pid(dir); pid > 0 && IsWatch(pid) {
			syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(mark); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the watcher never called rex")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := c.Stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if c.On() {
		t.Errorf("still running after stop")
	}
}

func TestStopWithNothingRunningIsNotAnError(t *testing.T) {
	f := &fakeLaunch{}
	if err := control(t.TempDir(), f).Stop(); err != nil {
		t.Errorf("stop of nothing: %v", err)
	}
	if len(f.calls) != 0 {
		t.Errorf("launched %q on stop", f.calls)
	}
}

func TestOnReadsTheLock(t *testing.T) {
	dir := t.TempDir()
	c := control(dir, &fakeLaunch{})
	if c.On() {
		t.Errorf("on before anything started")
	}
	release, _ := Acquire(dir)
	defer release()
	if !c.On() {
		t.Errorf("off while the lock is held")
	}
}

func TestOpenLogEmptiesALargeLog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, LogFile)
	if err := os.WriteFile(path, make([]byte, logLimit+1), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := OpenLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if fi, _ := os.Stat(path); fi.Size() != 0 {
		t.Errorf("size %d after a start, want the log emptied", fi.Size())
	}
}

func TestOpenLogKeepsASmallLogAndAppends(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, LogFile)
	if err := os.WriteFile(path, []byte("first\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := OpenLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("second\n")
	f.Close()
	if b, _ := os.ReadFile(path); string(b) != "first\nsecond\n" {
		t.Errorf("log %q, want the old line kept and the new one after it", b)
	}
}

func TestDetachWritesTheProcessOutputToTheLog(t *testing.T) {
	dir := t.TempDir()
	f, err := OpenLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := Detach([]string{"/bin/sh", "-c", "echo out; echo err >&2"}, f); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, LogFile)
	deadline := time.Now().Add(5 * time.Second)
	for {
		b, _ := os.ReadFile(path)
		if strings.Contains(string(b), "out") && strings.Contains(string(b), "err") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("log %q, want both the stdout and the stderr", b)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// proc is a process started by a test: exited closes when it has ended.
type proc struct {
	cmd    *exec.Cmd
	exited chan struct{}
}

func (p *proc) pid() int { return p.cmd.Process.Pid }

// startProcess runs name args, as the program name, until the test ends.
func startProcess(t *testing.T, name string, args ...string) *proc {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Fatal(err)
	}
	return startArgv(t, &exec.Cmd{Path: path, Args: append([]string{name}, args...)})
}

// startArgv starts cmd until the test ends.
func startArgv(t *testing.T, cmd *exec.Cmd) *proc {
	t.Helper()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := &proc{cmd: cmd, exited: make(chan struct{})}
	go func() {
		cmd.Wait()
		close(p.exited)
	}()
	t.Cleanup(func() {
		cmd.Process.Kill()
		<-p.exited
	})
	return p
}

// The stand-in watcher is this test binary, run with argv `dissonauro watch …`
// so it passes IsWatch. standInEnv tells TestMain what it does instead of the
// tests: standInSleep blocks until it is signalled, standInWatch runs the
// watcher against the fake rex on its PATH.
const (
	standInEnv   = "DZ_TEST_STANDIN"
	standInSleep = "sleep"
	standInWatch = "watch"
)

// startWatcher runs a stand-in watcher in mode until the test ends.
func startWatcher(t *testing.T, mode string) *proc {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := &exec.Cmd{Path: exe, Args: []string{"dissonauro", "watch"}, Env: append(os.Environ(), standInEnv+"="+mode)}
	return startArgv(t, cmd)
}

// waitForWatch waits until pid's command line reads `dissonauro watch`. The
// kernel sets a new command line during exec, after cmd.Start has returned, so
// a stand-in just started can still read as empty.
func waitForWatch(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !IsWatch(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("pid %d never read as a dissonauro watch", pid)
		}
		time.Sleep(time.Millisecond)
	}
}

// standInLaunch is a Control.Launch that runs the stand-in watcher in mode, with
// the extra environment (later entries win), and its output to the log.
func standInLaunch(t *testing.T, mode string, env ...string) func([]string, *os.File) error {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return func(argv []string, log *os.File) error {
		cmd := &exec.Cmd{Path: exe, Args: argv, Stdout: log, Stderr: log}
		cmd.Env = append(append(os.Environ(), standInEnv+"="+mode), env...)
		if err := cmd.Start(); err != nil {
			return err
		}
		go cmd.Wait()
		return nil
	}
}

// TestMain runs the stand-in watcher when standInEnv is set, and the tests
// otherwise.
func TestMain(m *testing.M) {
	switch os.Getenv(standInEnv) {
	case standInSleep:
		time.Sleep(time.Hour)
	case standInWatch:
		runStandIn()
	}
	os.Exit(m.Run())
}

// runStandIn is the watcher of a stand-in: Run, as the foreground watcher
// runs it, with the clients that the foreground watcher makes.
func runStandIn() {
	dir := ""
	for i, a := range os.Args {
		if a == "--state-dir" && i+1 < len(os.Args) {
			dir = os.Args[i+1]
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	n := &Notifier{Client: Clients(ctx), Dir: dir, Exe: "/bin/dissonauro", Log: os.Stderr}
	err := Run(RunOptions{Ctx: ctx, Dir: dir, States: DefaultStates, Notifier: n, Log: os.Stderr})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

// fakeRexScript writes a shell script named rex with body, and returns its path.
func fakeRexScript(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "rex")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// blockedLine is a `rex events --all --json` line: a pane turning blocked, made
// after any watcher's start.
const blockedLine = `{"type":"session_event","payload":{"session_id":"session:s1","event":{"type":"block_event","payload":{"block_id":"block:b1","creator_name":"com.superlogical.terminal","name":"program_status_changed","payload":{"id":"","record":{"state":"blocked","app":"dzdemo","effective_app":"dzdemo","updated_at":"2099-01-01T00:00:00Z","owner":{"pid":4242,"name":"bash"}},"reason":"report"}}}}}`

// writeLockPid makes the lock file in dir name pid, as a watcher's does.
func writeLockPid(t *testing.T, dir string, pid int) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, lockFile), []byte(strconv.Itoa(pid)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}
