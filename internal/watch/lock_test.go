package watch

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestLockOneWatcherPerDir(t *testing.T) {
	dir := t.TempDir()
	if Running(dir) {
		t.Fatalf("running before anyone took the lock")
	}
	release, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !Running(dir) {
		t.Errorf("not running while the lock is held")
	}
	if _, err := Acquire(dir); !errors.Is(err, ErrRunning) {
		t.Errorf("second Acquire: %v, want ErrRunning", err)
	}
	release()
	if Running(dir) {
		t.Errorf("still running after release")
	}
	again, err := Acquire(dir)
	if err != nil {
		t.Errorf("Acquire after release: %v", err)
	} else {
		again()
	}
}

func TestLockOtherDirsAreFree(t *testing.T) {
	release, err := Acquire(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if Running(filepath.Join(t.TempDir(), "missing")) {
		t.Errorf("a dir with no lock file reads as running")
	}
}

// The lock file names the watcher's pid while the lock is held, which is what
// Stop signals.
func TestLockFileNamesTheWatcher(t *testing.T) {
	dir := t.TempDir()
	if Pid(dir) != 0 {
		t.Fatalf("pid before any watcher: %d", Pid(dir))
	}
	release, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if got := Pid(dir); got != os.Getpid() {
		t.Errorf("pid %d, want %d", got, os.Getpid())
	}
}

// A second watcher that is refused does not overwrite the first one's pid.
func TestRefusedWatcherKeepsThePid(t *testing.T) {
	dir := t.TempDir()
	release, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := Acquire(dir); !errors.Is(err, ErrRunning) {
		t.Fatalf("second Acquire: %v", err)
	}
	if got := Pid(dir); got != os.Getpid() {
		t.Errorf("pid %d after a refused watcher, want %d", got, os.Getpid())
	}
}

// Running takes a shared lock to look, for a moment. A watcher that starts
// while it looks waits for that lock rather than being refused.
func TestAcquireWaitsOutAMomentarySharedLock(t *testing.T) {
	dir := t.TempDir()
	f, err := os.OpenFile(filepath.Join(dir, lockFile), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(50 * time.Millisecond)
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	}()
	release, err := Acquire(dir)
	if err != nil {
		t.Fatalf("Acquire while a shared lock was held for a moment: %v", err)
	}
	release()
}

// A shared lock held past the wait is still a watcher that runs.
func TestAcquireRefusesASharedLockHeldLong(t *testing.T) {
	dir := t.TempDir()
	f, err := os.OpenFile(filepath.Join(dir, lockFile), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(dir); !errors.Is(err, ErrRunning) {
		t.Errorf("Acquire under a long shared lock: %v, want ErrRunning", err)
	}
}
