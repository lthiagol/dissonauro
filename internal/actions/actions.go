// Package actions holds one func per row of docs/overlay.md's table. Each
// runs over a rex.Client and says what the overlay does next.
package actions

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/lthiagol/dissonauro/internal/history"
	"github.com/lthiagol/dissonauro/internal/rex"
	"github.com/lthiagol/dissonauro/internal/update"
	"github.com/lthiagol/dissonauro/internal/view"
)

// ShellFlavor is the block flavor of a terminal running a shell or a command.
const ShellFlavor = "com.superlogical.terminal.shell"

// Next is what the overlay does after an action.
type Next int

const (
	// Stay keeps the overlay open (repeat actions, and every failure).
	Stay Next = iota
	// Close focuses the target, then exits.
	Close
	// CloseOnly exits without focusing the target: the action moved the user
	// elsewhere (another tab, session or float) or the target is gone.
	CloseOnly
)

// Outcome is what an action reports back to the UI.
type Outcome struct {
	Next Next
	// Target is the new target when the action changed it, else empty.
	Target string
	// Info is a note for the message line when the action succeeds and the
	// overlay stays open; it is not an error.
	Info string
	Err  error
}

// Ctx is what every action works on.
type Ctx struct {
	Client rex.Client
	// Target is the block the overlay acts on.
	Target string
	// Self is the overlay's own block ($REX_BLOCK).
	Self string
	// StateDir holds the last-place history (last.go); empty keeps none.
	StateDir string
	// LayoutsFile is the layouts file (layouts.go); empty means none.
	LayoutsFile string
	// Alerts is the agent alerts watcher of this server (alerts.go); nil when
	// the overlay has none.
	Alerts Alerts
}

// Func is an action. input is what the user typed when the item asks for it.
type Func func(c *Ctx, input string) Outcome

func fail(err error) Outcome { return Outcome{Next: Stay, Err: err} }

// call runs a method and decodes its result into out (when not nil).
func (c *Ctx) call(method string, args any, out any) error {
	raw, err := c.Client.Call(method, args)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s: %v", method, err)
	}
	return nil
}

// view fetches session.view fresh: repeat actions change the layout between
// key presses, so a view from when the overlay opened would be stale.
func (c *Ctx) view() (*view.View, error) {
	raw, err := c.Client.Call("session.view", nil)
	if err != nil {
		return nil, err
	}
	return view.Parse(raw)
}

// targetWindow fetches the view and finds the target's window and layer.
func (c *Ctx) targetWindow() (*view.View, *view.Window, *view.Layer, error) {
	v, err := c.view()
	if err != nil {
		return nil, nil, nil, err
	}
	w, l := v.Locate(c.Target)
	if w == nil {
		return nil, nil, nil, errors.New("the target pane is gone")
	}
	return v, w, l, nil
}

// Cwd is the target's working directory: the foreground process's, else the
// shell's, else empty. A failed lookup only means no cwd: the new shell then
// starts in Rex's default directory, which is no reason to refuse the action.
// The error is deliberately not shown (docs/overlay.md, "The target's cwd").
func (c *Ctx) Cwd() string {
	p, err := c.processOf(c.Target)
	if err != nil {
		return ""
	}
	return p.cwd()
}

// procInfo is block.method process's answer: the foreground program of a
// block, and its shell (the child).
type procInfo struct {
	Foreground *program `json:"foreground"`
	Child      *program `json:"child"`
}

type program struct {
	Argv0 string `json:"argv0"`
	Cwd   string `json:"cwd"`
}

func (c *Ctx) processOf(block string) (procInfo, error) {
	var p procInfo
	err := c.call("block.method", map[string]any{"block_id": block, "method": "process"}, &p)
	return p, err
}

func (p procInfo) cwd() string {
	if p.Foreground != nil && p.Foreground.Cwd != "" {
		return p.Foreground.Cwd
	}
	if p.Child != nil {
		return p.Child.Cwd
	}
	return ""
}

