package ui

import (
	"errors"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lthiagol/dissonauro/internal/actions"
	"github.com/lthiagol/dissonauro/internal/layers"
	"github.com/lthiagol/dissonauro/internal/places"
	"github.com/lthiagol/dissonauro/internal/rex"
	"github.com/lthiagol/dissonauro/internal/view"
)

const (
	target = "block:01a260ce-7a4c-7552-a349-2d08e53095f7"
	other  = "block:01a260ce-7a70-7939-9621-26b45bb5027e"
	self   = "block:overlay"
)

var allTools = func(string) (string, error) { return "/bin/x", nil }

// newModel opens the overlay on the "two" fixture (two shells side by side,
// the target on the left) in a w×h window.
func newModel(t *testing.T, w, h int) (*Model, *rex.Fake) {
	t.Helper()
	raw, err := os.ReadFile("../view/testdata/two.json")
	if err != nil {
		t.Fatal(err)
	}
	v, err := view.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	f := rex.NewFake()
	f.Responses["session.view"] = string(raw)
	m := New(&actions.Ctx{Client: f, Target: target, Self: self}, layers.NewRoot(layers.Tools(allTools)), v)
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m, f
}

func keyMsg(k string) tea.KeyMsg {
	switch k {
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "ctrl+c":
		return tea.KeyMsg{Type: tea.KeyCtrlC}
	case "ctrl+a":
		return tea.KeyMsg{Type: tea.KeyCtrlA}
	case "ctrl+u":
		return tea.KeyMsg{Type: tea.KeyCtrlU}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "pgdown":
		return tea.KeyMsg{Type: tea.KeyPgDown}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
}

// press feeds keys and returns the last command.
func press(m *Model, keys ...string) tea.Cmd {
	var cmd tea.Cmd
	for _, k := range keys {
		_, cmd = m.Update(keyMsg(k))
	}
	return cmd
}

func typeText(m *Model, s string) {
	for _, r := range s {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func has(t *testing.T, m *Model, want ...string) {
	t.Helper()
	v := m.View()
	for _, w := range want {
		if !strings.Contains(v, w) {
			t.Errorf("view lacks %q:\n%s", w, v)
		}
	}
}

func lacks(t *testing.T, m *Model, bad ...string) {
	t.Helper()
	v := m.View()
	for _, b := range bad {
		if strings.Contains(v, b) {
			t.Errorf("view has %q:\n%s", b, v)
		}
	}
}

func methods(f *rex.Fake) []string {
	var ms []string
	for _, c := range f.Calls {
		if c.Method != "session.view" {
			ms = append(ms, c.Method)
		}
	}
	return ms
}

func TestRootShowsContextSectionsAndFooter(t *testing.T) {
	m, _ := newModel(t, 90, 30)
	has(t, m, "two › Window bf8058a4 › shell", "layers", "tools",
		"n  navigation", "move focus, swap panes", "l  lazygit", "L in a split",
		"esc close · / filter · ctrl+c close", "╭", "╯")
	lacks(t, m, "⌫ back")
	for i, l := range strings.Split(m.View(), "\n") {
		if w := len([]rune(l)); w != 90 {
			t.Errorf("line %d is %d wide: %q", i, w, l)
		}
	}
	if n := len(strings.Split(m.View(), "\n")); n != 30 {
		t.Errorf("%d lines, want 30", n)
	}
}

func TestToolsSectionGoesWithoutTools(t *testing.T) {
	m, _ := newModel(t, 90, 30)
	m.root = layers.NewRoot(nil)
	has(t, m, "layers")
	lacks(t, m, "tools")
}

func TestLayerAndBack(t *testing.T) {
	m, _ := newModel(t, 90, 30)
	press(m, "p")
	has(t, m, "› panes", "split, close, zoom", "v  split right", "h  resize left", "↻", "esc back · ⌫ back")
	lacks(t, m, "two › Window")
	press(m, "esc")
	has(t, m, "layers", "two › Window")
	press(m, "s", "backspace")
	has(t, m, "layers")
	if cmd := press(m, "backspace"); quits(cmd) {
		t.Error("⌫ on the root closed the overlay")
	}
}

func TestEscClosesFromRootAndFocusesTarget(t *testing.T) {
	m, f := newModel(t, 90, 30)
	if !quits(press(m, "esc")) {
		t.Fatal("esc on the root did not quit")
	}
	if c := f.Calls[len(f.Calls)-1]; c.Method != "session.focus_block" || c.Args["block_id"] != target {
		t.Errorf("last call %+v, want focus of the target", c)
	}
}

func TestFilterNarrowsAndEscClearsFirst(t *testing.T) {
	m, _ := newModel(t, 90, 30)
	press(m, "p", "/")
	typeText(m, "resize")
	has(t, m, "h  resize left", "/resize")
	lacks(t, m, "split right")
	press(m, "enter")
	has(t, m, "esc clear filter")
	press(m, "esc")
	has(t, m, "split right", "› panes")
	press(m, "esc")
	has(t, m, "two › Window")
}

func TestFilterMatchesHintsAndDropsEmptySections(t *testing.T) {
	m, _ := newModel(t, 90, 30)
	press(m, "/")
	typeText(m, "reorder")
	has(t, m, "t  tabs")
	lacks(t, m, "tools", "n  navigation")
	press(m, "esc")
	has(t, m, "tools", "n  navigation")
}

func TestRepeatItemStays(t *testing.T) {
	m, f := newModel(t, 90, 30)
	cmd := press(m, "n", "l")
	if quits(cmd) || m.Done {
		t.Fatal("a repeat item closed the overlay")
	}
	if m.ctx.Target != other {
		t.Errorf("target %s, want the right pane", m.ctx.Target)
	}
	if got := strings.Join(methods(f), " "); got != "session.focus_block session.focus_block" {
		t.Errorf("calls %s", got)
	}
	has(t, m, "› navigation")
	if f.Calls[len(f.Calls)-1].Method != "session.view" {
		t.Error("the view was not read again after the action")
	}
}

func TestOneShotFocusesTargetAndQuits(t *testing.T) {
	m, f := newModel(t, 90, 30)
	if !quits(press(m, "p", "z")) {
		t.Fatal("zoom did not quit")
	}
	want := "session.zoom_block session.focus_block"
	if got := strings.Join(methods(f), " "); got != want {
		t.Errorf("calls %s, want %s", got, want)
	}
}

// ctrlAWrites is what the target got: the write of a literal ctrl+a (0x01),
// or "" when there was none.
func ctrlAWrites(f *rex.Fake) string {
	for _, c := range f.Calls {
		if c.Method == "block.method" && c.Args["method"] == "write" {
			if args, ok := c.Args["args"].(map[string]any); ok && args["data"] == "\x01" {
				return "\x01"
			}
		}
	}
	return ""
}

func TestCtrlAPassesThroughAndCloses(t *testing.T) {
	m, f := newModel(t, 90, 30)
	m.PassCtrlA = true
	if !quits(press(m, "ctrl+a")) {
		t.Fatal("ctrl+a did not close the overlay")
	}
	if got := ctrlAWrites(f); got != "\x01" {
		t.Errorf("target got %q, want a literal ctrl+a", got)
	}
	want := "block.method session.focus_block"
	if got := strings.Join(methods(f), " "); got != want {
		t.Errorf("calls %s, want %s", got, want)
	}
	if c := f.Calls[len(f.Calls)-1]; c.Args["block_id"] != target {
		t.Errorf("focus went to %v, want the target", c.Args["block_id"])
	}
}

func TestCtrlAAfterAnotherKeyPassesThrough(t *testing.T) {
	m, f := newModel(t, 90, 30)
	m.PassCtrlA = true
	press(m, "p")
	if !quits(press(m, "ctrl+a")) {
		t.Fatal("ctrl+a after another key did not close the overlay")
	}
	if got := ctrlAWrites(f); got != "\x01" {
		t.Errorf("target got %q after another key, want a literal ctrl+a", got)
	}
}

func TestCtrlAAfterAClickPassesThrough(t *testing.T) {
	m, f := newModel(t, 90, 30)
	m.PassCtrlA = true
	wheel(m, tea.MouseButtonWheelDown)
	if !quits(press(m, "ctrl+a")) {
		t.Fatal("ctrl+a after a mouse event did not close the overlay")
	}
	if got := ctrlAWrites(f); got != "\x01" {
		t.Errorf("target got %q after a mouse event, want a literal ctrl+a", got)
	}
}

func TestCtrlAWithoutPassthroughDoesNothing(t *testing.T) {
	m, f := newModel(t, 90, 30)
	if quits(press(m, "ctrl+a")) || m.Done {
		t.Error("ctrl+a closed the overlay without DZ_PASSTHROUGH")
	}
	if got := ctrlAWrites(f); got != "" {
		t.Errorf("target got %q without DZ_PASSTHROUGH", got)
	}
}

func TestCloseOnlyDoesNotRefocus(t *testing.T) {
	m, f := newModel(t, 90, 30)
	if !quits(press(m, "p", "x")) {
		t.Fatal("close pane did not quit")
	}
	if got := strings.Join(methods(f), " "); got != "block.close" {
		t.Errorf("calls %s", got)
	}
}

func TestRenamePromptSendsTypedLabel(t *testing.T) {
	m, f := newModel(t, 90, 30)
	press(m, "p", "n")
	has(t, m, "pane name", "> shell", "enter run · esc cancel")
	press(m, "ctrl+u")
	typeText(m, "logs")
	if !quits(press(m, "enter")) {
		t.Fatal("rename did not quit")
	}
	c := f.Calls[0]
	if c.Method != "session.set_block_label" || c.Args["label"] != "logs" || c.Args["block_id"] != target {
		t.Errorf("call %+v", c)
	}
}

func TestPromptEscCancels(t *testing.T) {
	m, f := newModel(t, 90, 30)
	press(m, "t", "r", "esc")
	has(t, m, "› tabs", "r  rename tab")
	if len(methods(f)) != 0 {
		t.Errorf("calls %v", methods(f))
	}
}

func TestConfirmCloseSession(t *testing.T) {
	m, f := newModel(t, 90, 30)
	press(m, "s", "x")
	has(t, m, "close this session? (y/n)", "y yes · n no")
	press(m, "n")
	if len(methods(f)) != 0 {
		t.Errorf("n ran something: %v", methods(f))
	}
	if !quits(press(m, "x", "y")) {
		t.Fatal("y did not quit")
	}
	if got := strings.Join(methods(f), " "); got != "session.destroy" {
		t.Errorf("calls %s", got)
	}
}

func TestSessionAndTabKeysRunThroughTheApp(t *testing.T) {
	for _, tc := range []struct {
		keys   []string
		action string
		args   string
	}{
		{[]string{"n", "["}, "session.previous", ""},
		{[]string{"n", "]"}, "session.next", ""},
		{[]string{"s", "h"}, "session.new.on_host", ""},
		{[]string{"s", "o"}, "session.collapse_others", "session_id=session:01a260ce-7a4c-74a4-b5ad-25a0a51e8b10"},
	} {
		m, f := newModel(t, 90, 30)
		f.Responses["session.list_clients"] = `{"clients":[{"client_id":"client:app","info":{"kind":"app"}}]}`
		if !quits(press(m, tc.keys...)) {
			t.Errorf("%v did not quit", tc.keys)
		}
		if len(f.Dos) != 1 || f.Dos[0].Client != "client:app" || f.Dos[0].Action != tc.action || strings.Join(rex.KeyValues(f.Dos[0].Args), " ") != tc.args {
			t.Errorf("%v: dos %#v", tc.keys, f.Dos)
		}
	}
	m, f := newModel(t, 90, 30)
	if !quits(press(m, "n", "{")) {
		t.Fatal("previous tab did not quit")
	}
	if got := strings.Join(methods(f), " "); got != "session.focus_previous_window" {
		t.Errorf("calls %s", got)
	}
	m, f = newModel(t, 90, 30)
	press(m, "w") // no longer a key on the root
	lacks(t, m, "› sessions")
	if len(methods(f)) != 0 {
		t.Errorf("calls %v", methods(f))
	}
	press(m, "s")
	has(t, m, "› sessions", "h  new session on a host", "o  collapse other sessions")
}

func TestFailingActionShowsMessageAndStays(t *testing.T) {
	m, f := newModel(t, 90, 30)
	f.Errors["session.zoom_block"] = errors.New("session.zoom_block: no such block")
	if quits(press(m, "p", "z")) {
		t.Fatal("a failing action closed the overlay")
	}
	has(t, m, "session.zoom_block: no such block", "› panes")
}

func TestScrollPositionWhenRowsOverflow(t *testing.T) {
	m, _ := newModel(t, 60, 10)
	press(m, "s") // 19 lines, three of them headings; budget 10-2-2 = 6
	has(t, m, "6/19", "n  new session")
	press(m, "down")
	has(t, m, "7/19", "1  show session 1")
	press(m, "pgdown", "pgdown", "pgdown")
	has(t, m, "16/19", "9  show session 9")
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 40})
	lacks(t, m, "/19")
}

func TestNarrowRowsCutByPhrasesNeverPastFrame(t *testing.T) {
	m, _ := newModel(t, 44, 30)
	has(t, m, "move focus, swap panes")
	lacks(t, m, "move focus, swap panes, switch", "…")
	for i, l := range strings.Split(m.View(), "\n") {
		if w := len([]rune(l)); w != 44 {
			t.Errorf("line %d is %d wide: %q", i, w, l)
		}
	}
	m.Update(tea.WindowSizeMsg{Width: 8, Height: 6})
	for i, l := range strings.Split(m.View(), "\n") {
		if w := len([]rune(l)); w != 8 {
			t.Errorf("tiny: line %d is %d wide: %q", i, w, l)
		}
	}
}

func TestCtrlCClosesFromAPrompt(t *testing.T) {
	m, f := newModel(t, 90, 30)
	press(m, "p", "n")
	if !quits(press(m, "ctrl+c")) {
		t.Fatal("ctrl+c did not quit")
	}
	if got := strings.Join(methods(f), " "); got != "session.focus_block" {
		t.Errorf("calls %s", got)
	}
}

func TestFailedRefocusIsShownThenCloseLeaves(t *testing.T) {
	m, f := newModel(t, 90, 30)
	f.Errors["session.focus_block"] = errors.New("session.focus_block: gone")
	if quits(press(m, "esc")) {
		t.Fatal("quit although the refocus failed")
	}
	has(t, m, "session.focus_block: gone")
	if !quits(press(m, "esc")) {
		t.Fatal("second close did not quit")
	}
}

// lineOf is the screen row whose text contains s, or fails.
func lineOf(t *testing.T, m *Model, s string) int {
	t.Helper()
	for y, l := range strings.Split(m.View(), "\n") {
		if strings.Contains(l, s) {
			return y
		}
	}
	t.Fatalf("no line has %q:\n%s", s, m.View())
	return -1
}

// tap is a left click released at (x, y), as Rex sends a tap.
func tap(m *Model, x, y int) tea.Cmd {
	m.Update(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	_, cmd := m.Update(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	return cmd
}

func wheel(m *Model, b tea.MouseButton) {
	m.Update(tea.MouseMsg{X: 5, Y: 5, Button: b, Action: tea.MouseActionPress})
}

func TestTapOnLayerRowOpensIt(t *testing.T) {
	m, f := newModel(t, 90, 30)
	tap(m, 20, lineOf(t, m, "p  panes"))
	has(t, m, "› panes")
	if len(methods(f)) != 0 {
		t.Errorf("calls %v", methods(f))
	}
}

func TestPressAloneDoesNothing(t *testing.T) {
	m, _ := newModel(t, 90, 30)
	m.Update(tea.MouseMsg{X: 20, Y: lineOf(t, m, "p  panes"), Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	has(t, m, "two › Window")
}

func TestTapOnItemRowRunsIt(t *testing.T) {
	m, f := newModel(t, 90, 30)
	press(m, "p")
	if !quits(tap(m, 10, lineOf(t, m, "z  zoom"))) {
		t.Fatal("tapping zoom did not quit")
	}
	if got := strings.Join(methods(f), " "); got != "session.zoom_block session.focus_block" {
		t.Errorf("calls %s", got)
	}
}

func TestTapOnToolRowTogglesTheFloat(t *testing.T) {
	m, f := newModel(t, 90, 30)
	if !quits(tap(m, 60, lineOf(t, m, "l  lazygit"))) {
		t.Fatal("tapping lazygit did not quit")
	}
	if got := methods(f); len(got) == 0 || got[len(got)-1] != "session.new_layer" {
		t.Errorf("calls %v, want a new_layer (not a split)", got)
	}
}

func TestTapOnScrolledListHitsTheDrawnRow(t *testing.T) {
	m, f := newModel(t, 60, 10)
	press(m, "s", "pgdown", "pgdown", "pgdown")
	y := lineOf(t, m, "9  show session 9")
	f.Calls = nil
	tap(m, 5, y)
	if len(f.Dos) == 0 && len(methods(f)) == 0 {
		t.Fatal("tap ran nothing")
	}
	// The same tap with the same rows as press "9" does.
	m2, f2 := newModel(t, 60, 10)
	press(m2, "s", "9")
	if strings.Join(methods(f), " ") != strings.Join(methods(f2), " ") || len(f.Dos) != len(f2.Dos) {
		t.Errorf("tap: %v %v; key 9: %v %v", methods(f), f.Dos, methods(f2), f2.Dos)
	}
}

func TestTapOnBlankHeadingOrContextDoesNothing(t *testing.T) {
	m, f := newModel(t, 90, 30)
	for _, y := range []int{0, lineOf(t, m, "two › Window"), lineOf(t, m, "layers"), 2, 25} {
		if cmd := tap(m, 10, y); cmd != nil {
			t.Errorf("tap at line %d gave a command", y)
		}
	}
	has(t, m, "two › Window", "layers")
	if len(methods(f)) != 0 {
		t.Errorf("calls %v", methods(f))
	}
}

func TestTapOnFooterBackAndClose(t *testing.T) {
	m, f := newModel(t, 90, 30)
	press(m, "p")
	tap(m, 5, 29) // "╰─ esc back · ..."
	has(t, m, "two › Window")
	b := strings.Split(m.View(), "\n")[29]
	col := len([]rune(b[:strings.Index(b, "ctrl+c close")]))
	if !quits(tap(m, col+2, 29)) {
		t.Fatal("tapping ctrl+c close did not quit")
	}
	if c := f.Calls[len(f.Calls)-1]; c.Method != "session.focus_block" {
		t.Errorf("last call %+v", c)
	}
}

func TestTapInPromptDoesNothing(t *testing.T) {
	m, f := newModel(t, 90, 30)
	press(m, "p", "n")
	for y := 0; y < 30; y++ {
		if cmd := tap(m, 5, y); cmd != nil {
			t.Errorf("tap at line %d in the prompt gave a command", y)
		}
	}
	has(t, m, "pane name")
	if len(methods(f)) != 0 {
		t.Errorf("calls %v", methods(f))
	}
}

func TestWheelScrolls(t *testing.T) {
	m, _ := newModel(t, 60, 10)
	press(m, "s")
	has(t, m, "6/19")
	wheel(m, tea.MouseButtonWheelDown)
	has(t, m, "7/19")
	wheel(m, tea.MouseButtonWheelUp)
	has(t, m, "6/19")
}

func TestTapWhileFilteringEndsTheFilter(t *testing.T) {
	m, f := newModel(t, 90, 30)
	press(m, "/")
	typeText(m, "pa")
	tap(m, 20, lineOf(t, m, "p  panes"))
	has(t, m, "› panes")
	lacks(t, m, "█")
	press(m, "z")
	if got := strings.Join(methods(f), " "); got != "session.zoom_block session.focus_block" {
		t.Errorf("z after the tap did not zoom, calls %s", got)
	}
}

func TestTapOnAskingItemWhileFilteringEndsTheFilter(t *testing.T) {
	m, f := newModel(t, 90, 30)
	press(m, "p", "/")
	typeText(m, "rename")
	tap(m, 20, lineOf(t, m, "n  rename pane"))
	has(t, m, "pane name")
	press(m, "esc")
	lacks(t, m, "█")
	press(m, "esc", "z")
	if got := strings.Join(methods(f), " "); got != "session.zoom_block session.focus_block" {
		t.Errorf("z after the cancelled prompt did not zoom, calls %s", got)
	}
}

func TestTapOnSideBorderDoesNothing(t *testing.T) {
	for _, x := range []int{0, 89} {
		m, f := newModel(t, 90, 30)
		tap(m, x, lineOf(t, m, "p  panes"))
		lacks(t, m, "› panes")
		if len(methods(f)) != 0 {
			t.Errorf("x=%d: calls %v", x, methods(f))
		}
	}
	for _, x := range []int{1, 88} {
		m, _ := newModel(t, 90, 30)
		tap(m, x, lineOf(t, m, "p  panes"))
		has(t, m, "› panes")
	}
}

func TestHintsHostsErrorKeepsTheMessageLine(t *testing.T) {
	m, _ := newModel(t, 80, 24)
	m.Hosts = func() ([]places.Host, error) { return nil, errors.New("hosts list broken") }
	m.Note(VersionMismatch("v0.1.0", "v0.2.0"))
	run(m, m.Init(), nil)
	has(t, m, "launcher v0.1.0 ≠ overlay v0.2.0:", "run dissonauro update")
	lacks(t, m, "hosts list broken")
	// Opening the places navigatr reads again, and its error is shown.
	openPlaces(t, m)
	has(t, m, "hosts list broken")
}

func TestVersionMismatchNote(t *testing.T) {
	m, _ := newModel(t, 80, 24)
	m.Note(VersionMismatch("v0.1.0", "v0.2.0"))
	want := "launcher v0.1.0 ≠ overlay v0.2.0: run dissonauro update"
	if !strings.Contains(m.View(), want) {
		t.Errorf("view lacks %q:\n%s", want, m.View())
	}
	for _, c := range [][2]string{{"v1", "v1"}, {"dev", "v1"}, {"v1", "dev"}, {"", "v1"}} {
		if got := VersionMismatch(c[0], c[1]); got != "" {
			t.Errorf("VersionMismatch(%q, %q) = %q, want none", c[0], c[1], got)
		}
	}
}

// shownWords is the set of words drawn on the screen, without the frame.
func shownWords(m *Model) map[string]bool {
	ws := map[string]bool{}
	for _, l := range strings.Split(m.View(), "\n") {
		for _, w := range strings.Fields(strings.ReplaceAll(l, "│", " ")) {
			ws[w] = true
		}
	}
	return ws
}

const longMsg = "alpha bravo charlie delta echo foxtrot golf hotel india juliet kilo lima mike november oscar papa"

func TestLongMessageWrapsAndEveryWordIsOnScreen(t *testing.T) {
	m, _ := newModel(t, 40, 30)
	m.Note(longMsg)
	ws := shownWords(m)
	for _, w := range strings.Fields(longMsg) {
		if !ws[w] {
			t.Errorf("word %q is not on screen:\n%s", w, m.View())
		}
	}
	// The message wraps onto several rows, each as wide as the frame.
	if lineOf(t, m, "alpha") == lineOf(t, m, "papa") {
		t.Errorf("message did not wrap:\n%s", m.View())
	}
	for i, l := range strings.Split(m.View(), "\n") {
		if w := len([]rune(l)); w != 40 {
			t.Errorf("line %d is %d wide: %q", i, w, l)
		}
	}
}

func TestMessageWrapsAtWordBoundaries(t *testing.T) {
	m, _ := newModel(t, 40, 30)
	m.Note("launcher v0.1.0 ≠ overlay v0.2.0: run dissonauro update")
	// The frame is 36 columns inside: the note breaks after whole words, and
	// "run" is not split from "dissonauro".
	has(t, m, "launcher v0.1.0 ≠ overlay v0.2.0:", "run dissonauro update")
	if lineOf(t, m, "launcher") == lineOf(t, m, "run dissonauro") {
		t.Errorf("note did not wrap:\n%s", m.View())
	}
}

func TestTapsStillHitRowsWithAWrappedMessage(t *testing.T) {
	m, f := newModel(t, 40, 20)
	m.Note(longMsg)
	// A tap on the message's rows does nothing.
	if cmd := tap(m, 5, lineOf(t, m, "papa")); cmd != nil {
		t.Error("tap on the message gave a command")
	}
	if len(methods(f)) != 0 {
		t.Errorf("tap on the message ran %v", methods(f))
	}
	// The list above it still takes taps on the rows it shows.
	tap(m, 10, lineOf(t, m, "p  panes"))
	has(t, m, "› panes")
	if len(methods(f)) != 0 {
		t.Errorf("calls %v", methods(f))
	}
}
