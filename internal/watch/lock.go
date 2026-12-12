package watch

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// lockFile is the watcher's lock in the state dir: one watcher per server. Its
// content is the watcher's pid, which Stop signals.
const lockFile = "watch.lock"

// ErrRunning is what a second watcher on the same server gets.
var ErrRunning = errors.New("agent alerts are already on for this server")

// acquireWait is how long Acquire waits for a lock another process holds only
// for a moment: Running takes a shared lock to look, and that must not make a
// watcher that is starting look like a second one.
const acquireWait = 200 * time.Millisecond

// Acquire takes the watcher's lock in dir and writes its pid into the lock
// file. It is held until release is called or the process exits, so a crashed
// watcher never leaves it taken.
func Acquire(dir string) (release func(), err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, lockFile), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := lockExclusive(f); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrRunning
		}
		return nil, err
	}
	if err := writePid(f, os.Getpid()); err != nil {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
		return nil, err
	}
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
}

// lockExclusive takes f's exclusive lock without blocking. A lock that is held
// for a moment is waited for, up to acquireWait; the error after that is the
// last attempt's.
func lockExclusive(f *os.File) error {
	deadline := time.Now().Add(acquireWait)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil || !errors.Is(err, syscall.EWOULDBLOCK) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// writePid replaces the lock file's content with pid.
func writePid(f *os.File, pid int) error {
	if err := f.Truncate(0); err != nil {
		return err
	}
	_, err := f.WriteAt([]byte(strconv.Itoa(pid)+"\n"), 0)
	return err
}

// Running reports whether a watcher holds the lock in dir.
func Running(dir string) bool {
	f, err := os.Open(filepath.Join(dir, lockFile))
	if err != nil {
		return false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		return errors.Is(err, syscall.EWOULDBLOCK)
	}
	syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

// Pid is the pid the watcher holding the lock in dir wrote; 0 when the lock
// file does not name one yet.
func Pid(dir string) int {
	b, err := os.ReadFile(filepath.Join(dir, lockFile))
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}