// shellLayout is a layout of one terminal block in cwd, running argv if any.
func shellLayout(label string, argv []string, cwd string) map[string]any {
	block := map[string]any{"flavor": ShellFlavor}
	if label != "" {
		block["label"] = label
	}
	opts := map[string]any{}
	if len(argv) > 0 {
		opts["command"] = argv
	}
	if cwd != "" {
		opts["cwd"] = cwd
	}
	if len(opts) > 0 {
		block["options"] = opts
	}
	return map[string]any{"block": block}
}

// newSplit splits the target and returns the new block.
func (c *Ctx) newSplit(direction string, argv []string) (string, error) {
	var r struct {
		BlockIDs []string `json:"block_ids"`
	}
	err := c.call("session.new_split", map[string]any{
		"anchor_id": c.Target,
		"direction": direction,
		"side":      "after",
		"layout":    shellLayout("", argv, c.Cwd()),
	}, &r)
	if err != nil {
		return "", err
	}
	if len(r.BlockIDs) == 0 {
		return "", errors.New("session.new_split: no block created")
	}
	return r.BlockIDs[0], nil
}

// appClient is the first app attached to the target's session: only an app
// can change which session it shows.
func (c *Ctx) appClient() (string, error) {
	d, err := c.device()
	return d.id, err
}

// appInfo is a client as session.list_clients and client.list give it.
type appInfo struct {
	ClientID string `json:"client_id"`
	Info     struct {
		Kind  string `json:"kind"`
		Label string `json:"label"`
	} `json:"info"`
	ConnectionState string `json:"connection_state"`
}

// device is the app the user is on: the first app attached to the target's
// session. label is its info.label, the name it has on every server.
type device struct{ id, label string }

func (c *Ctx) device() (device, error) {
	var r struct {
		Clients []appInfo `json:"clients"`
	}
	if err := c.call("session.list_clients", map[string]any{}, &r); err != nil {
		return device{}, err
	}
	for _, cl := range r.Clients {
		if cl.Info.Kind == "app" {
			return device{cl.ClientID, cl.Info.Label}, nil
		}
	}
	return device{}, errors.New("no Rex app shows this session, so it cannot switch sessions")
}

// appDo runs an app action (session switching) and closes, or stays with the
// CLI's error (Remote Control off, for one).
func (c *Ctx) appDo(action string, args map[string]string) Outcome {
	id, err := c.appClient()
	if err != nil {
		return fail(err)
	}
	if err := c.Client.Do(id, action, args); err != nil {
		return fail(err)
	}
	return Outcome{Next: CloseOnly}
}

// simple runs one method and then does next.
func (c *Ctx) simple(next Next, method string, args map[string]any) Outcome {
	if err := c.call(method, args, nil); err != nil {
		return fail(err)
	}
	return Outcome{Next: next}
}

// ---- navigation ----

// Focus moves the target to its neighbour in d, shows it focused, and gives
// the keyboard back to the overlay.
func Focus(d view.Direction) Func {
	return func(c *Ctx, _ string) Outcome {
		from, on, err := c.leaving()
		if err != nil {
			return fail(err)
		}
		n, err := c.neighbour(d)
		if err != nil {
			return fail(err)
		}
		if err := c.call("session.focus_block", map[string]any{"block_id": n}, nil); err != nil {
			return fail(err)
		}
		o := Outcome{Next: Stay, Target: n}
		if err := c.call("session.focus_block", map[string]any{"block_id": c.Self}, nil); err != nil {
			o.Err = err
		}
		return c.arrive(o, on, from, history.Place{Server: history.LocalLabel, Session: from.Session, Block: n}, nil)
	}
}

// Swap swaps the target with its neighbour in d; the target stays the same
// block, now in the neighbour's place.
func Swap(d view.Direction) Func {
	return func(c *Ctx, _ string) Outcome {
		n, err := c.neighbour(d)
		if err != nil {
			return fail(err)
		}
		return c.simple(Stay, "session.swap_blocks", map[string]any{"block_id": c.Target, "other_block_id": n})
	}
}

