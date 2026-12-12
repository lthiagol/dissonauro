package layouts

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const sample = `{
  "layouts": [
    {
      "name": "dev",
      "tabs": [
        {
          "name": "code",
          "layout": {
            "split": "right", "ratio": 0.6,
            "a": {"command": ["nvim"], "cwd": "~/src/app"},
            "b": {"split": "down", "a": {"label": "server"}, "b": {"command": ["tail", "-f", "log"]}}
          },
          "floats": [{"bounds": [0.1, 0.1, 0.8, 0.8], "layout": {"label": "dz:scratch"}}]
        },
        {"layout": {}}
      ]
    }
  ]
}`

func TestParseReadsTheWholeShape(t *testing.T) {
	f, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	l := f.Find("dev")
	if l == nil || len(l.Tabs) != 2 {
		t.Fatalf("got %+v", f)
	}
	tab := l.Tabs[0]
	if tab.Name != "code" || tab.Layout.Split != "right" || tab.Layout.Ratio != 0.6 {
		t.Errorf("tab %+v", tab)
	}
	if a := tab.Layout.A; !reflect.DeepEqual(a.Command, []string{"nvim"}) || a.Cwd != "~/src/app" {
		t.Errorf("pane %+v", a)
	}
	if b := tab.Layout.B; b.Split != "down" || b.Ratio != 0 || b.B.Command[2] != "log" {
		t.Errorf("split %+v", b)
	}
	if len(tab.Floats) != 1 || !reflect.DeepEqual(tab.Floats[0].Bounds, []float64{0.1, 0.1, 0.8, 0.8}) {
		t.Errorf("floats %+v", tab.Floats)
	}
}

func TestParseEmptyFileHasNoLayouts(t *testing.T) {
	for _, raw := range []string{"", "  \n"} {
		f, err := Parse([]byte(raw))
		if err != nil || len(f.Layouts) != 0 {
			t.Errorf("%q: %+v, %v", raw, f, err)
		}
	}
}

func TestParseRefusesWhatItCannotRun(t *testing.T) {
	cases := map[string]string{
		"unknown key":          `{"layouts":[{"name":"x","tabz":[]}]}`,
		"unknown pane key":     `{"layouts":[{"name":"x","tabs":[{"layout":{"comand":["vim"]}}]}]}`,
		"no name":              `{"layouts":[{"tabs":[{"layout":{}}]}]}`,
		"name twice":           `{"layouts":[{"name":"x","tabs":[{"layout":{}}]},{"name":"x","tabs":[{"layout":{}}]}]}`,
		"no tabs":              `{"layouts":[{"name":"x","tabs":[]}]}`,
		"tab without layout":   `{"layouts":[{"name":"x","tabs":[{"name":"t"}]}]}`,
		"bad split":            `{"layouts":[{"name":"x","tabs":[{"layout":{"split":"left","a":{},"b":{}}}]}]}`,
		"split without b":      `{"layouts":[{"name":"x","tabs":[{"layout":{"split":"down","a":{}}}]}]}`,
		"ratio out of range":   `{"layouts":[{"name":"x","tabs":[{"layout":{"split":"down","ratio":1.5,"a":{},"b":{}}}]}]}`,
		"command on a split":   `{"layouts":[{"name":"x","tabs":[{"layout":{"split":"down","command":["vim"],"a":{},"b":{}}}]}]}`,
		"pane with a side":     `{"layouts":[{"name":"x","tabs":[{"layout":{"a":{}}}]}]}`,
		"empty command":        `{"layouts":[{"name":"x","tabs":[{"layout":{"command":[]}}]}]}`,
		"float without size":   `{"layouts":[{"name":"x","tabs":[{"layout":{},"floats":[{"bounds":[0,0,0,0.5],"layout":{}}]}]}]}`,
		"float without bounds": `{"layouts":[{"name":"x","tabs":[{"layout":{},"floats":[{"layout":{}}]}]}]}`,
		"trailing data":        `{"layouts":[]} {}`,
		"not json":             `{"layouts":`,
	}
	for what, raw := range cases {
		if _, err := Parse([]byte(raw)); err == nil {
			t.Errorf("%s: accepted %s", what, raw)
		}
	}
}

func TestLoadNamesTheFileOnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layouts.json")
	if err := os.WriteFile(path, []byte(`{"layouts": [}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil || !strings.HasPrefix(err.Error(), path+": ") || strings.Contains(err.Error(), "\n") {
		t.Errorf("error %v: want one line that names %s", err, path)
	}
}

func TestLoadMissingFileHasNoLayouts(t *testing.T) {
	f, err := Load(filepath.Join(t.TempDir(), "none.json"))
	if err != nil || len(f.Layouts) != 0 {
		t.Errorf("got %+v, %v", f, err)
	}
	if f, err := Load(""); err != nil || len(f.Layouts) != 0 {
		t.Errorf("empty path: got %+v, %v", f, err)
	}
}

func TestPathFollowsTheEnvironment(t *testing.T) {
	t.Setenv("DZ_LAYOUTS", "/srv/dz/l.json")
	if p, _ := Path(); p != "/srv/dz/l.json" {
		t.Errorf("DZ_LAYOUTS: %s", p)
	}
	t.Setenv("DZ_LAYOUTS", "")
	t.Setenv("XDG_CONFIG_HOME", "/srv/xdg")
	if p, _ := Path(); p != "/srv/xdg/dissonauro/layouts.json" {
		t.Errorf("XDG_CONFIG_HOME: %s", p)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "/srv/home")
	if p, _ := Path(); p != "/srv/home/.config/dissonauro/layouts.json" {
		t.Errorf("HOME: %s", p)
	}
}

func TestPutReplacesByNameOrAppends(t *testing.T) {
	f := &File{Layouts: []Layout{{Name: "a", Tabs: []Tab{{Layout: &Node{}}}}, {Name: "b", Tabs: []Tab{{Layout: &Node{}}}}}}
	f.Put(Layout{Name: "a", Tabs: []Tab{{Layout: &Node{Label: "new"}}, {Layout: &Node{}}}})
	f.Put(Layout{Name: "c", Tabs: []Tab{{Layout: &Node{}}}})
	var names []string
	for _, l := range f.Layouts {
		names = append(names, l.Name)
	}
	if !reflect.DeepEqual(names, []string{"a", "b", "c"}) || len(f.Layouts[0].Tabs) != 2 {
		t.Errorf("got %v, %+v", names, f.Layouts[0])
	}
}

func TestSaveRoundTripsAndLeavesNoTempFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "dissonauro")
	path := filepath.Join(dir, "layouts.json")
	f := &File{}
	f.Put(Layout{Name: "work", Tabs: []Tab{{Name: "code", Layout: &Node{Split: "down", Ratio: 0.5, A: &Node{Cwd: "/srv/work"}, B: &Node{Command: []string{"htop"}}}}}})
	if err := Save(path, f); err != nil {
		t.Fatal(err)
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, f) {
		t.Errorf("round trip: got %+v, want %+v", back, f)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("want only the file in %s, got %d entries", dir, len(entries))
	}
}

// A symlinked file is written through: the link stays, its target gets the
// new layouts, and no temp file is left next to either.
func TestSaveWritesThroughASymlink(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "dotfiles")
	conf := filepath.Join(root, "config")
	for _, d := range []string{repo, conf} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(repo, "layouts.json")
	if err := os.WriteFile(target, []byte(`{"layouts":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(conf, "layouts.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	f := &File{}
	f.Put(Layout{Name: "work", Tabs: []Tab{{Layout: &Node{}}}})
	if err := Save(link, f); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v, %v", info, err)
	}
	if back, err := Load(target); err != nil || back.Find("work") == nil {
		t.Errorf("the target was not written: %+v, %v", back, err)
	}
	for _, d := range []string{repo, conf} {
		if entries, _ := os.ReadDir(d); len(entries) != 1 {
			t.Errorf("%s: want only the file, got %d entries", d, len(entries))
		}
	}
}

// An existing file keeps its mode; a new file is 0644, not CreateTemp's 0600.
func TestSaveKeepsTheModeOfTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "layouts.json")
	if err := os.WriteFile(path, []byte(`{}`), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	f := &File{}
	f.Put(Layout{Name: "work", Tabs: []Tab{{Layout: &Node{}}}})
	if err := Save(path, f); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o640 {
		t.Errorf("mode %v: want the file's 0640 kept", info.Mode().Perm())
	}

	fresh := filepath.Join(dir, "new.json")
	if err := Save(fresh, f); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(fresh); info.Mode().Perm() != 0o644 {
		t.Errorf("mode %v: want a new file 0644", info.Mode().Perm())
	}
}
