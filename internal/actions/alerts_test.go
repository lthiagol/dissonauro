package actions

import (
	"errors"
	"testing"
)

// fakeAlerts is a watcher that is on or off, and records what it was asked.
type fakeAlerts struct {
	on         bool
	started    int
	stopped    int
	startError error
}

func (a *fakeAlerts) On() bool { return a.on }

func (a *fakeAlerts) Start() error {
	a.started++
	if a.startError != nil {
		return a.startError
	}
	a.on = true
	return nil
}

func (a *fakeAlerts) Stop() error {
	a.stopped++
	a.on = false
	return nil
}

func TestToggleAlertsStartsWhenOff(t *testing.T) {
	a := &fakeAlerts{}
	c := &Ctx{Alerts: a}
	o := ToggleAlerts(c, "")
	if a.started != 1 || a.stopped != 0 || o.Err != nil || o.Next != Stay || o.Info != "agent alerts on" {
		t.Errorf("started %d stopped %d outcome %+v", a.started, a.stopped, o)
	}
}

func TestToggleAlertsStopsWhenOn(t *testing.T) {
	a := &fakeAlerts{on: true}
	c := &Ctx{Alerts: a}
	o := ToggleAlerts(c, "")
	if a.stopped != 1 || a.started != 0 || o.Err != nil || o.Next != Stay || o.Info != "agent alerts off" {
		t.Errorf("started %d stopped %d outcome %+v", a.started, a.stopped, o)
	}
}

func TestToggleAlertsShowsAFailedStart(t *testing.T) {
	a := &fakeAlerts{startError: errors.New("no room")}
	o := ToggleAlerts(&Ctx{Alerts: a}, "")
	if o.Err == nil || o.Err.Error() != "no room" || o.Next != Stay {
		t.Errorf("outcome %+v, want the start error and the overlay open", o)
	}
}

func TestToggleAlertsWithoutAWatcher(t *testing.T) {
	if o := ToggleAlerts(&Ctx{}, ""); o.Err == nil {
		t.Errorf("no watcher and no error")
	}
}