func (c *Ctx) neighbour(d view.Direction) (string, error) {
	_, w, _, err := c.targetWindow()
	if err != nil {
		return "", err
	}
	tiled := w.Tiled()
	if tiled == nil || !tiled.Has(c.Target) {
		return "", errors.New("the target pane is not in the tab's layout")
	}
	n, ok := tiled.Neighbour(c.Target, d)
	if !ok {
		return "", fmt.Errorf("no pane %s", where(d))
	}
	return n, nil
}

func where(d view.Direction) string {
	switch d {
	case view.Left:
		return "to the left"
	case view.Right:
		return "to the right"
	case view.Up:
		return "above"
	}
	return "below"
}

// Switching tab or session hides the overlay's tab, so these close without
// refocusing the target (that would switch back).

func PreviousTab(c *Ctx, _ string) Outcome {
	return c.switchTab("session.focus_previous_window", map[string]any{})
}

func NextTab(c *Ctx, _ string) Outcome {
	return c.switchTab("session.focus_next_window", map[string]any{})
}

func PreviousSession(c *Ctx, _ string) Outcome { return c.appDo("session.previous", nil) }

func NextSession(c *Ctx, _ string) Outcome { return c.appDo("session.next", nil) }

// NewSessionOnHost has the app open its host picker; the app creates the
// session on the host chosen there and shows it, so the overlay goes.
func NewSessionOnHost(c *Ctx, _ string) Outcome {
	return c.appDo("session.new.on_host", nil)
}

// CollapseOtherSessions folds the other sessions in the app's sidebar and
// keeps the target's open. The shown session does not change, so the target
// gets focus back on close.
func CollapseOtherSessions(c *Ctx, _ string) Outcome {
	v, err := c.view()
	if err != nil {
		return fail(err)
	}
	o := c.appDo("session.collapse_others", map[string]string{"session_id": v.SessionID})
	if o.Err == nil {
		o.Next = Close
	}
	return o
}

// ---- panes ----

// SplitRight and SplitDown open a shell in the target's cwd beside it; the
// new pane becomes the target, so it has focus when the overlay closes.
func SplitRight(c *Ctx, _ string) Outcome { return split(c, "horizontal") }

func SplitDown(c *Ctx, _ string) Outcome { return split(c, "vertical") }

func split(c *Ctx, direction string) Outcome {
	b, err := c.newSplit(direction, nil)
	if err != nil {
		return fail(err)
	}
	return Outcome{Next: Close, Target: b}
}

// ClosePane closes the target; Rex then focuses what was used before.
func ClosePane(c *Ctx, _ string) Outcome {
	return c.simple(CloseOnly, "block.close", map[string]any{"block_id": c.Target})
}

func Zoom(c *Ctx, _ string) Outcome {
	return c.simple(Close, "session.zoom_block", map[string]any{"block_id": c.Target})
}

func RenamePane(c *Ctx, name string) Outcome {
	return c.simple(Close, "session.set_block_label", map[string]any{"block_id": c.Target, "label": name})
}

func ClearPane(c *Ctx, _ string) Outcome {
	return c.simple(Close, "block.method", map[string]any{"block_id": c.Target, "method": "clear"})
}

// PassThrough types a literal ctrl+a (0x01) into the target and closes with
// the target focused: the leader pressed twice reaches the shell (start of
// line) or a nested tmux (docs/overlay.md, "Leader").
func PassThrough(c *Ctx, _ string) Outcome {
	return c.simple(Close, "block.method", map[string]any{"block_id": c.Target, "method": "write", "args": map[string]any{"data": "\x01"}})
}

// FloatPane moves the target into its own float, where new floats go; it
// keeps focus on close. The API needs the float's bounds.
func FloatPane(c *Ctx, _ string) Outcome {
	return c.simple(Close, "session.float_block", map[string]any{"block_id": c.Target, "bounds": FloatBounds})
}

