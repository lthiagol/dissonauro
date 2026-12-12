package actions

import (
	"encoding/json"
	"fmt"

	"github.com/lthiagol/dissonauro/internal/rex"
)

// Place is where a navigatr jumps: pane Block in Session on Server (the -S
// value, "" for this server; ServerLabel is its name for messages).
type Place struct {
	Server, ServerLabel string
	Session, Block      string
}

// Jump goes to p (docs/navigatrs.md, "Jumping"): focus the pane on its
// server, have the user's app show its session, and close. The remote app is
// looked up before anything changes, so a device not connected to p's server
// leaves everything as it was.
func Jump(p Place) Func {
	return func(c *Ctx, _ string) Outcome {
		from, on, err := c.leaving()
		if err != nil {
			return fail(err)
		}
		return c.arrive(c.jump(p), on, from, p.place(), nil)
	}
}

// jump is Jump without the history.
func (c *Ctx) jump(p Place) Outcome {
	if p.Server != "" {
		return c.jumpRemote(p)
	}
	v, err := c.view()
	if err != nil {
		return fail(err)
	}
	if err := c.focusAt(p); err != nil {
		return fail(err)
	}
	if p.Session != v.SessionID {
		return c.appDo("session.select", map[string]string{"session_id": p.Session})
	}
	// The app already shows this session. A pane in the target's window
	// becomes the target, focused on close; another window hid ours.
	if w, _ := v.Locate(c.Target); w != nil {
		for _, l := range w.Layers {
			if l.Has(p.Block) {
				return Outcome{Next: Close, Target: p.Block}
			}
		}
	}
	return Outcome{Next: CloseOnly}
}

// jumpRemote jumps to a pane on another server, through the app client there
// that has the same label as the user's device.
func (c *Ctx) jumpRemote(p Place) Outcome {
	d, err := c.device()
	if err != nil {
		return fail(err)
	}
	host := c.Client.At(p.Server, "")
	id, err := remoteApp(host, d.label, p.ServerLabel)
	if err != nil {
		return fail(err)
	}
	if err := c.focusAt(p); err != nil {
		return fail(err)
	}
	if err := host.Do(id, "session.select", map[string]string{"session_id": p.Session}); err != nil {
		return fail(err)
	}
	return Outcome{Next: CloseOnly}
}

// focusAt focuses p's block on its server, which makes its window active.
func (c *Ctx) focusAt(p Place) error {
	_, err := c.Client.At(p.Server, p.Session).Call("session.focus_block", map[string]any{"block_id": p.Block})
	return err
}

// remoteApp is the connected app client on host labelled label. A device
// without a label cannot be told apart from others, so it never matches.
func remoteApp(host rex.Client, label, hostLabel string) (string, error) {
	raw, err := host.Call("client.list", nil)
	if err != nil {
		return "", err
	}
	var r struct {
		Clients []appInfo `json:"clients"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return "", fmt.Errorf("client.list: %v", err)
	}
	for _, cl := range r.Clients {
		if label != "" && cl.Info.Kind == "app" && cl.Info.Label == label && cl.ConnectionState == "connected" {
			return cl.ClientID, nil
		}
	}
	return "", notConnected(label, hostLabel)
}

// notConnected is the message for a device the other server does not see.
func notConnected(label, host string) error {
	if label == "" {
		label = "this app"
	}
	return fmt.Errorf("%s is not connected to %s: connect it in the app", label, host)
}
