package actions

import "errors"

// Alerts switches the agent alerts watcher of the server (docs/overlay.md,
// "Agent alerts"). The watch package is the one that implements it.
type Alerts interface {
	On() bool
	Start() error
	Stop() error
}

// ToggleAlerts turns the watcher on when it is off, and off when it is on. The
// overlay stays open, so the row shows the new state.
func ToggleAlerts(c *Ctx, _ string) Outcome {
	if c.Alerts == nil {
		return fail(errors.New("agent alerts are not available here"))
	}
	if c.Alerts.On() {
		if err := c.Alerts.Stop(); err != nil {
			return fail(err)
		}
		return Outcome{Next: Stay, Info: "agent alerts off"}
	}
	if err := c.Alerts.Start(); err != nil {
		return fail(err)
	}
	return Outcome{Next: Stay, Info: "agent alerts on"}
}