// MoveToNewTab moves the target into a window of its own. The window needs a
// block to start with, so a shell is made, the target is moved beside it and
// the shell closes. The new window becomes active, which hides the overlay.
func MoveToNewTab(c *Ctx, _ string) Outcome {
	if _, _, _, err := c.targetWindow(); err != nil {
		return fail(err)
	}
	var r struct {
		WindowID string   `json:"window_id"`
		BlockIDs []string `json:"block_ids"`
	}
	if err := c.call("session.new_window", map[string]any{"layout": shellLayout("", nil, c.Cwd())}, &r); err != nil {
		return fail(err)
	}
	if len(r.BlockIDs) == 0 {
		return fail(errors.New("session.new_window: no block created"))
	}
	shell := r.BlockIDs[0]
	if err := c.call("session.move_block", map[string]any{
		"block_id": c.Target, "anchor_block_id": shell, "direction": "horizontal", "side": "after",
	}, nil); err != nil {
		// Do not leave an empty tab behind a failed move.
		_ = c.call("session.close_window", map[string]any{"window_id": r.WindowID}, nil)
		return fail(err)
	}
	if err := c.call("block.close", map[string]any{"block_id": shell}, nil); err != nil {
		return fail(err)
	}
	return Outcome{Next: CloseOnly}
}

// sizeEps is how close two pane areas must be to count as the same size.
const sizeEps = 1e-6

// largestPanes are the panes of a tiled layer with the most area, in layout
// order; empty for no layer.
func largestPanes(t *view.Layer) []*view.Node {
	if t == nil {
		return nil
	}
	leaves := t.Layout.Leaves()
	most := 0.0
	for _, n := range leaves {
		most = math.Max(most, n.Rect[2]*n.Rect[3])
	}
	var big []*view.Node
	for _, n := range leaves {
		if n.Rect[2]*n.Rect[3] >= most-sizeEps {
			big = append(big, n)
		}
	}
	return big
}

// SwapLargest swaps the target with the largest tiled pane. A target that is
// one of the largest (equal sizes count) stays where it is.
func SwapLargest(c *Ctx, _ string) Outcome {
	_, w, _, err := c.targetWindow()
	if err != nil {
		return fail(err)
	}
	tiled := w.Tiled()
	if tiled == nil || !tiled.Has(c.Target) {
		return fail(errors.New("the target pane is not in the tab's layout"))
	}
	big := largestPanes(tiled)
	if len(big) == 0 {
		return fail(errors.New("the tab's layout is empty"))
	}
	for _, n := range big {
		if n.BlockID == c.Target {
			return Outcome{Next: Close}
		}
	}
	return c.simple(Close, "session.swap_blocks", map[string]any{"block_id": c.Target, "other_block_id": big[0].BlockID})
}

// Unfloat moves the target's float back into the tab's layout, beside the
// largest tiled pane; the target keeps focus on close.
func Unfloat(c *Ctx, _ string) Outcome {
	w, _, err := c.floatOf()
	if err != nil {
		return fail(err)
	}
	big := largestPanes(w.Tiled())
	if len(big) == 0 {
		return fail(errors.New("the tab has no tiled pane to join"))
	}
	return c.simple(Close, "session.move_block", map[string]any{
		"block_id": c.Target, "anchor_block_id": big[0].BlockID, "direction": "horizontal", "side": "after",
	})
}

