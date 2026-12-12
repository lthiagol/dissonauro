// Package history keeps the last two places the overlay moved the user
// between, in a file on the server (docs/overlay.md, "Last place"): tab goes
// back to the first of them.
package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// LocalLabel is the label of the server the history file is on.
const LocalLabel = "local"

// File is the history file's name in its directory.
const File = "last.json"

// Place is a pane the overlay can go back to.
type Place struct {
	// Server is the server's label; LocalLabel for the server the file is on.
	Server string `json:"server"`
	// Endpoint is the -S value that reaches Server; empty for this server.
	Endpoint string    `json:"endpoint,omitempty"`
	Session  string    `json:"session_id"`
	Block    string    `json:"block_id"`
	Time     time.Time `json:"time"`
}

// DefaultDir is where the file lives: $DZ_STATE_DIR when set (tests), else
// $XDG_STATE_HOME/dissonauro, else ~/.local/state/dissonauro.
func DefaultDir() (string, error) {
	if d := os.Getenv("DZ_STATE_DIR"); d != "" {
		return d, nil
	}
	if d := os.Getenv("XDG_STATE_HOME"); d != "" {
		return filepath.Join(d, "dissonauro"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("last place: %v", err)
	}
	return filepath.Join(home, ".local", "state", "dissonauro"), nil
}

// Check makes sure dir can be written: it is created when missing, and a probe
// file is written and removed. The overlay calls it once at start, so a dir it
// cannot use is reported once, not on every move.
func Check(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	probe, err := os.CreateTemp(dir, ".probe-*")
	if err != nil {
		return err
	}
	probe.Close()
	return os.Remove(probe.Name())
}

// Load reads the places in dir, oldest first. There are none when the file
// does not exist yet.
func Load(dir string) ([]Place, error) {
	raw, err := os.ReadFile(filepath.Join(dir, File))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("last place: %v", err)
	}
	var ps []Place
	if err := json.Unmarshal(raw, &ps); err != nil {
		return nil, fmt.Errorf("last place: %s: %v", File, err)
	}
	return ps, nil
}

// Previous is the place tab goes back to, the first of the two; ok is false
// when there are not two yet.
func Previous(dir string) (p Place, ok bool, err error) {
	ps, err := Load(dir)
	if err != nil || len(ps) < 2 {
		return Place{}, false, err
	}
	return ps[0], true, nil
}

// Record stores a move from left to arrived as the last two places. Tab from
// arrived then goes back to left, and that move is recorded the same way, so
// a second tab goes forward again.
func Record(dir string, left, arrived Place) error {
	now := time.Now().UTC()
	left.Time, arrived.Time = now, now
	return write(dir, []Place{left, arrived})
}

// write replaces the file in one step: a temp file in dir, renamed over it.
func write(dir string, ps []Place) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("last place: %v", err)
	}
	js, err := json.MarshalIndent(ps, "", "  ")
	if err != nil {
		return fmt.Errorf("last place: %v", err)
	}
	tmp, err := os.CreateTemp(dir, ".last-*.json")
	if err != nil {
		return fmt.Errorf("last place: %v", err)
	}
	name := tmp.Name()
	if _, err := tmp.Write(append(js, '\n')); err != nil {
		tmp.Close()
		os.Remove(name)
		return fmt.Errorf("last place: %v", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("last place: %v", err)
	}
	if err := os.Rename(name, filepath.Join(dir, File)); err != nil {
		os.Remove(name)
		return fmt.Errorf("last place: %v", err)
	}
	return nil
}
