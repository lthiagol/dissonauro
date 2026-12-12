// Package actions holds one func per row of docs/overlay.md's table. Each
// runs over a rex.Client and says what the overlay does next.
package actions

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/lthiagol/dissonauro/internal/rex"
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
	Err    error
}

// Ctx is what every action works on.
type Ctx struct {
	Client rex.Client
	// Target is the block the overlay acts on.
	Target string
	// Self is the overlay's own block ($REX_BLOCK).
	Self string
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
	var p struct {
		Foreground *struct{ Cwd string } `json:"foreground"`
		Child      *struct{ Cwd string } `json:"child"`
	}
	if err := c.call("block.method", map[string]any{"block_id": c.Target, "method": "process"}, &p); err != nil {
		return ""
	}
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
		n, err := c.neighbour(d)
		if err != nil {
			return fail(err)
		}
		if err := c.call("session.focus_block", map[string]any{"block_id": n}, nil); err != nil {
			return fail(err)
		}
		if err := c.call("session.focus_block", map[string]any{"block_id": c.Self}, nil); err != nil {
			return Outcome{Next: Stay, Target: n, Err: err}
		}
		return Outcome{Next: Stay, Target: n}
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
	return c.simple(CloseOnly, "session.focus_previous_window", map[string]any{})
}

func NextTab(c *Ctx, _ string) Outcome {
	return c.simple(CloseOnly, "session.focus_next_window", map[string]any{})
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

// FloatPane moves the target into its own float; it keeps focus on close.
func FloatPane(c *Ctx, _ string) Outcome {
	return c.simple(Close, "session.float_block", map[string]any{"block_id": c.Target})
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
	return c.appDo("session.select", map[string]string{"session_id": r.SessionID})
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

// ShowSession has the app show the nth session (1-based) of session.list.
func ShowSession(n int) Func {
	return func(c *Ctx, _ string) Outcome {
		var r struct {
			Sessions []struct {
				SessionID string `json:"session_id"`
			} `json:"sessions"`
		}
		if err := c.call("session.list", map[string]any{}, &r); err != nil {
			return fail(err)
		}
		if n < 1 || n > len(r.Sessions) {
			return fail(fmt.Errorf("no session %d", n))
		}
		return c.appDo("session.select", map[string]string{"session_id": r.Sessions[n-1].SessionID})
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
		return c.simple(CloseOnly, "session.focus_window", map[string]any{"window_id": v.Windows[n-1].WindowID})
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
		for _, l := range w.Floats() {
			if !l.HasLabel(label) {
				continue
			}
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