// Resize moves the border of the innermost split around the target along d's
// axis by 0.05: l and j raise the ratio (grow the left/top side), h and k
// lower it, the way tmux moves a border.
func Resize(d view.Direction) Func {
	return func(c *Ctx, _ string) Outcome {
		_, w, _, err := c.targetWindow()
		if err != nil {
			return fail(err)
		}
		tiled := w.Tiled()
		if tiled == nil || !tiled.Has(c.Target) {
			return fail(errors.New("the target pane is not in the tab's layout"))
		}
		axis := d.Axis()
		s, before, after, ok := tiled.SplitAround(c.Target, axis)
		if !ok {
			return fail(fmt.Errorf("no %s split to resize", axis))
		}
		step := 0.05
		if d == view.Left || d == view.Up {
			step = -step
		}
		// Clamp only toward the move: a ratio already past a bound (a mouse drag
		// can leave it there) must not be pulled back against the key.
		next := s.Ratio + step
		if step > 0 {
			next = math.Min(next, math.Max(0.9, s.Ratio))
		} else {
			next = math.Max(next, math.Min(0.1, s.Ratio))
		}
		if next == s.Ratio {
			return Outcome{Next: Stay}
		}
		ratio := math.Round(next*100) / 100
		return c.simple(Stay, "session.resize_pane", map[string]any{
			"direction":       axis,
			"before_block_id": before,
			"after_block_id":  after,
			"ratio":           ratio,
		})
	}
}

// ---- sessions ----

// NewSession creates a session with one shell in the target's cwd (an empty
// session has nothing to show) and has the app show it.
func NewSession(c *Ctx, name string) Outcome {
	from, on, err := c.leaving()
	if err != nil {
		return fail(err)
	}
	var r struct {
		SessionID string `json:"session_id"`
	}
	args := map[string]any{
		"initial_windows": []any{map[string]any{"layout": shellLayout("", nil, c.Cwd())}},
	}
	if name != "" {
		args["label"] = name
	}
	if err := c.call("session.create", args, &r); err != nil {
		return fail(err)
	}
	return c.shown(c.appDo("session.select", map[string]string{"session_id": r.SessionID}), on, from, r.SessionID)
}

func RenameSession(c *Ctx, name string) Outcome {
	return c.simple(Close, "session.set_label", map[string]any{"label": name})
}

// CloseSession destroys the target's session when the answer is y; the
// overlay goes with it.
func CloseSession(c *Ctx, answer string) Outcome {
	if answer != "y" && answer != "Y" {
		return Outcome{Next: Stay}
	}
	return c.simple(CloseOnly, "session.destroy", map[string]any{})
}

// ShowSession has the app show the nth session (1-based) of session.list, not
// counting the sessions the overlay's own update runs in (update.HiddenPrefix):
// the navigatrs do not list them, so their numbers do not count them either.
func ShowSession(n int) Func {
	return func(c *Ctx, _ string) Outcome {
		var r struct {
			Sessions []struct {
				SessionID string `json:"session_id"`
				Label     string `json:"label"`
			} `json:"sessions"`
		}
		if err := c.call("session.list", map[string]any{}, &r); err != nil {
			return fail(err)
		}
		var ids []string
		for _, s := range r.Sessions {
			if !strings.HasPrefix(s.Label, update.HiddenPrefix) {
				ids = append(ids, s.SessionID)
			}
		}
		if n < 1 || n > len(ids) {
			return fail(fmt.Errorf("no session %d", n))
		}
		from, on, err := c.leaving()
		if err != nil {
			return fail(err)
		}
		s := ids[n-1]
		return c.shown(c.appDo("session.select", map[string]string{"session_id": s}), on, from, s)
	}
}

// ---- tabs ----

// NewTab opens a window with a shell in the target's cwd; it becomes active,
// which hides the overlay's tab.
func NewTab(c *Ctx, _ string) Outcome {
	return c.simple(CloseOnly, "session.new_window", map[string]any{"layout": shellLayout("", nil, c.Cwd())})
}

func RenameTab(c *Ctx, name string) Outcome {
	_, w, _, err := c.targetWindow()
	if err != nil {
		return fail(err)
	}
	return c.simple(Close, "session.set_window_label", map[string]any{"window_id": w.WindowID, "label": name})
}

func CloseTab(c *Ctx, _ string) Outcome {
	_, w, _, err := c.targetWindow()
	if err != nil {
		return fail(err)
	}
	return c.simple(CloseOnly, "session.close_window", map[string]any{"window_id": w.WindowID})
}

