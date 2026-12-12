package keys

import (
	"os"
	"strings"
	"testing"
)

func fixture(t *testing.T) Keymap {
	t.Helper()
	raw, err := os.ReadFile("testdata/keymap.json")
	if err != nil {
		t.Fatal(err)
	}
	km, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return km
}

func TestParseReadsBindingsAndActions(t *testing.T) {
	km := fixture(t)
	if len(km.Bindings) != 6 || km.Bindings[0].Action != "pane.close" {
		t.Fatalf("bindings: %+v", km.Bindings)
	}
	if got := km.Bindings[3].Args["direction"]; got != "right" {
		t.Errorf("args: got %v", got)
	}
	if a := km.Action("dz_overlay"); Text(a.Title) != "Managr" || Text(a.Category) != "Managr" {
		t.Errorf("dz_overlay: %+v", a)
	}
	if a := km.Action("com.superlogical.terminal.write"); Text(a.Title) != "" || Text(a.Category) != "" {
		t.Errorf("null title and category should read as empty: %+v", a)
	}
	if a := km.Action("not.listed"); a.Name != "not.listed" || Text(a.Title) != "" {
		t.Errorf("unlisted action: %+v", a)
	}
}

func TestParseRejectsWhatIsNotJSON(t *testing.T) {
	if _, err := Parse([]byte("nope")); err == nil {
		t.Fatal("want an error")
	}
}

func TestFindTakesTheTopBindingWithTheArgs(t *testing.T) {
	km := fixture(t)
	b, ok := km.Find(Native{Action: "pane.split", Args: map[string]string{"direction": "right"}})
	if !ok || b.Source != "init.lua:3" {
		t.Fatalf("split right: %+v %v", b, ok)
	}
	b, ok = km.Find(Native{Action: "pane.split", Args: map[string]string{"direction": "down"}})
	if !ok || b.Keys[0] != "shift+cmd+d" {
		t.Fatalf("split down: %+v %v", b, ok)
	}
	if _, ok := km.Find(Native{Action: "pane.split", Args: map[string]string{"direction": "up"}}); ok {
		t.Error("no binding splits up")
	}
	// Args are a subset: a Native that names none takes the top binding of its action.
	if b, ok := km.Find(Native{Action: "pane.split"}); !ok || b.Keys[0] != "shift+cmd+d" {
		t.Errorf("no args: got %+v %v", b, ok)
	}
}

func TestFindSkipsModeBindings(t *testing.T) {
	km := Keymap{Bindings: []Binding{{Keys: []string{"h"}, Action: "pane.zoom", Mode: "resize"}}}
	if _, ok := km.Find(Native{Action: "pane.zoom"}); ok {
		t.Error("a binding that only works in a mode is not the overlay's key")
	}
}

func TestFindMirrorsNothingForZeroNative(t *testing.T) {
	if _, ok := fixture(t).Find(Native{}); ok {
		t.Error("a zero Native matches nothing")
	}
}

func TestGlyphsDrawTheMacsKeys(t *testing.T) {
	for _, c := range []struct {
		keys []string
		want string
	}{
		{[]string{"cmd+d"}, "⌘D"},
		{[]string{"shift+cmd+d"}, "⇧⌘D"},
		{[]string{"ctrl+a"}, "⌃A"},
		{[]string{"cmd+shift+enter"}, "⇧⌘↩"},
		{[]string{"cmd+left"}, "⌘←"},
		{[]string{"f1"}, "f1"},
		{[]string{"ctrl+a", "b"}, "⌃A b"},
		{[]string{"super+x"}, "⌘X"},
		{[]string{"h"}, "h"},
		{[]string{"shift+h"}, "⇧H"},
		{[]string{"hyper+x"}, "hyper+X"},
	} {
		if got := Glyphs(c.keys); got != c.want {
			t.Errorf("Glyphs(%v) = %q, want %q", c.keys, got, c.want)
		}
	}
}

