package layers

import (
	"errors"
	"testing"
)

func TestRootKeysMatchTheTable(t *testing.T) {
	want := map[string]string{"n": "navigation", "p": "panes", "s": "sessions", "t": "tabs", "f": "floats", "o": "hosts", "c": "config"}
	for _, l := range All() {
		if want[l.Key] != l.ID {
			t.Errorf("layer %s on key %s", l.ID, l.Key)
		}
		if l.Hint == "" {
			t.Errorf("layer %s has no hint", l.ID)
		}
	}
}

func TestEveryItemRunsAndKeysAreUnique(t *testing.T) {
	for _, l := range All() {
		seen := map[string]bool{}
		for _, it := range l.Items {
			if it.Run == nil {
				t.Errorf("%s %s: no action", l.ID, it.Key)
			}
			if seen[it.Key] {
				t.Errorf("%s: key %s twice", l.ID, it.Key)
			}
			seen[it.Key] = true
			// The host and layout pickers ask with a list, not a prompt.
			if it.Ask != AskNothing && it.Ask != AskHost && it.Ask != AskLayout && it.Prompt == "" {
				t.Errorf("%s %s asks without a prompt", l.ID, it.Key)
			}
		}
	}
}

func item(t *testing.T, layer, key string) Item {
	t.Helper()
	for _, l := range All() {
		if l.ID == layer {
			for _, it := range l.Items {
				if it.Key == key {
					return it
				}
			}
		}
	}
	t.Fatalf("no %s %s", layer, key)
	return Item{}
}

func hasItem(layer, key string) bool {
	for _, l := range All() {
		if l.ID == layer {
			for _, it := range l.Items {
				if it.Key == key {
					return true
				}
			}
		}
	}
	return false
}

func TestNavigationAndSessionKeys(t *testing.T) {
	for _, k := range [][2]string{{"navigation", "["}, {"navigation", "]"}, {"navigation", "{"}, {"navigation", "}"}, {"sessions", "h"}, {"sessions", "o"}} {
		if !hasItem(k[0], k[1]) || !item(t, k[0], k[1]).Closes() {
			t.Errorf("%v should be a closing item", k)
		}
	}
	for _, k := range [][2]string{{"navigation", "t"}, {"navigation", "T"}, {"navigation", "w"}, {"navigation", "W"}} {
		if hasItem(k[0], k[1]) {
			t.Errorf("%v should be gone", k)
		}
	}
	if item(t, "navigation", "[").Desc != "previous session" || item(t, "navigation", "}").Desc != "next tab" {
		t.Error("session and tab keys have the wrong descriptions")
	}
}

func TestRepeatAndAsk(t *testing.T) {
	repeat := [][2]string{
		{"navigation", "h"}, {"navigation", "L"}, {"panes", "l"}, {"tabs", "<"}, {"tabs", ">"},
	}
	for _, k := range repeat {
		if it := item(t, k[0], k[1]); !it.Repeat || it.Closes() {
			t.Errorf("%v should repeat", k)
		}
	}
	for _, k := range [][2]string{{"navigation", "{"}, {"tabs", "1"}, {"panes", "x"}, {"sessions", "9"}} {
		if it := item(t, k[0], k[1]); !it.Closes() {
			t.Errorf("%v should close", k)
		}
	}
	text := [][2]string{{"panes", "n"}, {"sessions", "n"}, {"sessions", "r"}, {"tabs", "r"}}
	for _, k := range text {
		if item(t, k[0], k[1]).Ask != AskText {
			t.Errorf("%v should ask a name", k)
		}
	}
	if item(t, "sessions", "x").Ask != AskConfirm {
		t.Error("close session should ask y/n")
	}
}

func TestSessionLayoutKeys(t *testing.T) {
	if it := item(t, "sessions", "l"); it.Ask != AskLayout {
		t.Errorf("new session from layout asks %v, want the layout picker", it.Ask)
	}
	if it := item(t, "sessions", "S"); it.Ask != AskText || it.Current != CurrentSession {
		t.Errorf("save as layout asks %v from %v, want a name prefilled with the session's", it.Ask, it.Current)
	}
}

