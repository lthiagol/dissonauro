package watch

import (
	"testing"
	"time"
)

var start = time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

func at(d time.Duration, state string) Event {
	return Event{Session: "s1", Block: "b1", State: state, App: "dzdemo", At: start.Add(d)}
}

func TestTrackerAlertsOncePerChange(t *testing.T) {
	tr := NewTracker(start, []string{"blocked"})
	if _, ok := tr.Observe(at(1*time.Second, "working")); ok {
		t.Errorf("working alerted")
	}
	a, ok := tr.Observe(at(2*time.Second, "blocked"))
	if !ok || a.Session != "s1" || a.Block != "b1" || a.State != "blocked" || a.App != "dzdemo" {
		t.Fatalf("blocked: alert %+v, ok %v", a, ok)
	}
	if _, ok := tr.Observe(at(3*time.Second, "blocked")); ok {
		t.Errorf("a repeat of blocked alerted again")
	}
	if _, ok := tr.Observe(at(4*time.Second, "working")); ok {
		t.Errorf("working alerted")
	}
	if _, ok := tr.Observe(at(5*time.Second, "blocked")); !ok {
		t.Errorf("blocked again after working did not alert")
	}
}

func TestTrackerIgnoresUnwatchedStates(t *testing.T) {
	tr := NewTracker(start, []string{"blocked"})
	if _, ok := tr.Observe(at(time.Second, "done")); ok {
		t.Errorf("done alerted though only blocked is watched")
	}
	tr = NewTracker(start, []string{"blocked", "done"})
	if _, ok := tr.Observe(at(time.Second, "done")); !ok {
		t.Errorf("done did not alert though it is watched")
	}
}

func TestTrackerIgnoresTransitionsBeforeStart(t *testing.T) {
	tr := NewTracker(start, []string{"blocked"})
	if _, ok := tr.Observe(at(-time.Second, "blocked")); ok {
		t.Errorf("a transition before the start alerted")
	}
	// The pane is known to be blocked now, so its next report is no change.
	if _, ok := tr.Observe(at(time.Second, "blocked")); ok {
		t.Errorf("a repeat after a pre-start transition alerted")
	}
}

func TestTrackerEventWithoutTimeIsNotOld(t *testing.T) {
	tr := NewTracker(start, []string{"blocked"})
	if _, ok := tr.Observe(Event{Session: "s1", Block: "b1", State: "blocked"}); !ok {
		t.Errorf("an event with no time was taken for an old one")
	}
}

func TestTrackerPanesAreSeparate(t *testing.T) {
	tr := NewTracker(start, []string{"blocked"})
	tr.Observe(at(time.Second, "blocked"))
	e := at(2*time.Second, "blocked")
	e.Block = "b2"
	if _, ok := tr.Observe(e); !ok {
		t.Errorf("another pane's blocked did not alert")
	}
}
