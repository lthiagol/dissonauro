package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/lthiagol/dissonauro/internal/rex"
)

// openSearch is the root's `/`, with its read of every server run.
func openSearch(t *testing.T, m *Model) {
	t.Helper()
	run(m, press(m, "/"), nil)
}

// firstRow is the first row of the list as drawn: the screen's first line is
// the context line, the second is blank.
func firstRow(t *testing.T, m *Model) string {
	t.Helper()
	ls := drawn(m)
	if len(ls) < 3 {
		t.Fatalf("no row drawn:\n%s", m.View())
	}
	return ls[2]
}

func TestRootSlashSearchesActionsAndPanes(t *testing.T) {
	m, _ := placesModel(t, false)
	openSearch(t, m)
	has(t, m, "› search", "navigation › focus pane left", "panes › split right")
	lacks(t, m, "layers", "go to")
	if got := firstRow(t, m); !strings.HasPrefix(got, "navigation › focus pane left") {
		t.Errorf("empty query: first row %q, want the first action", got)
	}
}

func TestRootSearchRanksActions(t *testing.T) {
	m, _ := placesModel(t, false)
	openSearch(t, m)
	typeText(m, "split")
	if got := firstRow(t, m); !strings.HasPrefix(got, "panes › split right") {
		t.Errorf("first row %q, want panes › split right", got)
	}
	lacks(t, m, "navigation › focus")
}

// While the query is typed, down and ctrl+n move the cursor to the next
// match, up and ctrl+p back; the query keeps its letters.
func TestRootSearchArrowsMoveTheCursorWhileTyping(t *testing.T) {
	m, _ := placesModel(t, false)
	openSearch(t, m)
	typeText(m, "split")
	rows := m.navRows()
	if len(rows) < 3 {
		t.Fatalf("want three matches, got %d", len(rows))
	}
	for _, step := range []struct {
		key  string
		want int
	}{{"down", 1}, {"ctrl+n", 2}, {"up", 1}, {"ctrl+p", 0}} {
		press(m, step.key)
		if cursorID(m) != rows[step.want].id {
			t.Fatalf("after %s the cursor is %q, want row %d %q", step.key, cursorID(m), step.want, rows[step.want].id)
		}
	}
	has(t, m, "/split")
}

func TestRootSearchEnterRunsTheCursorRow(t *testing.T) {
	m, f := placesModel(t, false)
	f.Responses["session.new_split"] = `{"block_ids":["block:new"]}`
	openSearch(t, m)
	typeText(m, "split right")
	if !quits(press(m, "enter")) {
		t.Fatalf("enter on the split did not close the overlay: %v", m.msg)
	}
	if !hasMethod(f, "session.new_split") {
		t.Errorf("no split: calls %v", methods(f))
	}
}