func TestToolsFollowThePath(t *testing.T) {
	look := func(p string) (string, error) {
		if p == "lazygit" || p == "hunk" {
			return "/bin/" + p, nil
		}
		return "", errors.New("not found")
	}
	ts := Tools(look)
	if len(ts) != 2 || ts[0].Name != "lazygit" || ts[1].Name != "hunk" {
		t.Fatalf("got %+v", ts)
	}
	if a := ts[1].Argv; len(a) != 2 || a[0] != "hunk" || a[1] != "diff" {
		t.Errorf("hunk argv %v", a)
	}
	r := NewRoot(ts, nil)
	keys := ""
	for _, it := range r.Tools {
		keys += it.Key
	}
	// The scratch float comes first, before the tools; the alerts row last.
	if keys != "`lLhHw" || len(r.Layers) != 7 {
		t.Errorf("root tools %q, %d layers", keys, len(r.Layers))
	}
}

func TestAlertsRowShowsOnOff(t *testing.T) {
	on := true
	r := NewRoot(nil, func() bool { return on })
	row := r.Tools[len(r.Tools)-1]
	if row.Key != "w" || !row.Repeat || row.Run == nil {
		t.Fatalf("alerts row %+v", row)
	}
	if got := row.Hint(); got != "on" {
		t.Errorf("hint %q, want on", got)
	}
	on = false
	if got := row.Hint(); got != "off" {
		t.Errorf("hint %q, want off", got)
	}
	if r := NewRoot(nil, nil); r.Tools[len(r.Tools)-1].Hint != nil {
		t.Errorf("no hint wanted without a state")
	}
}

func TestEveryItemHasASection(t *testing.T) {
	for _, l := range All() {
		for _, it := range l.Items {
			if it.Section == "" {
				t.Errorf("%s %s: no section", l.ID, it.Key)
			}
		}
	}
	if item(t, "panes", "x").Section != "pane" || item(t, "sessions", "5").Section != "switch" || item(t, "sessions", "o").Section != "app" {
		t.Error("sections are not the ones docs/overlay.md names")
	}
}

func TestNativeMirrorsRexsActions(t *testing.T) {
	// The Rex action each mirrored item names, and the direction split takes.
	want := map[[2]string][2]string{
		{"panes", "v"}: {"pane.split", "right"}, {"panes", "s"}: {"pane.split", "down"},
		{"panes", "x"}: {"pane.close", ""}, {"panes", "z"}: {"pane.zoom", ""},
	}
	for _, l := range All() {
		for _, it := range l.Items {
			w, mirrored := want[[2]string{l.ID, it.Key}]
			if !mirrored {
				if it.Native.Action != "" {
					t.Errorf("%s %s mirrors %q, want nothing", l.ID, it.Key, it.Native.Action)
				}
				continue
			}
			if it.Native.Action != w[0] || it.Native.Args["direction"] != w[1] {
				t.Errorf("%s %s: native %+v, want %v", l.ID, it.Key, it.Native, w)
			}
		}
	}
}

func TestCoverageItemsRepeatOrClose(t *testing.T) {
	// Raise, lower and reload keep the overlay open; the others close it.
	for _, k := range [][2]string{{"floats", "r"}, {"floats", "o"}, {"config", "r"}} {
		if it := item(t, k[0], k[1]); !it.Repeat {
			t.Errorf("%v should repeat", k)
		}
	}
	for _, k := range [][2]string{{"panes", "t"}, {"panes", "e"}, {"panes", "u"}, {"tabs", "w"}, {"floats", "-"}, {"floats", "x"}, {"floats", "s"}, {"floats", "c"}, {"floats", "l"}, {"hosts", "f"}} {
		if it := item(t, k[0], k[1]); !it.Closes() {
			t.Errorf("%v should close", k)
		}
	}
}

func TestHostsPickFromTheHostsList(t *testing.T) {
	for _, k := range []string{"c", "d"} {
		if it := item(t, "hosts", k); it.Ask != AskHost || !it.Closes() {
			t.Errorf("hosts %s: ask %v, closes %v", k, it.Ask, it.Closes())
		}
	}
	if item(t, "hosts", "f").Ask != AskNothing {
		t.Error("forward a port asks nothing: the app asks")
	}
}
