package ui

import (
	"errors"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lthiagol/dissonauro/internal/keys"
	"github.com/lthiagol/dissonauro/internal/rex"
)

// loadKeymap answers client.keymap with the fixture and takes the read in, as
// the background read does.
func loadKeymap(t *testing.T, m *Model, f *rex.Fake) {
	t.Helper()
	raw, err := os.ReadFile("../keys/testdata/keymap.json")
	if err != nil {
		t.Fatal(err)
	}
	f.Responses["client.keymap"] = string(raw)
	m.Update(m.readKeymap()())
}

// lineWith is the screen line that holds s.
func lineWith(t *testing.T, m *Model, s string) string {
	t.Helper()
	return strings.Split(m.View(), "\n")[lineOf(t, m, s)]
}

// runAll runs cmd and the commands a batch holds, and gives their messages.
func runAll(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if b, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range b {
			out = append(out, runAll(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

func TestInitReadsTheKeymapInTheBackground(t *testing.T) {
	m, f := newModel(t, 90, 30)
	f.Responses["client.keymap"] = `{"bindings":[{"keys":["cmd+d"],"action":"pane.split","args":{"direction":"right"}}]}`
	for _, msg := range runAll(m.Init()) {
		m.Update(msg)
	}
	if m.keymap == nil || len(m.keymap.Bindings) != 1 {
		t.Fatalf("keymap not read: %+v", m.keymap)
	}
	if !hasMethod(f, "client.keymap") {
		t.Errorf("methods %v: no client.keymap", methods(f))
	}
}

func hasMethod(f *rex.Fake, want string) bool {
	for _, m := range methods(f) {
		if m == want {
			return true
		}
	}
	return false
}

func TestRowsShowTheKeyOfRexsAction(t *testing.T) {
	m, f := newModel(t, 90, 30)
	press(m, "p")
	if strings.ContainsAny(lineWith(t, m, "split right"), "⌘⇧⌃") {
		t.Fatal("a key is shown before the keymap has answered")
	}
	press(m, "esc")
	loadKeymap(t, m, f)
	press(m, "p")
	for _, c := range []struct{ row, key string }{
		{"split right", "⌘D"},
		{"split down", "⇧⌘D"},
		{"close pane", "⌘W"},
		{"zoom / unzoom", "⌃G"},
	} {
		if l := lineWith(t, m, c.row); !strings.HasSuffix(strings.TrimRight(l, " │"), c.key) {
			t.Errorf("%q row %q: want %s at its end", c.row, l, c.key)
		}
	}
	if l := lineWith(t, m, "rename pane"); strings.ContainsAny(l, "⌘⇧⌃") {
		t.Errorf("rename pane has no Rex action, but its row is %q", l)
	}
}

func TestRepeatMarkStaysBesideTheKey(t *testing.T) {
	m, f := newModel(t, 90, 30)
	loadKeymap(t, m, f)
	press(m, "p")
	if l := lineWith(t, m, "resize left"); !strings.Contains(l, "↻") {
		t.Errorf("resize left lost its repeat mark: %q", l)
	}
}

func TestQuestionMarkOpensEveryBinding(t *testing.T) {
	m, f := newModel(t, 90, 30)
	loadKeymap(t, m, f)
	press(m, "?")
	has(t, m, "╭─ dissonauro › keys ─", "Managr", "Actions", "dz_overlay", "⌃A", "(dissonauro/init.lua:41)", "⌘W")
	has(t, m, "esc back · ⌫ back · / filter · ctrl+c close")
	lacks(t, m, "layers", "go to")
	if len(methods(f)) != 1 {
		t.Errorf("the sheet called Rex: %v", methods(f))
	}
}

func TestQuestionMarkOnlyFromTheRoot(t *testing.T) {
	m, f := newModel(t, 90, 30)
	loadKeymap(t, m, f)
	press(m, "p", "?")
	has(t, m, "╭─ dissonauro › panes ─")
	if strings.Contains(m.View(), "› keys") {
		t.Error("? opened the sheet from a layer")
	}
}

func TestSheetFilters(t *testing.T) {
	m, f := newModel(t, 90, 30)
	loadKeymap(t, m, f)
	press(m, "?", "/")
	typeText(m, "zoom")
	has(t, m, "pane.zoom", "/zoom")
	lacks(t, m, "dz_overlay", "pane.close")
	press(m, "esc")
	press(m, "esc")
	press(m, "?", "/")
	typeText(m, "cmd")
	press(m, "enter")
	has(t, m, "pane.close", "pane.split", "⌘W")
	lacks(t, m, "dz_overlay")
}

func TestSheetKeysDoNothing(t *testing.T) {
	m, f := newModel(t, 90, 30)
	loadKeymap(t, m, f)
	press(m, "?")
	before := len(methods(f))
	cmd := press(m, "p", "x", "enter", "n", "[")
	if quits(cmd) || m.Done {
		t.Error("a key on the sheet closed the overlay")
	}
	has(t, m, "› keys")
	if len(methods(f)) != before {
		t.Errorf("keys on the sheet called Rex: %v", methods(f))
	}
}

func TestSheetTapDoesNothing(t *testing.T) {
	m, f := newModel(t, 90, 30)
	loadKeymap(t, m, f)
	press(m, "?")
	before := len(methods(f))
	if quits(tap(m, 20, lineOf(t, m, "pane.zoom"))) {
		t.Error("a tap on the sheet closed the overlay")
	}
	has(t, m, "› keys")
	if len(methods(f)) != before {
		t.Errorf("a tap on the sheet called Rex: %v", methods(f))
	}
}

func TestSheetTapOnABareKeyDoesNothing(t *testing.T) {
	// The resize mode's h is the root key of the hunk tool: a tap on its row
	// must not press it.
	m, f := newModel(t, 90, 30)
	loadKeymap(t, m, f)
	press(m, "?")
	before := len(methods(f))
	if quits(tap(m, 20, lineOf(t, m, "mode resize"))) {
		t.Error("a tap on the sheet closed the overlay")
	}
	has(t, m, "› keys", "mode resize")
	if len(methods(f)) != before {
		t.Errorf("a tap on a bare-key row called Rex: %v", methods(f))
	}
}

func TestEscLeavesTheSheet(t *testing.T) {
	m, f := newModel(t, 90, 30)
	loadKeymap(t, m, f)
	press(m, "?", "esc")
	has(t, m, "╭─ dissonauro ─", "layers")
	lacks(t, m, "› keys")
	press(m, "?", "backspace")
	lacks(t, m, "› keys")
}

func TestSheetSaysItIsLoading(t *testing.T) {
	m, _ := newModel(t, 90, 30)
	press(m, "?")
	has(t, m, "loading…")
}

func TestFailedReadIsSaidOnTheSheet(t *testing.T) {
	m, f := newModel(t, 90, 30)
	f.Errors["client.keymap"] = errors.New("client.keymap: no answer within 10s")
	m.Update(m.readKeymap()())
	press(m, "p")
	if strings.ContainsAny(lineWith(t, m, "split right"), "⌘⇧⌃") {
		t.Error("a key is shown with no keymap")
	}
	press(m, "esc", "?")
	has(t, m, "no answer within 10s")
	lacks(t, m, "loading…")
}

func TestKeymapWithNoBindingsSaysSo(t *testing.T) {
	m, _ := newModel(t, 90, 30)
	m.Update(keymapMsg{km: keys.Keymap{}})
	press(m, "?")
	has(t, m, "no key bindings")
}

func TestAppKeysShowBesideTheAction(t *testing.T) {
	m, f := newModel(t, 90, 30)
	m.AppKeymap = keys.FromApp(`{"bindings":[{"keys":["cmd+x"],"action":"pane.close"}]}`)
	loadKeymap(t, m, f)
	press(m, "p")
	if l := lineWith(t, m, "close pane"); !strings.HasSuffix(strings.TrimRight(l, " │"), "⌘X") {
		t.Errorf("close pane: want the app's ⌘X at its end, got %q", l)
	}
	press(m, "esc", "?")
	has(t, m, "⌘X", "(app)", "(dissonauro/init.lua:41)")
}

func TestAppKeysShowWhenTheServerReadFails(t *testing.T) {
	m, f := newModel(t, 90, 30)
	m.AppKeymap = keys.FromApp(`{"bindings":[{"keys":["cmd+x"],"action":"pane.close"}]}`)
	f.Errors["client.keymap"] = errors.New("client.keymap: no answer within 10s")
	m.Update(m.readKeymap()())
	press(m, "p")
	if l := lineWith(t, m, "close pane"); !strings.Contains(l, "⌘X") {
		t.Errorf("close pane: want the app's ⌘X, got %q", l)
	}
	press(m, "esc", "?")
	has(t, m, "no answer within 10s", "⌘X")
}
