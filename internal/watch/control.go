package watch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// LogFile is the watcher's log in the state dir: the stdout and stderr of a
// watcher started in the background, where it says what it did.
const LogFile = "watch.log"

// logLimit is the size a log may reach before the next start empties it.
const logLimit = 1 << 20

// DefaultStates are the states that alert when the watcher is not told
// otherwise.
var DefaultStates = []string{"blocked"}

// settle is how long Start and Stop wait for the watcher to take or drop its
// lock before they say it did not.
const settle = 3 * time.Second

// Control starts, stops and reads the watcher of one server.
type Control struct {
	// Dir is the state dir: the lock and the log are there.
	Dir string
	// Exe is the dissonauro binary the watcher runs.
	Exe string
	// States are the watched states; DefaultStates when empty.
	States []string
	// Theme and Icons are the look the watcher gives its alert floats, the
	// names --theme and --icons take; a name left empty is left out.
	Theme, Icons string
	// Launch starts argv as a detached process whose output is log; Detach
	// when nil. Tests fake it.
	Launch func(argv []string, log *os.File) error
}

// LookArgs are the --theme and --icons flags for a process that draws with
// the look named; a name left empty has no flag.
func LookArgs(theme, icons string) []string {
	var args []string
	if theme != "" {
		args = append(args, "--theme", theme)
	}
	if icons != "" {
		args = append(args, "--icons", icons)
	}
	return args
}

// On reports whether a watcher runs for this server.
func (c *Control) On() bool { return Running(c.Dir) }

// Start runs the watcher in the background, in a session of its own. A watcher
// already running is left alone, so Start can be asked again.
func (c *Control) Start() error {
	if c.On() {
		return nil
	}
	states := c.States
	if len(states) == 0 {
		states = DefaultStates
	}
	argv := []string{c.Exe, "watch", "--state-dir", c.Dir, "--on", strings.Join(states, ",")}
	argv = append(argv, LookArgs(c.Theme, c.Icons)...)
	log, err := OpenLog(c.Dir)
	if err != nil {
		return fmt.Errorf("could not open the watcher's log: %v", err)
	}
	defer log.Close()
	launch := c.Launch
	if launch == nil {
		launch = Detach
	}
	if err := launch(argv, log); err != nil {
		return fmt.Errorf("could not start the watcher: %v", err)
	}
	if !c.wait(true) {
		return errors.New("the watcher did not start: see " + filepath.Join(c.Dir, LogFile))
	}
	return nil
}

// Stop ends the watcher: it sends SIGTERM to the pid its lock names, and only
// when that pid is a dissonauro watch. Nothing running is not an error.
func (c *Control) Stop() error {
	if !c.On() {
		return nil
	}
	pid := Pid(c.Dir)
	if pid == 0 {
		return errors.New("the watcher is still starting: try again")
	}
	if !IsWatch(pid) {
		return fmt.Errorf("the lock names pid %d, which is not a dissonauro watch: not stopping it", pid)
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil && err != syscall.ESRCH {
		return fmt.Errorf("could not stop the watcher: %v", err)
	}
	if !c.wait(false) {
		return errors.New("the watcher did not stop")
	}
	return nil
}

// wait polls until the watcher runs (want) or not, for up to settle.
func (c *Control) wait(want bool) bool {
	deadline := time.Now().Add(settle)
	for c.On() != want {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
	return true
}

// OpenLog opens the watcher's log in dir for appending. A log over logLimit is
// emptied first, so the log does not grow past it across starts.
func OpenLog(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, LogFile)
	if fi, err := os.Stat(path); err == nil && fi.Size() > logLimit {
		if err := os.Truncate(path, 0); err != nil {
			return nil, err
		}
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}

// Detach starts argv in a new session with no terminal, its stdout and stderr
// on log. It does not wait for the process: it runs on after its parent exits.
// Its environment is the parent's, so REX_SERVER reaches it.
func Detach(argv []string, log *os.File) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	// Reaped when it ends, so an overlay that stays open keeps no zombie.
	go cmd.Wait()
	return nil
}