func TestRootSearchEnterJumpsToPane(t *testing.T) {
	m, f := placesModel(t, false)
	openSearch(t, m)
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"app1","info":{"kind":"app"}}]}`
	typeText(m, "game")
	if !quits(press(m, "enter")) {
		t.Fatalf("enter while typing did not jump to the pane: %v", m.msg)
	}
}

func TestRootSearchRepeatRowRunsAndStays(t *testing.T) {
	m, _ := placesModel(t, false)
	openSearch(t, m)
	typeText(m, "resize")
	if quits(press(m, "enter")) {
		t.Fatal("a repeat row closed the overlay")
	}
	has(t, m, "› search", "resize down")
}

func TestRootSearchEscClearsThenGoesBack(t *testing.T) {
	m, _ := placesModel(t, false)
	openSearch(t, m)
	typeText(m, "split")
	press(m, "esc")
	has(t, m, "navigation › focus pane left", "› search")
	lacks(t, m, "█")
	press(m, "esc")
	has(t, m, "go to", "layers", "tools")
}

func TestRootSearchUsesTheRootsRead(t *testing.T) {
	m, f := placesModel(t, false)
	run(m, m.Init(), nil)
	reads := countCalls(f, "session.list")
	openSearch(t, m)
	if got := countCalls(f, "session.list"); got != reads {
		t.Errorf("the search read the servers again: %d session.list calls, was %d", got, reads)
	}
	typeText(m, "game")
	has(t, m, "game  play")
}

func countCalls(f *rex.Fake, method string) int {
	n := 0
	for _, c := range f.Calls {
		if c.Method == method {
			n++
		}
	}
	return n
}

func TestRootSearchMatchesEveryFieldOfAPane(t *testing.T) {
	m, _ := placesModel(t, true)
	openSearch(t, m)
	typeText(m, "rmt")
	has(t, m, "remote-shell  box › far › t")
	lacks(t, m, "game")
}

func TestRootSearchSwallowsTheDigitsAndHelpKeys(t *testing.T) {
	m, f := placesModel(t, false)
	openSearch(t, m)
	n := len(f.Calls)
	press(m, "esc", "1", "x", "?")
	if len(f.Calls) != n {
		t.Errorf("a search key reached Rex: %v", f.Calls[n:])
	}
	if m.help {
		t.Error("? opened the sheet from the search")
	}
}

func TestPlacesFlatListRanksPanesAndCursorGoesToBest(t *testing.T) {
	m, _ := placesModel(t, false)
	openPlaces(t, m)
	press(m, "/")
	typeText(m, "tail")
	has(t, m, "tail  two › logs")
	lacks(t, m, "two › Window", "play")
	if !strings.HasSuffix(cursorID(m), "/block:logs") {
		t.Errorf("cursor %q, want the best match", cursorID(m))
	}
}

func TestPlacesFlatListHighlightsTheMatchedHint(t *testing.T) {
	truecolor(t)
	m, _ := placesModel(t, false)
	openPlaces(t, m)
	press(m, "/")
	typeText(m, "logs")
	if want := keyStyle().Bold(true).Inherit(dimStyle()).Render("logs"); !strings.Contains(m.View(), want) {
		t.Errorf("the matched hint is not drawn in the key colour, bold:\n%q", m.View())
	}
}

func TestPlacesEmptyQueryRestoresTheTree(t *testing.T) {
	m, _ := placesModel(t, false)
	openPlaces(t, m)
	press(m, "/")
	typeText(m, "tail")
	press(m, "esc")
	has(t, m, "two", "logs · tail", "play")
	lacks(t, m, "tail  two")
}

func TestHighlightDrawsOnlyTheMatchedRunes(t *testing.T) {
	truecolor(t)
	useTheme(t, "macchiato")
	got := highlight("logs tail", []int{5, 6, 7, 8}, dimStyle())
	if ansi.Strip(got) != "logs tail" {
		t.Fatalf("text changed: %q", ansi.Strip(got))
	}
	if !strings.Contains(got, dimStyle().Render("logs ")) {
		t.Errorf("the unmatched part is not in the base style: %q", got)
	}
	if !strings.Contains(got, keyStyle().Bold(true).Inherit(dimStyle()).Render("tail")) {
		t.Errorf("the matched part is not in the key colour, bold: %q", got)
	}
}

func TestLayerFilterRanksWithinASection(t *testing.T) {
	m, _ := newModel(t, 90, 30)
	press(m, "p", "/")
	typeText(m, "pane")
	rows := m.matching([]row{{key: "a", label: "rename pane"}, {key: "b", label: "pane"}})
	var got []string
	for _, r := range rows {
		got = append(got, r.key)
	}
	if strings.Join(got, "") != "ba" {
		t.Errorf("order %v, want the whole word first", got)
	}
}

func TestRankRowsTiesKeepTheirOrder(t *testing.T) {
	rows := []navRow{{id: "1", text: "logs"}, {id: "2", text: "logs"}, {id: "3", text: "catalog"}}
	var got []string
	for _, r := range rankRows("log", rows) {
		got = append(got, r.id)
	}
	if strings.Join(got, "") != "123" {
		t.Errorf("order %v, want the two equal rows in their order, then the weaker match", got)
	}
}
