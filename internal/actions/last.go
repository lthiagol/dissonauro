package actions

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/lthiagol/dissonauro/internal/history"
	"github.com/lthiagol/dissonauro/internal/view"
)

// The last place (docs/overlay.md, "Last place"): the moves the overlay makes
// are recorded in Ctx.StateDir, and tab goes back to the place the last one
// left. Nothing is recorded, and nothing extra is read, when StateDir is
// empty.

// errGone is what tab says when the place it goes back to has closed.
var errGone = errors.New("previous place is gone")

// place is the history entry for p.
func (p Place) place() history.Place {
	if p.Server == "" {
		return history.Place{Server: history.LocalLabel, Session: p.Session, Block: p.Block}
	}
	return history.Place{Server: p.ServerLabel, Endpoint: p.Server, Session: p.Session, Block: p.Block}
}

// leaving reads the target's place before a move. on is false, and nothing
// is read, when history is off.
func (c *Ctx) leaving() (from history.Place, on bool, err error) {
	if c.StateDir == "" {
		return history.Place{}, false, nil
	}
	v, err := c.view()
	if err != nil {
		return history.Place{}, false, err
	}
	return history.Place{Server: history.LocalLabel, Session: v.SessionID, Block: c.Target}, true, nil
}

// arrive records the move that o reports, from the place left to to, when
// history is on and the move succeeded. A failed read of to (readErr) records
// nothing, and the move closes as o says: the move happened, and history is
// secondary to it. A failed write only turns history off for the rest of the
// run: the move closes as o says, and the startup check has already shown the
// dir cannot be written. A move to the place already shown is not recorded, or
// it would erase the real previous place.
func (c *Ctx) arrive(o Outcome, on bool, from, to history.Place, readErr error) Outcome {
	if !on || o.Err != nil || readErr != nil {
		return o
	}
	if samePlace(from, to) {
		return o
	}
	if err := history.Record(c.StateDir, from, to); err != nil {
		c.StateDir = ""
	}
	return o
}

// samePlace is whether a and b are the same pane on the same server.
func samePlace(a, b history.Place) bool {
	return a.Server == b.Server && a.Endpoint == b.Endpoint && a.Session == b.Session && a.Block == b.Block
}

// activePlace is the pane that the active window of session had focused: the
// place a switch to that session or window arrives at.
func (c *Ctx) activePlace(session string) (history.Place, error) {
	raw, err := c.Client.At("", session).Call("session.view", nil)
	if err != nil {
		return history.Place{}, err
	}
	v, err := view.Parse(raw)
	if err != nil {
		return history.Place{}, err
	}
	for _, w := range v.Windows {
		if w.WindowID == v.ActiveWindowID {
			return history.Place{Server: history.LocalLabel, Session: session, Block: w.FocusedBlockID}, nil
		}
	}
	return history.Place{}, errors.New("session.view: no active window")
}

// shown records a switch to session s, which the app has just shown: the
// place it arrives at is what s's active window had focused.
func (c *Ctx) shown(o Outcome, on bool, from history.Place, s string) Outcome {
	if !on || o.Err != nil {
		return o
	}
	to, err := c.activePlace(s)
	return c.arrive(o, on, from, to, err)
}

// switchTab makes another window of the target's session active, and records
// the move to the pane that window had focused.
func (c *Ctx) switchTab(method string, args map[string]any) Outcome {
	from, on, err := c.leaving()
	if err != nil {
		return fail(err)
	}
	if err := c.call(method, args, nil); err != nil {
		return fail(err)
	}
	o := Outcome{Next: CloseOnly}
	if !on {
		return o
	}
	to, err := c.activePlace(from.Session)
	return c.arrive(o, on, from, to, err)
}

// Back goes to the place tab goes back to: the first of the last two. The
// jump is a Jump, so it is recorded too, and a second tab goes forward again.
func Back(c *Ctx, _ string) Outcome {
	if c.StateDir == "" {
		return fail(errors.New("no previous place"))
	}
	prev, ok, err := history.Previous(c.StateDir)
	if err != nil {
		return fail(err)
	}
	if !ok {
		return fail(errors.New("no previous place"))
	}
	if err := c.placeExists(prev); err != nil {
		return fail(err)
	}
	return Jump(Place{Server: prev.Endpoint, ServerLabel: prev.Server, Session: prev.Session, Block: prev.Block})(c, "")
}

// placeExists is nil when p's session is still on its server and p's pane is
// still in it; errGone when either has closed. A server that does not answer
// is its own error.
func (c *Ctx) placeExists(p history.Place) error {
	var r struct {
		Sessions []struct {
			SessionID string `json:"session_id"`
		} `json:"sessions"`
	}
	raw, err := c.Client.At(p.Endpoint, "").Call("session.list", nil)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return fmt.Errorf("session.list: %v", err)
	}
	found := false
	for _, s := range r.Sessions {
		found = found || s.SessionID == p.Session
	}
	if !found {
		return errGone
	}
	raw, err = c.Client.At(p.Endpoint, p.Session).Call("session.view", nil)
	if err != nil {
		return err
	}
	v, err := view.Parse(raw)
	if err != nil {
		return err
	}
	if w, _ := v.Locate(p.Block); w == nil {
		return errGone
	}
	return nil
}
