package watch

import "time"

// Alert is one pane's transition into a watched state. App is the agent's
// app, the name the alert falls back to.
type Alert struct {
	Session, Block, State, App string
}

// Tracker remembers each pane's last state and says which changes alert: a
// change into a watched state, once per change, and none for a transition
// older than the watcher's start.
type Tracker struct {
	start time.Time
	on    map[string]bool
	last  map[string]string
}

// NewTracker watches the states in on, for transitions from start on.
func NewTracker(start time.Time, on []string) *Tracker {
	t := &Tracker{start: start, on: map[string]bool{}, last: map[string]string{}}
	for _, s := range on {
		t.on[s] = true
	}
	return t
}

// Observe takes one event and returns the alert it makes, if any. An event
// that repeats the pane's last state is no change; a transition older than
// the start is remembered but does not alert.
func (t *Tracker) Observe(e Event) (Alert, bool) {
	prev, seen := t.last[e.Block]
	if seen && prev == e.State {
		return Alert{}, false
	}
	t.last[e.Block] = e.State
	if !e.At.IsZero() && e.At.Before(t.start) {
		return Alert{}, false
	}
	if !t.on[e.State] {
		return Alert{}, false
	}
	return Alert{Session: e.Session, Block: e.Block, State: e.State, App: e.App}, true
}