// MoveTabBack and MoveTabForward move the target's window one place in the
// window order. session.move_window places a window before another, or at
// the end when before_window_id is left out.
func MoveTabBack(c *Ctx, _ string) Outcome {
	v, err := c.view()
	if err != nil {
		return fail(err)
	}
	i := v.WindowIndex(c.Target)
	if i < 0 {
		return fail(errors.New("the target pane is gone"))
	}
	if i == 0 {
		return Outcome{Next: Stay}
	}
	return c.simple(Stay, "session.move_window", map[string]any{
		"window_id": v.Windows[i].WindowID, "before_window_id": v.Windows[i-1].WindowID,
	})
}

func MoveTabForward(c *Ctx, _ string) Outcome {
	v, err := c.view()
	if err != nil {
		return fail(err)
	}
	i := v.WindowIndex(c.Target)
	if i < 0 {
		return fail(errors.New("the target pane is gone"))
	}
	if i == len(v.Windows)-1 {
		return Outcome{Next: Stay}
	}
	args := map[string]any{"window_id": v.Windows[i].WindowID}
	if i+2 < len(v.Windows) {
		args["before_window_id"] = v.Windows[i+2].WindowID
	}
	return c.simple(Stay, "session.move_window", args)
}

// MoveTabToNewWindow has the app move the target's tab into a window of its
// own. The overlay is in that tab, so it goes.
func MoveTabToNewWindow(c *Ctx, _ string) Outcome {
	return c.appDo("client.tab.move_to_new_window", nil)
}

// GoTab makes the nth window (1-based) active.
func GoTab(n int) Func {
	return func(c *Ctx, _ string) Outcome {
		v, err := c.view()
		if err != nil {
			return fail(err)
		}
		if n < 1 || n > len(v.Windows) {
			return fail(fmt.Errorf("no tab %d", n))
		}
		return c.switchTab("session.focus_window", map[string]any{"window_id": v.Windows[n-1].WindowID})
	}
}

// ---- floats ----

// FloatBounds is where new floats (shells and tools) go.
var FloatBounds = []float64{0.05, 0.05, 0.9, 0.9}

// NewFloat opens a floating shell in the target's cwd and focuses it.
func NewFloat(c *Ctx, _ string) Outcome {
	return c.simple(CloseOnly, "session.new_layer", map[string]any{
		"bounds": FloatBounds, "focus": true, "layout": shellLayout("", nil, c.Cwd()),
	})
}

// floats are the target window's floats, without the overlay's own.
func (c *Ctx) floats() ([]*view.Layer, error) {
	_, w, _, err := c.targetWindow()
	if err != nil {
		return nil, err
	}
	var fs []*view.Layer
	for _, l := range w.Floats() {
		if !l.Has(c.Self) {
			fs = append(fs, l)
		}
	}
	return fs, nil
}

// MinimizeFloats minimizes every visible float of the target's tab.
func MinimizeFloats(c *Ctx, _ string) Outcome {
	fs, err := c.floats()
	if err != nil {
		return fail(err)
	}
	for _, l := range fs {
		if l.Minimized() {
			continue
		}
		if err := c.call("session.set_layer_state", map[string]any{"layer_id": l.LayerID, "state": "minimized"}, nil); err != nil {
			return fail(err)
		}
	}
	return Outcome{Next: Close}
}

// ShowFloat shows the nth float (1-based) of the target's tab, minimized or
// not, raised and focused.
func ShowFloat(n int) Func {
	return func(c *Ctx, _ string) Outcome {
		fs, err := c.floats()
		if err != nil {
			return fail(err)
		}
		if n < 1 || n > len(fs) {
			return fail(fmt.Errorf("no float %d", n))
		}
		return c.simple(CloseOnly, "session.set_layer_state", map[string]any{
			"layer_id": fs[n-1].LayerID, "state": "normal", "focus": true,
		})
	}
}

