package alert

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/lthiagol/dissonauro/internal/actions"
	"github.com/lthiagol/dissonauro/internal/icons"
	"github.com/lthiagol/dissonauro/internal/rex"
	"github.com/lthiagol/dissonauro/internal/theme"
	"github.com/lthiagol/dissonauro/internal/watch"
)

const (
	self    = "block:alert"
	session = "session:s1"
	// The alert float and the pane it goes to share one window.
	sameWindow = `{"session_id":"session:s1","windows":[
 {"window_id":"w1","layers":[{"kind":"tiled","blocks":[{"block_id":"block:alert"},{"block_id":"b1"}]}]}]}`
)

// newModel is the float over a session with the given alerts queued.
func newModel(t *testing.T, queued ...string) (*Model, *rex.Fake, string) {
	t.Helper()
	dir := t.TempDir()
	for _, b := range queued {
		if err := watch.Push(dir, session, watch.Queued{Block: b, State: "blocked", Title: "build " + b, Time: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	f := rex.NewFake()
	f.Responses["session.view"] = sameWindow
	ctx := &actions.Ctx{Client: f, Target: self, Self: self}
	m, err := New(ctx, dir, session)
	if err != nil {
		t.Fatal(err)
	}
	return m, f, dir
}

func press(m *Model, key tea.KeyMsg) tea.Cmd {
	_, cmd := m.Update(key)
	return cmd
}

func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestEnterGoesToTheOldestAlertAndTakesIt(t *testing.T) {
	m, f, dir := newModel(t, "b1", "b2")
	press(m, tea.KeyMsg{Type: tea.KeyEnter})
	focused := false
	for _, c := range f.Calls {
		if c.Method == "session.focus_block" && c.Args["block_id"] == "b1" {
			focused = true
		}
	}
	if !focused {
		t.Errorf("enter did not focus the oldest alert's pane: %+v", f.Calls)
	}
	q, _ := watch.Queue(dir, session)
	if len(q) != 1 || q[0].Block != "b2" {
		t.Errorf("queue after enter %+v, want only b2", q)
	}
}

// With alerts still waiting, enter jumps and the float stays open on the next
// one; the float does not focus itself back.
func TestEnterStaysOpenOnTheNextAlert(t *testing.T) {
	m, f, _ := newModel(t, "b1", "b2")
	if cmd := press(m, tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil {
		t.Errorf("enter with an alert waiting closed the float")
	}
	if !strings.Contains(m.Line(), "build b2 is blocked") {
		t.Errorf("line %q, want the next alert", m.Line())
	}
	for _, c := range f.Calls {
		if c.Method == "session.focus_block" && c.Args["block_id"] == self {
			t.Errorf("the float focused itself: %+v", f.Calls)
		}
	}
}

// The last alert: enter goes to it and the float closes.
func TestEnterClosesWhenTheLastAlertGoes(t *testing.T) {
	m, _, dir := newModel(t, "b1")
	if !quits(press(m, tea.KeyMsg{Type: tea.KeyEnter})) {
		t.Fatalf("enter with the last alert did not close the float")
	}
	if q, _ := watch.Queue(dir, session); len(q) != 0 {
		t.Errorf("queue %+v after the last alert, want none", q)
	}
}

func TestEnterStaysOpenWhenTheJumpFails(t *testing.T) {
	m, f, dir := newModel(t, "b1")
	f.Errors["session.view"] = errors.New("boom")
	if cmd := press(m, tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil {
		t.Errorf("a failed jump closed the float")
	}
	if !strings.Contains(m.View(), "boom") {
		t.Errorf("view %q does not say why", m.View())
	}
	if q, _ := watch.Queue(dir, session); len(q) != 1 {
		t.Errorf("queue %+v after a failed jump, want the alert kept", q)
	}
}

func TestEscDismissesTheSessionsAlerts(t *testing.T) {
	m, _, dir := newModel(t, "b1", "b2")
	if !quits(press(m, tea.KeyMsg{Type: tea.KeyEsc})) {
		t.Fatalf("esc did not close the float")
	}
	if q, _ := watch.Queue(dir, session); len(q) != 0 {
		t.Errorf("queue after esc %+v, want none", q)
	}
}

func TestCtrlCClosesAndKeepsTheQueue(t *testing.T) {
	m, _, dir := newModel(t, "b1")
	if !quits(press(m, tea.KeyMsg{Type: tea.KeyCtrlC})) {
		t.Fatalf("ctrl+c did not close the float")
	}
	if q, _ := watch.Queue(dir, session); len(q) != 1 {
		t.Errorf("queue after ctrl+c %+v, want it kept", q)
	}
}

func TestLineNamesThePaneAndCountsTheRest(t *testing.T) {
	m, _, _ := newModel(t, "b1", "b2", "b3")
	line := m.Line()
	for _, want := range []string{"build b1 is blocked (+2)", "enter go", "esc dismiss"} {
		if !strings.Contains(line, want) {
			t.Errorf("line %q lacks %q", line, want)
		}
	}
	m, _, _ = newModel(t)
	if !strings.Contains(m.Line(), "no alerts") {
		t.Errorf("empty line %q", m.Line())
	}
}

func TestTickPicksUpAlertsThatCome_later(t *testing.T) {
	m, _, dir := newModel(t)
	watch.Push(dir, session, watch.Queued{Block: "b9", State: "blocked", Title: "late"})
	m.Update(tick(time.Now()))
	if !strings.Contains(m.Line(), "late is blocked") {
		t.Errorf("line %q after a new alert", m.Line())
	}
}

func TestEnterWithNothingQueuedCloses(t *testing.T) {
	m, _, _ := newModel(t)
	if !quits(press(m, tea.KeyMsg{Type: tea.KeyEnter})) {
		t.Errorf("enter with no alerts did not close")
	}
}

// The float draws with the icon set and the palette it was started with: the
// state's symbol comes from that set, and with a palette that has a base
// colour the view is painted with it, as the overlay is.
func TestTheFloatDrawsWithTheLookItWasGiven(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() {
		lipgloss.SetColorProfile(prev)
		icons.Use("nerd")
		theme.Use("macchiato")
	})
	m, _, _ := newModel(t, "b1")

	if err := icons.Use("nerd"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.Line(), icons.State("blocked")) || icons.State("blocked") == "◉" {
		t.Errorf("nerd line %q, want the nerd blocked symbol", m.Line())
	}
	if err := icons.Use("plain"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.Line(), "◉") {
		t.Errorf("plain line %q, want ◉", m.Line())
	}

	if err := theme.Use("macchiato"); err != nil {
		t.Fatal(err)
	}
	pre := strings.TrimSuffix(theme.Macchiato.Paint(""), "\x1b[0m")
	if pre == "" {
		t.Fatal("macchiato paints nothing: the test cannot tell")
	}
	if !strings.HasPrefix(m.View(), pre) {
		t.Errorf("macchiato view is not painted with its base colour")
	}
	if err := theme.Use("terminal"); err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(m.View(), pre) {
		t.Errorf("terminal view is painted with macchiato's base colour")
	}
}