func TestFromAppReadsTheAppsKeymapOrNothing(t *testing.T) {
	for _, raw := range []string{"", "nope", `{}`, `{"bindings":[]}`, `[{"keys":["cmd+d"]}]`} {
		if FromApp(raw) != nil {
			t.Errorf("FromApp(%q): want no app keymap", raw)
		}
	}
	km := FromApp(`{"bindings":[{"keys":["cmd+x"],"action":"pane.close"}]}`)
	if km == nil || len(km.Bindings) != 1 || km.Bindings[0].Keys[0] != "cmd+x" {
		t.Fatalf("app keymap: %+v", km)
	}
}

func TestFromAppTakesAnEmptyOrMissingActions(t *testing.T) {
	// The launcher's Lua encodes an empty list as {}, and leaves the field out
	// when it has none: both are a keymap with no actions.
	for _, raw := range []string{
		`{"bindings":[{"keys":["cmd+x"],"action":"pane.close"}],"actions":{}}`,
		`{"bindings":[{"keys":["cmd+x"],"action":"pane.close"}]}`,
	} {
		km := FromApp(raw)
		if km == nil || len(km.Bindings) != 1 || len(km.Actions) != 0 {
			t.Errorf("FromApp(%s): want one binding and no actions, got %+v", raw, km)
		}
	}
	km := FromApp(`{"bindings":[{"keys":["cmd+x"],"action":"pane.close"}],"actions":[{"name":"pane.close","title":"Close"}]}`)
	if km == nil || len(km.Actions) != 1 || km.Action("pane.close").Title == nil {
		t.Errorf("FromApp with an actions list: %+v", km)
	}
}

func TestMergePutsTheAppsBindingsFirstAndDedupes(t *testing.T) {
	app := FromApp(`{"bindings":[
		{"keys":["cmd+d"],"action":"pane.split","args":{"direction":"right"},"source":"dissonauro/init.lua:9"},
		{"keys":["cmd+x"],"action":"pane.close"}],
		"actions":[{"name":"com.superlogical.terminal.clear","kind":"block","title":"Clear Terminal","category":"Pane"}]}`)
	km := Merge(app, fixture(t))
	// The app's two, then the server's without its cmd+d split right (the app
	// has that shortcut too); the server's keep their own sources.
	want := []string{"cmd+d app", "cmd+x app", "cmd+w init.lua:6", "ctrl+g init.lua:5", "shift+cmd+d init.lua:4", "h init.lua:9", "ctrl+a dissonauro/init.lua:41"}
	var got []string
	for _, b := range km.Bindings {
		got = append(got, b.Keys[0]+" "+b.Source)
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("bindings:\n got %v\nwant %v", got, want)
	}
	if b, ok := km.Find(Native{Action: "pane.split", Args: map[string]string{"direction": "right"}}); !ok || b.Source != AppSource {
		t.Errorf("split right: want the app's binding first, got %+v %v", b, ok)
	}
	if a := km.Action("com.superlogical.terminal.clear"); Text(a.Title) != "Clear Terminal" {
		t.Errorf("app action lost: %+v", a)
	}
	if a := km.Action("dz_overlay"); Text(a.Title) != "Managr" {
		t.Errorf("server action lost: %+v", a)
	}
}

func TestMergeWithoutAppIsTheServersKeymap(t *testing.T) {
	server := fixture(t)
	km := Merge(nil, server)
	if len(km.Bindings) != len(server.Bindings) || km.Bindings[3].Source != "init.lua:3" {
		t.Errorf("no app keymap should leave the server's as it is: %+v", km.Bindings)
	}
}

func TestMergeKeepsTheServersOwnDuplicates(t *testing.T) {
	// The same key bound twice on the server (a mode and the top level) is
	// two bindings; only a server binding the app has is left out.
	server := Keymap{Bindings: []Binding{
		{Keys: []string{"h"}, Action: "pane.zoom", Mode: "resize", Source: "init.lua:1"},
		{Keys: []string{"h"}, Action: "pane.zoom", Source: "init.lua:2"},
	}}
	app := FromApp(`{"bindings":[{"keys":["cmd+x"],"action":"pane.close"}]}`)
	if got := len(Merge(app, server).Bindings); got != 3 {
		t.Errorf("bindings: got %d, want 3", got)
	}
}