// floatOf finds the window of the target and its floating layer, which the
// float actions work on. The tiled layout and the overlay's own float are not
// floats to act on.
func (c *Ctx) floatOf() (*view.Window, *view.Layer, error) {
	_, w, l, err := c.targetWindow()
	if err != nil {
		return nil, nil, err
	}
	if l.Tiled() {
		return nil, nil, errors.New("the target pane is not in a float")
	}
	if l.Has(c.Self) {
		return nil, nil, errors.New("the target is the overlay's own float")
	}
	return w, l, nil
}

// RaiseFloat raises the target's float to the front. The overlay's float is
// raised again after it, so the overlay is never covered.
func RaiseFloat(c *Ctx, _ string) Outcome {
	w, l, err := c.floatOf()
	if err != nil {
		return fail(err)
	}
	if err := c.call("session.raise_layer", map[string]any{"layer_id": l.LayerID}, nil); err != nil {
		return fail(err)
	}
	for _, f := range w.Floats() {
		if f.Has(c.Self) {
			return c.simple(Stay, "session.raise_layer", map[string]any{"layer_id": f.LayerID})
		}
	}
	return Outcome{Next: Stay}
}

// LowerFloat moves the target's float behind the other floats.
func LowerFloat(c *Ctx, _ string) Outcome {
	_, l, err := c.floatOf()
	if err != nil {
		return fail(err)
	}
	return c.simple(Stay, "session.lower_layer", map[string]any{"layer_id": l.LayerID})
}

// ToggleFloatMinimized minimizes the target's float, or restores it when it
// is minimized, focusing it. Either way the overlay goes without refocusing
// the target.
func ToggleFloatMinimized(c *Ctx, _ string) Outcome {
	_, l, err := c.floatOf()
	if err != nil {
		return fail(err)
	}
	if l.Minimized() {
		return c.simple(CloseOnly, "session.set_layer_state", map[string]any{
			"layer_id": l.LayerID, "state": "normal", "focus": true,
		})
	}
	return c.simple(CloseOnly, "session.set_layer_state", map[string]any{"layer_id": l.LayerID, "state": "minimized"})
}

// CloseFloat closes the target's float and every block in it.
func CloseFloat(c *Ctx, _ string) Outcome {
	_, l, err := c.floatOf()
	if err != nil {
		return fail(err)
	}
	return c.simple(CloseOnly, "session.close_layer", map[string]any{"layer_id": l.LayerID})
}

// Size presets of a float, as [x, y, w, h] fractions of the window: small, in
// the middle; centered, the overlay's own size; large, nearly the window.
var (
	SmallFloat    = []float64{0.3, 0.3, 0.4, 0.4}
	CenteredFloat = []float64{0.15, 0.15, 0.7, 0.7}
	LargeFloat    = []float64{0.05, 0.05, 0.9, 0.9}
)

// FloatResize moves and resizes the target's float to bounds.
func FloatResize(bounds []float64) Func {
	return func(c *Ctx, _ string) Outcome {
		_, l, err := c.floatOf()
		if err != nil {
			return fail(err)
		}
		return c.simple(Close, "session.resize_layer", map[string]any{"layer_id": l.LayerID, "bounds": bounds})
	}
}

// ---- tools ----

// ToolLabel is the label of a tool's float, shared with the Lua module.
func ToolLabel(name string) string { return "dz:" + name }

// ToggleTool shows the tool's float in the target's tab: opens it when there
// is none, restores it when minimized, focuses it when visible.
func ToggleTool(name string, argv []string) Func {
	return func(c *Ctx, _ string) Outcome {
		_, w, _, err := c.targetWindow()
		if err != nil {
			return fail(err)
		}
		label := ToolLabel(name)
		if l := labelledFloat(w, label); l != nil {
			if l.Minimized() {
				return c.simple(CloseOnly, "session.set_layer_state", map[string]any{
					"layer_id": l.LayerID, "state": "normal", "focus": true,
				})
			}
			for _, b := range l.Blocks {
				if b.Label == label {
					return c.simple(CloseOnly, "session.focus_block", map[string]any{"block_id": b.BlockID})
				}
			}
		}
		return c.simple(CloseOnly, "session.new_layer", map[string]any{
			"bounds": FloatBounds, "focus": true, "layout": shellLayout(label, argv, c.Cwd()),
		})
	}
}

