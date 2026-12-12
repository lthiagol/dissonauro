package watch

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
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
