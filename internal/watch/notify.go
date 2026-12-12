package watch

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/lthiagol/dissonauro/internal/actions"
	"github.com/lthiagol/dissonauro/internal/rex"
	"github.com/lthiagol/dissonauro/internal/view"
)

// FloatLabel names the alert float, found again by its label.
const FloatLabel = "dz:alert"

// AlertBounds is where the alert float opens: a small float at the bottom
// right of the window, not taking the keyboard (the user taps it or goes to it).
var AlertBounds = []float64{0.56, 0.84, 0.42, 0.12}

// Notifier shows an alert: it queues it for the alert float, marks the pane's
// tab unread in the app, and opens the float when the session has none.
type Notifier struct {
	// Client acts on a session.
	Client func(session string) rex.Client
	// Dir is the state dir, where the queues are.
	Dir string
	// Exe is the dissonauro binary the float runs.
	Exe string
	// Env is the float's environment, such as REX_SERVER when it is set.
	Env map[string]string
	// Theme and Icons are the look the float draws with (LookArgs).
	Theme, Icons string
	// Log gets one line for each step that fails: the watcher's screen.
	Log io.Writer
}

// Clients is the Notifier's Client: each call goes to the session's server,
// gives up after rex.CallTimeout and ends when ctx is done (a SIGTERM to the
// watcher). A server that stops answering cannot hold the watcher up.
func Clients(ctx context.Context) func(session string) rex.Client {
	return func(session string) rex.Client {
		return &rex.CLI{Session: session, Timeout: rex.CallTimeout, Ctx: ctx}
	}
}

// Notify shows one alert. A step that fails is logged, and the others still
// run: the queue is what the float shows, so it goes first.
func (n *Notifier) Notify(a Alert) {
	c := n.Client(a.Session)
	title := n.title(c, a)
	if err := Push(n.Dir, a.Session, Queued{Block: a.Block, State: a.State, Title: title, Time: time.Now()}); err != nil {
		n.logf("could not queue the alert for %s: %v", title, err)
	}
	n.unread(c, a)
	if err := n.float(c, a); err != nil {
		n.logf("could not open the alert float: %v", err)
	}
}

// title is the pane's title, else its app, else a plain word.
func (n *Notifier) title(c rex.Client, a Alert) string {
	var r struct {
		Title string `json:"title"`
	}
	raw, err := c.Call("block.method", map[string]any{"block_id": a.Block, "method": "title"})
	if err == nil && json.Unmarshal(raw, &r) == nil && r.Title != "" {
		return r.Title
	}
	if a.App != "" {
		return a.App
	}
	return "an agent"
}

// unread marks the pane's tab unread in the app that shows the session. With
// no app there is nothing to mark, and that is not an error.
func (n *Notifier) unread(c rex.Client, a Alert) {
	id, err := appClient(c, a.Session)
	if err != nil {
		n.logf("could not find the app: %v", err)
		return
	}
	if id == "" {
		return
	}
	if err := c.Do(id, "client.tab.unread", map[string]string{"block_id": a.Block}); err != nil {
		n.logf("could not mark the tab unread: %v", err)
	}
}

// float opens the alert float in the session's active window, unless one is
// already open in the session: it shows the queue then.
func (n *Notifier) float(c rex.Client, a Alert) error {
	raw, err := c.Call("session.view", nil)
	if err != nil {
		return err
	}
	v, err := view.Parse(raw)
	if err != nil {
		return err
	}
	for _, w := range v.Windows {
		for _, l := range w.Layers {
			if l.Kind != "tiled" && hasLabel(l, FloatLabel) {
				return nil
			}
		}
	}
	command := append([]string{n.Exe, "alert", "--state-dir", n.Dir, "--session", a.Session}, LookArgs(n.Theme, n.Icons)...)
	options := map[string]any{"command": command}
	if len(n.Env) > 0 {
		options["env"] = n.Env
	}
	layout := map[string]any{"block": map[string]any{
		"flavor":  actions.ShellFlavor,
		"label":   FloatLabel,
		"options": options,
	}}
	_, err = c.Call("session.new_layer", map[string]any{
		"session_id": a.Session,
		"bounds":     AlertBounds,
		"focus":      false,
		"layout":     layout,
	})
	return err
}

func hasLabel(l view.Layer, label string) bool {
	for _, b := range l.Blocks {
		if b.Label == label {
			return true
		}
	}
	return false
}

// appClient is the first app attached to session; "" when none is.
func appClient(c rex.Client, session string) (string, error) {
	raw, err := c.Call("session.list_clients", map[string]any{"session_id": session})
	if err != nil {
		return "", err
	}
	var r struct {
		Clients []struct {
			ClientID string `json:"client_id"`
			Info     struct {
				Kind string `json:"kind"`
			} `json:"info"`
		} `json:"clients"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return "", fmt.Errorf("session.list_clients: %v", err)
	}
	for _, cl := range r.Clients {
		if cl.Info.Kind == "app" {
			return cl.ClientID, nil
		}
	}
	return "", nil
}

func (n *Notifier) logf(format string, args ...any) {
	fmt.Fprintf(n.Log, "dissonauro watch: "+format+"\n", args...)
}
