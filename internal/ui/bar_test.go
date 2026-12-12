package ui

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/lthiagol/dissonauro/internal/actions"
	"github.com/lthiagol/dissonauro/internal/rex"
	"github.com/lthiagol/dissonauro/internal/view"
)

// barModel is newModel in the bar style, with the overlay's own float at the
// bar's bounds (the launcher opens it there), so a resize has a layer to move.
func barModel(t *testing.T, w, h int) (*Model, *rex.Fake) {
	t.Helper()
	m, f := newModel(t, w, h)
	floatOwnLayer(t, m, f, 0.12)
	m.Bar = true
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	f.Calls = nil
	return m, f
}

// floatOwnLayer adds the overlay's own float, of height h, to the view and to
// what session.view answers, so a read after an action still has it.
func floatOwnLayer(t *testing.T, m *Model, f *rex.Fake, h float64) {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(f.Responses["session.view"]), &doc); err != nil {
		t.Fatal(err)
	}
	w0 := doc["windows"].([]any)[0].(map[string]any)
	w0["layers"] = append(w0["layers"].([]any), map[string]any{
		"layer_id": "layer:own", "kind": "float", "bounds": []any{0, 1 - h, 1, h},
		"blocks": []any{map[string]any{"block_id": self, "label": "dz:overlay"}},
	})
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	v, err := view.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	f.Responses["session.view"] = string(raw)
	m.view = v
}

// barText is the bar's rows as drawn, colours taken out.
func barText(m *Model) []string {
	return strings.Split(ansi.Strip(m.View()), "\n")
}

// barCol is the column where text starts on row y of the bar.
func barCol(t *testing.T, m *Model, y int, text string) int {
	t.Helper()
	row := barText(m)[y]
	i := strings.Index(row, text)
	if i < 0 {
		t.Fatalf("row %d has no %q: %q", y, text, row)
	}
	return lipgloss.Width(row[:i])
}

func TestBarIsRuleAndTwoLinesOfKeys(t *testing.T) {
	m, _ := barModel(t, 60, 3)
	rows := barText(m)
	if len(rows) != 3 {
		t.Fatalf("%d rows, want 3:\n%s", len(rows), m.View())
	}
	if !strings.HasPrefix(rows[0], "─") || strings.ContainsAny(rows[0], "╭│╰") {
		t.Errorf("the top row is not a plain rule: %q", rows[0])
	}
	if !strings.HasPrefix(rows[1], " dissonauro │ ") {
		t.Errorf("the breadcrumb does not start the first line: %q", rows[1])
	}
	for _, want := range []string{"j places", "a agents", "tab back", "n navigation", "p panes"} {
		if !strings.Contains(rows[1]+rows[2], want) {
			t.Errorf("no %q on the bar:\n%s", want, m.View())
		}
	}
	for i, r := range rows {
		if w := ansi.StringWidth(r); w != 60 {
			t.Errorf("row %d is %d wide, want 60: %q", i, w, r)
		}
	}
}

func TestBarOverflowEndsWithMore(t *testing.T) {
	m, _ := barModel(t, 40, 3)
	rows := barText(m)
	if !strings.HasSuffix(strings.TrimRight(rows[2], " "), "…  ? more") {
		t.Errorf("the second line does not end with the overflow mark: %q", rows[2])
	}
	for i, r := range rows {
		if w := ansi.StringWidth(r); w != 40 {
			t.Errorf("row %d is %d wide, want 40: %q", i, w, r)
		}
	}
	// A key is whole or gone: no line ends in the middle of a label.
	for _, r := range rows[1:] {
		if strings.Contains(r, "navigatio ") || strings.Contains(r, "sessio ") {
			t.Errorf("a key was cut: %q", r)
		}
	}
}

func TestBarLayerShowsItsKeys(t *testing.T) {
	m, _ := barModel(t, 90, 3)
	press(m, "p")
	rows := barText(m)
	if !strings.HasPrefix(rows[1], " dissonauro › panes │ ") {
		t.Errorf("the breadcrumb is not the layer's: %q", rows[1])
	}
	if !strings.Contains(rows[1], "v split right") {
		t.Errorf("no item on the bar:\n%s", m.View())
	}
	if strings.Contains(m.View(), "╭") {
		t.Errorf("the bar has a frame side:\n%s", m.View())
	}
}

