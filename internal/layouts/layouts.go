// Package layouts reads and writes the layouts file: named session templates
// (docs/layouts.md). The user writes the file; the overlay reads it to start a
// session from a layout, and writes it when the session is saved as one.
package layouts

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// File is the layouts file: its layouts, in the order they were written.
type File struct {
	Layouts []Layout `json:"layouts"`
}

// Layout is one session template: its tabs (Rex windows), in order.
type Layout struct {
	Name string `json:"name"`
	Tabs []Tab  `json:"tabs"`
}

// Tab is a window: its tiled layout and the floats above it.
type Tab struct {
	Name   string  `json:"name,omitempty"`
	Layout *Node   `json:"layout"`
	Floats []Float `json:"floats,omitempty"`
}

// Float is a floating layer: its bounds, [x, y, w, h] as fractions of the tab,
// and its panes.
type Float struct {
	Bounds []float64 `json:"bounds"`
	Layout *Node     `json:"layout"`
}

// Node is a pane, or a split of two nodes. A split has Split set and sides A
// and B; a pane has the optional Command, Cwd and Label.
type Node struct {
	// Split is "right" (A left of B) or "down" (A above B).
	Split string `json:"split,omitempty"`
	// Ratio is the share of the space A gets, between 0 and 1; 0 means 0.5.
	Ratio float64 `json:"ratio,omitempty"`
	A     *Node   `json:"a,omitempty"`
	B     *Node   `json:"b,omitempty"`

	// Command is the program the pane runs instead of a shell.
	Command []string `json:"command,omitempty"`
	Cwd     string   `json:"cwd,omitempty"`
	Label   string   `json:"label,omitempty"`
}

// Path is the layouts file: $DZ_LAYOUTS when set (tests), else
// $XDG_CONFIG_HOME/dissonauro/layouts.json, else ~/.config/dissonauro/layouts.json.
func Path() (string, error) {
	if p := os.Getenv("DZ_LAYOUTS"); p != "" {
		return p, nil
	}
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "dissonauro", "layouts.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("layouts: %v", err)
	}
	return filepath.Join(home, ".config", "dissonauro", "layouts.json"), nil
}

// Load reads the file at path. A file that does not exist yet has no layouts.
// Any other problem names the file, so the message says what to fix.
func Load(path string) (*File, error) {
	if path == "" {
		return &File{}, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &File{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	f, err := Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	return f, nil
}

// Parse reads a layouts file's contents and checks them. An unknown key is an
// error, so a misspelt one is not silently ignored.
func Parse(raw []byte) (*File, error) {
	var f File
	if len(bytes.TrimSpace(raw)) == 0 {
		return &f, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("unexpected data after the file's object")
	}
	if err := f.Validate(); err != nil {
		return nil, err
	}
	return &f, nil
}

// Validate says what is wrong with f, if anything: names that are empty or
// used twice, a layout without tabs, a tab without a layout, a node that is
// neither a pane nor a split, a ratio outside 0–1, a float without its bounds.
func (f *File) Validate() error {
	seen := map[string]bool{}
	for _, l := range f.Layouts {
		name := strings.TrimSpace(l.Name)
		if name == "" {
			return errors.New("a layout has no name")
		}
		if seen[name] {
			return fmt.Errorf("layout %q is there twice", name)
		}
		seen[name] = true
		if len(l.Tabs) == 0 {
			return fmt.Errorf("layout %q has no tabs", name)
		}
		for i, t := range l.Tabs {
			if err := t.validate(); err != nil {
				return fmt.Errorf("layout %q, tab %d: %v", name, i+1, err)
			}
		}
	}
	return nil
}

func (t Tab) validate() error {
	if err := t.Layout.validate(); err != nil {
		return fmt.Errorf("layout: %v", err)
	}
	for i, fl := range t.Floats {
		if len(fl.Bounds) != 4 || fl.Bounds[2] <= 0 || fl.Bounds[3] <= 0 {
			return fmt.Errorf("float %d: bounds must be [x, y, w, h] with w and h above 0", i+1)
		}
		if err := fl.Layout.validate(); err != nil {
			return fmt.Errorf("float %d: %v", i+1, err)
		}
	}
	return nil
}

func (n *Node) validate() error {
	switch {
	case n == nil:
		return errors.New("a pane or split is missing")
	case n.Split == "":
		if n.A != nil || n.B != nil || n.Ratio != 0 {
			return errors.New(`a pane has "a", "b" or "ratio": did you mean "split"?`)
		}
		if n.Command != nil && len(n.Command) == 0 {
			return errors.New(`"command" is empty`)
		}
		return nil
	case n.Split != "right" && n.Split != "down":
		return fmt.Errorf(`"split" is %q, want "right" or "down"`, n.Split)
	case n.Command != nil || n.Cwd != "" || n.Label != "":
		return errors.New("a split has no command, cwd or label: they go on its panes")
	case n.Ratio != 0 && (n.Ratio <= 0 || n.Ratio >= 1):
		return fmt.Errorf(`"ratio" is %v, want above 0 and below 1`, n.Ratio)
	}
	if err := n.A.validate(); err != nil {
		return err
	}
	return n.B.validate()
}

// Find is the layout called name, nil when there is none.
func (f *File) Find(name string) *Layout {
	for i := range f.Layouts {
		if f.Layouts[i].Name == name {
			return &f.Layouts[i]
		}
	}
	return nil
}

// Put sets l in f: it replaces the layout with l's name in its place, or is
// added at the end.
func (f *File) Put(l Layout) {
	for i := range f.Layouts {
		if f.Layouts[i].Name == l.Name {
			f.Layouts[i] = l
			return
		}
	}
	f.Layouts = append(f.Layouts, l)
}

// Save writes f to path in one step: a temp file in the directory of the file
// the path leads to, renamed over that file. A symlink is followed, so the
// file it points at is written and the link stays (a dotfiles repo's copy
// keeps changing). The file keeps its mode; a new one is 0644. The directory
// is made when it is missing.
func Save(path string, f *File) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	js, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	target, err := resolve(path)
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(target); err == nil {
		mode = info.Mode().Perm()
	}
	// CreateTemp makes the file 0600; it gets the target's mode before the rename.
	tmp, err := os.CreateTemp(filepath.Dir(target), ".layouts-*.json")
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	name := tmp.Name()
	if _, err := tmp.Write(append(js, '\n')); err != nil {
		tmp.Close()
		os.Remove(name)
		return fmt.Errorf("%s: %v", path, err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("%s: %v", path, err)
	}
	if err := os.Chmod(name, mode); err != nil {
		os.Remove(name)
		return fmt.Errorf("%s: %v", path, err)
	}
	if err := os.Rename(name, target); err != nil {
		os.Remove(name)
		return fmt.Errorf("%s: %v", path, err)
	}
	return nil
}

// resolve is the file path leads to once its symlinks are followed. A path
// that does not exist yet is returned as it is: the file is made there.
func resolve(path string) (string, error) {
	p, err := filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		return path, nil
	}
	return p, err
}