// labelledFloat is the first float of the window holding a block labelled
// label, nil when there is none.
func labelledFloat(w *view.Window, label string) *view.Layer {
	for _, l := range w.Floats() {
		if l.HasLabel(label) {
			return l
		}
	}
	return nil
}

// ScratchName is the tool name of the scratch float: its label is dz:scratch.
const ScratchName = "scratch"

// ScratchBounds is where the scratch float opens: a large one, in the middle.
var ScratchBounds = []float64{0.1, 0.1, 0.8, 0.8}

// ToggleScratch toggles the tab's scratch float (docs/overlay.md, "Scratch float"):
// none opens a shell in the target's cwd and focuses it, visible minimizes it
// and focuses the target, minimized restores it and focuses it; when the
// target is the float, it is only minimized. The overlay never closes the
// float.
func ToggleScratch(c *Ctx, _ string) Outcome {
	_, w, _, err := c.targetWindow()
	if err != nil {
		return fail(err)
	}
	label := ToolLabel(ScratchName)
	l := labelledFloat(w, label)
	switch {
	case l == nil:
		return c.simple(CloseOnly, "session.new_layer", map[string]any{
			"bounds": ScratchBounds, "focus": true, "layout": shellLayout(label, nil, c.Cwd()),
		})
	case l.Minimized():
		return c.simple(CloseOnly, "session.set_layer_state", map[string]any{
			"layer_id": l.LayerID, "state": "normal", "focus": true,
		})
	case l.Has(c.Target):
		// The target is the float itself, which is hidden: nothing is focused
		// here, Rex picks what has focus.
		return c.simple(CloseOnly, "session.set_layer_state", map[string]any{"layer_id": l.LayerID, "state": "minimized"})
	}
	return c.simple(Close, "session.set_layer_state", map[string]any{"layer_id": l.LayerID, "state": "minimized"})
}

// SplitTool runs the tool in a split to the right of the target, which it
// then targets so it has focus on close.
func SplitTool(argv []string) Func {
	return func(c *Ctx, _ string) Outcome {
		b, err := c.newSplit("horizontal", argv)
		if err != nil {
			return fail(err)
		}
		return Outcome{Next: Close, Target: b}
	}
}

// ---- hosts ----

// ConnectHost has the app connect to the host the user named.
func ConnectHost(c *Ctx, name string) Outcome { return c.hostDo("client.host.connect", name) }

// DisconnectHost has the app disconnect from the host the user named.
func DisconnectHost(c *Ctx, name string) Outcome { return c.hostDo("client.host.disconnect", name) }

func (c *Ctx) hostDo(action, name string) Outcome {
	name = strings.TrimSpace(name)
	if name == "" {
		return fail(errors.New("type a host name"))
	}
	return c.appDo(action, map[string]string{"host": name})
}

// ForwardPort has the app ask which port to forward, so the overlay goes.
func ForwardPort(c *Ctx, _ string) Outcome {
	return c.appDo("client.host.forward_port", nil)
}

// ---- config ----

// ReloadConfig makes the server read its config file again. Problems the
// reload found are shown; a clean reload says so and the overlay stays, so the
// user can read it.
func ReloadConfig(c *Ctx, _ string) Outcome {
	raw, err := c.Client.At("", "").Call("server.config_reload", nil)
	if err != nil {
		return fail(err)
	}
	var r struct {
		Diagnostics []struct {
			Message string `json:"message"`
		} `json:"diagnostics"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return fail(fmt.Errorf("server.config_reload: %v", err))
	}
	var msgs []string
	for _, d := range r.Diagnostics {
		msgs = append(msgs, d.Message)
	}
	if len(msgs) > 0 {
		return fail(errors.New("config: " + strings.Join(msgs, "; ")))
	}
	return Outcome{Next: Stay, Info: "config reloaded"}
}