func TestBarFilterNarrowsKeys(t *testing.T) {
	m, _ := barModel(t, 90, 3)
	press(m, "p", "/")
	typeText(m, "zoom")
	rows := barText(m)
	if !strings.Contains(rows[1], "/zoom█") {
		t.Errorf("the filter is not on the breadcrumb: %q", rows[1])
	}
	if !strings.Contains(rows[1]+rows[2], "z zoom") || strings.Contains(rows[1]+rows[2], "v split right") {
		t.Errorf("the filter did not narrow the keys:\n%s", m.View())
	}
}

func TestBarTapRunsTheKeyUnderIt(t *testing.T) {
	m, _ := barModel(t, 90, 3)
	tap(m, barCol(t, m, 1, "p panes")+1, 1)
	if m.layer == nil || m.layer.ID != "panes" {
		t.Fatalf("a tap on p panes did not open the panes layer:\n%s", m.View())
	}
	if strings.Contains(m.View(), "╭") {
		t.Errorf("opening a layer by tap took the panel:\n%s", m.View())
	}
}

func TestBarTapOnTheRuleAndGapsDoNothing(t *testing.T) {
	m, f := barModel(t, 90, 3)
	tap(m, 10, 0)
	tap(m, 0, 1)
	if m.layer != nil || len(methods(f)) != 0 {
		t.Errorf("a tap on the rule or a gap ran something: layer %v, calls %v", m.layer, methods(f))
	}
}

func TestBarMoreOpensTheFullListAndEscGoesBack(t *testing.T) {
	m, _ := barModel(t, 40, 3)
	press(m, "p")
	if strings.Contains(m.View(), "╭") {
		t.Fatalf("the layer is not the bar:\n%s", m.View())
	}
	tap(m, barCol(t, m, 2, "? more"), 2)
	if !m.expanded {
		t.Fatal("the overflow mark did not open the full list")
	}
	// The float is resized to the panel, and the overlay is drawn at its size.
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 12})
	has(t, m, "╭─ dissonauro › panes ─", "split", "v  split right")
	press(m, "esc")
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 3})
	if m.layer == nil || m.expanded {
		t.Errorf("esc did not go back to the bar on the same layer: layer %v, expanded %v", m.layer, m.expanded)
	}
	if strings.Contains(m.View(), "╭") {
		t.Errorf("esc did not give the bar back:\n%s", m.View())
	}
}

// The bar's "? more" on the root opens the root's full list in the panel, not
// the keys sheet; in the panel "?" opens the sheet, and esc goes back to the bar.
func TestBarRootMoreOpensTheRootInThePanel(t *testing.T) {
	m, _ := barModel(t, 40, 3)
	tap(m, barCol(t, m, 2, "? more"), 2)
	if !m.expanded || m.help {
		t.Fatalf("expanded %v, help %v: the mark should open the root in the panel", m.expanded, m.help)
	}
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 12})
	has(t, m, "╭─ dissonauro ─", "go to", "layers", "esc back", "/ search")
	press(m, "?")
	if !m.help {
		t.Fatal("? in the panel did not open the keys sheet")
	}
	press(m, "esc")
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 3})
	if m.expanded || m.help {
		t.Errorf("esc did not go back to the bar: expanded %v, help %v", m.expanded, m.help)
	}
	if strings.Contains(m.View(), "╭") {
		t.Errorf("esc did not give the bar back:\n%s", m.View())
	}
}

// A layer picked from the root's full list opens on the bar, as from the bar.
func TestBarLayerPickedFromTheExpandedRootOpensOnTheBar(t *testing.T) {
	m, _ := barModel(t, 40, 3)
	press(m, "?")
	press(m, "p")
	if m.layer == nil || m.expanded {
		t.Fatalf("layer %v, expanded %v: the layer should open on the bar", m.layer, m.expanded)
	}
	if strings.Contains(m.View(), "╭") {
		t.Errorf("the layer is not the bar:\n%s", m.View())
	}
}

func TestBarEscLeavesTheExpandedRootNotTheOverlay(t *testing.T) {
	m, _ := barModel(t, 40, 3)
	press(m, "?")
	if !m.expanded {
		t.Fatal("? on the bar's root did not open the full list")
	}
	if quits(press(m, "esc")) || m.expanded {
		t.Errorf("esc on the expanded root: quit %v, expanded %v", m.Done, m.expanded)
	}
}

