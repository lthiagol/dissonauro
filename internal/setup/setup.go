// Package setup writes the embedded Lua launcher into a Rex config dir and
// takes it out again (docs/distribution.md, "The binary carries the Lua").
package setup

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/lthiagol/dissonauro/lua"
)

// Line is what install adds to init.lua. Any line ending in Mark counts as
// ours, so a hand-edited setup({...}) is kept and found again.
const (
	Mark = "-- dissonauro"
	Line = `require("dissonauro").setup({}) ` + Mark
)

// Options is what install and uninstall act on. Reload is nil for --no-reload.
type Options struct {
	Dir     string
	Version string
	Reload  func() error
	Out     io.Writer
}

// DefaultDir is Rex's config dir: $REX_CONFIG's directory, else
// $XDG_CONFIG_HOME/rex, else ~/.config/rex.
func DefaultDir() (string, error) {
	if c := os.Getenv("REX_CONFIG"); c != "" {
		return filepath.Dir(c), nil
	}
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "rex"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "rex"), nil
}

// Install writes DIR/dissonauro/*.lua and version.lua, adds Line to
// DIR/init.lua unless a marked line is there, then reloads.
func Install(o Options) error {
	mod := filepath.Join(o.Dir, "dissonauro")
	if isLink(mod) {
		fmt.Fprintf(o.Out, "%s is a symlink (make install): left alone\n", mod)
	} else if err := writeFiles(mod, o.Version); err != nil {
		return err
	}
	if err := addLine(filepath.Join(o.Dir, "init.lua")); err != nil {
		return err
	}
	fmt.Fprintf(o.Out, "installed the launcher %s in %s\n", o.Version, o.Dir)
	reload(o)
	return nil
}

// Uninstall removes DIR/dissonauro (unless it is a symlink, which install
// never makes) and the marked line, then reloads.
func Uninstall(o Options) error {
	mod := filepath.Join(o.Dir, "dissonauro")
	if isLink(mod) {
		fmt.Fprintf(o.Out, "%s is a symlink (make install): left alone\n", mod)
	} else if err := os.RemoveAll(mod); err != nil {
		return err
	}
	if err := removeLine(filepath.Join(o.Dir, "init.lua")); err != nil {
		return err
	}
	fmt.Fprintf(o.Out, "removed the launcher from %s\n", o.Dir)
	reload(o)
	return nil
}

func writeFiles(mod, version string) error {
	if err := os.MkdirAll(mod, 0o755); err != nil {
		return err
	}
	names, err := fs.Glob(lua.Files, "dissonauro/*.lua")
	if err != nil {
		return err
	}
	for _, name := range names {
		base := filepath.Base(name)
		if base == "version.lua" { // a developer's leftover; ours is written below
			continue
		}
		data, err := lua.Files.ReadFile(name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(mod, base), data, 0o644); err != nil {
			return err
		}
	}
	v := fmt.Sprintf("-- Written by dissonauro install.\nreturn %q\n", version)
	return os.WriteFile(filepath.Join(mod, "version.lua"), []byte(v), 0o644)
}

func addLine(init string) error {
	data, err := os.ReadFile(init)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	text := string(data)
	for _, l := range strings.Split(text, "\n") {
		if strings.HasSuffix(strings.TrimRight(l, " \t\r"), Mark) {
			return nil
		}
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return os.WriteFile(init, []byte(text+Line+"\n"), 0o644)
}

func removeLine(init string) error {
	data, err := os.ReadFile(init)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	lines := strings.SplitAfter(string(data), "\n")
	kept := lines[:0]
	for _, l := range lines {
		if !strings.HasSuffix(strings.TrimRight(l, " \t\r\n"), Mark) {
			kept = append(kept, l)
		}
	}
	return os.WriteFile(init, []byte(strings.Join(kept, "")), 0o644)
}

// reload asks Rex to read its config again. Failing is normal where no local
// server runs (a Mac app), so it is a hint, not an error.
func reload(o Options) {
	if o.Reload == nil {
		return
	}
	if err := o.Reload(); err != nil {
		fmt.Fprintln(o.Out, `could not reload Rex here: run "Reload Config" from the app's command palette`)
	}
}

func isLink(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.Mode()&os.ModeSymlink != 0
}
