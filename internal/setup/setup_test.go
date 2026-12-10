package setup

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func opts(t *testing.T, dir string, reload func() error) (Options, *bytes.Buffer) {
	t.Helper()
	var out bytes.Buffer
	return Options{Dir: dir, Version: "v1.2.3", Reload: reload, Out: &out}, &out
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInstallWritesFilesVersionAndLineOnce(t *testing.T) {
	dir := t.TempDir()
	init := filepath.Join(dir, "init.lua")
	os.WriteFile(init, []byte("-- mine\nrex.bind(\"x\", \"y\")"), 0o644)
	reloads := 0
	o, _ := opts(t, dir, func() error { reloads++; return nil })
	for range 2 {
		if err := Install(o); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"init.lua", "overlay.lua", "util.lua"} {
		if _, err := os.Stat(filepath.Join(dir, "dissonauro", f)); err != nil {
			t.Errorf("%s not written: %v", f, err)
		}
	}
	if got := read(t, filepath.Join(dir, "dissonauro", "version.lua")); !strings.Contains(got, `return "v1.2.3"`) {
		t.Errorf("version.lua = %q", got)
	}
	want := "-- mine\nrex.bind(\"x\", \"y\")\n" + Line + "\n"
	if got := read(t, init); got != want {
		t.Errorf("init.lua = %q, want %q", got, want)
	}
	if reloads != 2 {
		t.Errorf("reloads = %d, want 2", reloads)
	}
}

func TestInstallKeepsAnEditedMarkedLine(t *testing.T) {
	dir := t.TempDir()
	init := filepath.Join(dir, "init.lua")
	mine := `require("dissonauro").setup({ leader = "f1" }) -- dissonauro` + "\n"
	os.WriteFile(init, []byte(mine), 0o644)
	o, _ := opts(t, dir, nil)
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	if got := read(t, init); got != mine {
		t.Errorf("init.lua = %q", got)
	}
}

func TestInstallCreatesDirAndInit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "rex")
	o, _ := opts(t, dir, nil)
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, "init.lua")); got != Line+"\n" {
		t.Errorf("init.lua = %q", got)
	}
}

func TestInstallLeavesSymlinkAlone(t *testing.T) {
	dir := t.TempDir()
	src := t.TempDir()
	os.Symlink(src, filepath.Join(dir, "dissonauro"))
	o, out := opts(t, dir, nil)
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	if ents, _ := os.ReadDir(src); len(ents) != 0 {
		t.Errorf("wrote through the symlink: %v", ents)
	}
	if !strings.Contains(out.String(), "symlink") {
		t.Errorf("no note: %q", out)
	}
	if err := Uninstall(o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "dissonauro")); err != nil {
		t.Errorf("uninstall removed the symlink: %v", err)
	}
}

func TestReloadFailureIsAHint(t *testing.T) {
	o, out := opts(t, t.TempDir(), func() error { return errors.New("no rex") })
	if err := Install(o); err != nil {
		t.Fatalf("install failed on reload: %v", err)
	}
	if !strings.Contains(out.String(), "Reload Config") {
		t.Errorf("no hint: %q", out)
	}
}

func TestUninstallRemovesOnlyWhatInstallMade(t *testing.T) {
	dir := t.TempDir()
	init := filepath.Join(dir, "init.lua")
	os.WriteFile(init, []byte("-- mine\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "other.lua"), []byte("x"), 0o644)
	o, _ := opts(t, dir, nil)
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	if err := Uninstall(o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "dissonauro")); !os.IsNotExist(err) {
		t.Errorf("dissonauro dir still there: %v", err)
	}
	if got := read(t, init); got != "-- mine\n" {
		t.Errorf("init.lua = %q", got)
	}
	if got := read(t, filepath.Join(dir, "other.lua")); got != "x" {
		t.Errorf("other.lua = %q", got)
	}
}

func TestDefaultDir(t *testing.T) {
	t.Setenv("REX_CONFIG", "/a/b/init.lua")
	if d, _ := DefaultDir(); d != "/a/b" {
		t.Errorf("REX_CONFIG: %q", d)
	}
	t.Setenv("REX_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", "/x")
	if d, _ := DefaultDir(); d != "/x/rex" {
		t.Errorf("XDG: %q", d)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "/h")
	if d, _ := DefaultDir(); d != "/h/.config/rex" {
		t.Errorf("HOME: %q", d)
	}
}