func TestBarNavigatrSwitchesTheFloatToThePanel(t *testing.T) {
	m, f := barModel(t, 60, 3)
	press(m, "j")
	has(t, m, "╭─ dissonauro › places ─")
	if got := lastBounds(t, f); !sameBounds(got, actions.CenteredFloat) {
		t.Errorf("the float went to %v, want the panel's %v", got, actions.CenteredFloat)
	}
	f.Calls = nil
	press(m, "esc")
	if got := lastBounds(t, f); !sameBounds(got, []float64{0, 0.88, 1, 0.12}) {
		t.Errorf("the float went back to %v, want the default bar's bounds", got)
	}
	if strings.Contains(m.View(), "╭") {
		t.Errorf("the bar did not come back:\n%s", m.View())
	}
}

func TestBarPromptAndSheetUseThePanel(t *testing.T) {
	m, f := barModel(t, 60, 3)
	press(m, "?")
	if got := lastBounds(t, f); !sameBounds(got, actions.CenteredFloat) {
		t.Errorf("the sheet did not take the panel: %v", got)
	}
	press(m, "esc")
	press(m, "s", "n")
	if m.prompt == nil {
		t.Fatal("n in sessions did not ask for a name")
	}
	if got := lastBounds(t, f); !sameBounds(got, actions.CenteredFloat) {
		t.Errorf("the prompt did not take the panel: %v", got)
	}
}

func TestBarChangesNothingWhenTheSizeStays(t *testing.T) {
	m, f := barModel(t, 60, 3)
	press(m, "p", "esc", "n")
	if len(methods(f)) != 0 {
		t.Errorf("a bar screen resized the float: %v", methods(f))
	}
}

func TestBarWithoutAFloatOfItsOwnDrawsButDoesNotResize(t *testing.T) {
	m, f := newModel(t, 60, 3)
	m.Bar = true
	press(m, "j")
	press(m, "esc")
	if len(methods(f)) != 0 {
		t.Errorf("calls %v", methods(f))
	}
}

func TestBarNoteTakesTheLinesUntilItClears(t *testing.T) {
	m, _ := barModel(t, 60, 3)
	m.msg = "could not reach box: connection refused"
	rows := barText(m)
	if !strings.Contains(rows[1]+rows[2], "could not reach box") {
		t.Errorf("the message is not on the bar:\n%s", m.View())
	}
	m.msg = ""
	if rows := barText(m); !strings.Contains(rows[1], "j places") {
		t.Errorf("the keys did not come back:\n%s", m.View())
	}
}

func TestBarTapOnKeyRunsItLikeTheKey(t *testing.T) {
	m, f := barModel(t, 90, 3)
	m.ctx.StateDir = t.TempDir()
	tap(m, barCol(t, m, 1, "tab back")+1, 1)
	if len(methods(f)) != 0 || m.msg != "no previous place" {
		t.Errorf("tab back in the bar: calls %v, message %q", methods(f), m.msg)
	}
}

// lastBounds is the bounds of the last session.resize_layer call.
func lastBounds(t *testing.T, f *rex.Fake) []float64 {
	t.Helper()
	var got []float64
	for _, c := range f.Calls {
		if c.Method != "session.resize_layer" {
			continue
		}
		raw, _ := c.Args["bounds"].([]any)
		got = nil
		for _, v := range raw {
			got = append(got, v.(float64))
		}
	}
	if got == nil {
		t.Fatalf("no session.resize_layer call: %v", methods(f))
	}
	return got
}

func sameBounds(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Abs(a[i]-b[i]) > 1e-9 {
			return false
		}
	}
	return true
}

func TestBarNoteIsShownWhole(t *testing.T) {
	m, _ := barModel(t, 40, 3)
	m.msg = "launcher v0.0.0-old ≠ overlay v0.0.0-test: run dissonauro update"
	rows := barText(m)
	if !strings.Contains(rows[1]+" "+rows[2], "run dissonauro update") {
		t.Errorf("the message is cut:\n%s", m.View())
	}
}

func TestBarLinesFollowTheRowsTheFloatHas(t *testing.T) {
	m, _ := barModel(t, 30, 4)
	if rows := barText(m); len(rows) != 4 || strings.TrimSpace(rows[3]) == "" {
		t.Errorf("a four-row bar does not use its third line:\n%s", m.View())
	}
	m, _ = barModel(t, 60, 2)
	if rows := barText(m); len(rows) != 2 || !strings.Contains(rows[1], "j places") {
		t.Errorf("a two-row bar:\n%s", m.View())
	}
}

