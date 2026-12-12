package watch

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Queued is an alert waiting in its session's alert float: the pane, its
// state and the name it is shown by.
type Queued struct {
	Block string    `json:"block"`
	State string    `json:"state"`
	Title string    `json:"title"`
	Time  time.Time `json:"time"`
}

// The queue of a session is one JSON file in <dir>/alerts. The watcher adds to
// it and the alert float takes from it, so every change holds a lock file
// beside it and replaces the file in one step.

func queuePath(dir, session string) string {
	return filepath.Join(dir, "alerts", strings.ReplaceAll(session, ":", "_")+".json")
}

// withQueue runs fn with the session's queue locked.
func withQueue(dir, session string, fn func(path string) error) error {
	path := queuePath(dir, session)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	return fn(path)
}

// Queue is the alerts waiting for session, oldest first.
func Queue(dir, session string) ([]Queued, error) {
	var q []Queued
	err := withQueue(dir, session, func(path string) error {
		return readQueue(path, &q)
	})
	return q, err
}

// Push adds an alert to the end of session's queue.
func Push(dir, session string, a Queued) error {
	return withQueue(dir, session, func(path string) error {
		var q []Queued
		if err := readQueue(path, &q); err != nil {
			return err
		}
		return writeQueue(path, append(q, a))
	})
}

// Remove drops the oldest alert of session's queue for block.
func Remove(dir, session, block string) error {
	return withQueue(dir, session, func(path string) error {
		var q []Queued
		if err := readQueue(path, &q); err != nil {
			return err
		}
		for i, a := range q {
			if a.Block == block {
				return writeQueue(path, append(q[:i:i], q[i+1:]...))
			}
		}
		return nil
	})
}

// Clear empties session's queue.
func Clear(dir, session string) error {
	return withQueue(dir, session, func(path string) error {
		err := os.Remove(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	})
}

func readQueue(path string, q *[]Queued) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, q); err != nil {
		return errors.New("alert queue " + filepath.Base(path) + " is not readable: " + err.Error())
	}
	return nil
}

// writeQueue replaces path with q; an empty queue is no file.
func writeQueue(path string, q []Queued) error {
	if len(q) == 0 {
		err := os.Remove(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	b, err := json.Marshal(q)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