func TestBarTapOnAnInfoNoteClearsItAndRunsNothing(t *testing.T) {
	m, f := barModel(t, 90, 3)
	col := barCol(t, m, 1, "p panes")
	m.info = "config reloaded"
	m.Update(tea.MouseMsg{X: col + 1, Y: 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.info == "" {
		t.Fatal("the press cleared the note before the release")
	}
	tap(m, col+1, 1)
	if m.info != "" || m.layer != nil || len(methods(f)) != 0 {
		t.Errorf("info %q, layer %v, calls %v", m.info, m.layer, methods(f))
	}
	if rows := barText(m); !strings.Contains(rows[1], "p panes") {
		t.Errorf("the keys did not come back:\n%s", m.View())
	}
}

func TestBarTapOnAnErrorClearsItAndRunsNothing(t *testing.T) {
	m, f := barModel(t, 90, 3)
	m.msg = "could not reach box: connection refused"
	tap(m, 3, 2)
	if m.msg != "" || len(methods(f)) != 0 {
		t.Errorf("message %q, calls %v", m.msg, methods(f))
	}
	if rows := barText(m); !strings.Contains(rows[1], "j places") {
		t.Errorf("the keys did not come back:\n%s", m.View())
	}
}

func TestBarReturnsToTheLaunchersBounds(t *testing.T) {
	m, f := barModel(t, 60, 3)
	m.BarBounds = []float64{0, 0.8, 1, 0.2}
	press(m, "j")
	press(m, "esc")
	if got := lastBounds(t, f); !sameBounds(got, []float64{0, 0.8, 1, 0.2}) {
		t.Errorf("the float went back to %v, want the launcher's bounds", got)
	}
}

func TestBarKeepsItsBoundsWhenTheTabResizes(t *testing.T) {
	m, f := barModel(t, 60, 3)
	// A tab resize, or a first size that is the terminal's default, does not
	// move the float: its bounds are the launcher's.
	for _, h := range []int{6, 1, 24, 3} {
		m.Update(tea.WindowSizeMsg{Width: 60, Height: h})
	}
	if len(methods(f)) != 0 {
		t.Errorf("the sizes resized the bar: %v", methods(f))
	}
}

func TestBarDrawsAsManyKeyRowsAsTheFloatHas(t *testing.T) {
	for _, h := range []int{1, 2, 3, 6} {
		m, _ := barModel(t, 60, h)
		rows := barText(m)
		if len(rows) != h {
			t.Fatalf("%d rows at height %d:\n%s", len(rows), h, m.View())
		}
		for i, r := range rows {
			if w := ansi.StringWidth(r); w != 60 {
				t.Errorf("height %d: row %d is %d wide, want 60: %q", h, i, w, r)
			}
		}
		if h == 1 {
			if strings.Contains(rows[0], "─") || !strings.HasPrefix(rows[0], " dissonauro │ ") {
				t.Errorf("a one-row bar is not the breadcrumb and keys: %q", rows[0])
			}
			continue
		}
		if !strings.HasPrefix(rows[0], "─") || strings.ContainsAny(rows[0], "╭│╰") {
			t.Errorf("height %d: the top row is not a plain rule: %q", h, rows[0])
		}
		if !strings.HasPrefix(rows[1], " dissonauro │ ") {
			t.Errorf("height %d: the breadcrumb does not start the first key row: %q", h, rows[1])
		}
	}
}

func TestBarOneRowShowsTheOverflowMark(t *testing.T) {
	m, _ := barModel(t, 40, 1)
	rows := barText(m)
	if !strings.HasSuffix(strings.TrimRight(rows[0], " "), "…  ? more") {
		t.Errorf("the one row does not end with the overflow mark: %q", rows[0])
	}
}

func TestBarSixRowsDoNotAddOverflow(t *testing.T) {
	m, _ := barModel(t, 60, 6)
	if strings.Contains(m.View(), "? more") {
		t.Errorf("six rows at 60 columns still overflow:\n%s", m.View())
	}
}

func TestBarOneRowTapOpensTheKeyNavigatr(t *testing.T) {
	m, _ := barModel(t, 90, 1)
	tap(m, barCol(t, m, 0, "j places")+1, 0)
	// Rex answers the panel's resize with the panel's size.
	m.Update(tea.WindowSizeMsg{Width: 90, Height: 30})
	has(t, m, "╭─ dissonauro › places ─")
}

func TestBarWithNoRowsDrawsNothing(t *testing.T) {
	m, f := barModel(t, 40, 3)
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 0})
	if got := m.View(); got != "" {
		t.Errorf("a bar with no rows drew %q", got)
	}
	m.msg = "could not reach box: connection refused"
	tap(m, 3, 0)
	tap(m, 3, 1)
	if len(methods(f)) != 0 {
		t.Errorf("a tap in a bar with no rows ran something: %v", methods(f))
	}
}
