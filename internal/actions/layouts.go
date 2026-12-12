package actions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lthiagol/dissonauro/internal/layouts"
	"github.com/lthiagol/dissonauro/internal/view"
)

// Layouts (docs/layouts.md): a session started from a layout of the layouts
// file, and the target's session saved as one.

// shells are the programs a pane runs when it is not running anything else:
// their names are not saved as the pane's command.
var shells = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "fish": true, "dash": true, "ksh": true,
	"tcsh": true, "csh": true, "ash": true, "nu": true,
}

// defaultLabel is the label Rex gives a pane made without one.
const defaultLabel = "shell"

// alertLabel is the label of the agent alerts float (watch.FloatLabel). An
// alert is an event, not part of the layout, so it is not saved.
const alertLabel = "dz:alert"

// NewSessionFromLayout creates a session from the layout called name, with the
// name typed as the session's label (empty: Rex picks one), and has the app
// show it. The floats are added after the windows, so a session whose float
// fails is destroyed again: nothing is left half built.
func NewSessionFromLayout(name string) Func {
	return func(c *Ctx, session string) Outcome {
		l, err := c.layout(name)
		if err != nil {
			return fail(err)
		}
		from, on, err := c.leaving()
		if err != nil {
			return fail(err)
		}
		var r struct {
			SessionID      string `json:"session_id"`
			InitialWindows []struct {
				WindowID string `json:"window_id"`
			} `json:"initial_windows"`
		}
		if err := c.call("session.create", createArgs(l, strings.TrimSpace(session)), &r); err != nil {
			return fail(err)
		}
		if err := c.addFloats(r.SessionID, l, r.InitialWindows); err != nil {
			// Say so when the half-built session stays: the user must know to close it.
			if _, derr := c.Client.At("", r.SessionID).Call("session.destroy", map[string]any{}); derr != nil {
				return fail(fmt.Errorf("%v; the new session could not be removed: %v", err, derr))
			}
			return fail(err)
		}
		return c.shown(c.appDo("session.select", map[string]string{"session_id": r.SessionID}), on, from, r.SessionID)
	}
}

// layout is the layout called name in the layouts file.
func (c *Ctx) layout(name string) (*layouts.Layout, error) {
	if c.LayoutsFile == "" {
		return nil, errors.New("no layouts file")
	}
	f, err := layouts.Load(c.LayoutsFile)
	if err != nil {
		return nil, err
	}
	l := f.Find(name)
	if l == nil {
		return nil, fmt.Errorf("no layout %q in %s", name, c.LayoutsFile)
	}
	return l, nil
}

// createArgs is session.create's arguments for l: one window per tab, with its
// tiled layout. The floats are not in it: session.create has no floats.
func createArgs(l *layouts.Layout, session string) map[string]any {
	windows := make([]any, 0, len(l.Tabs))
	for _, t := range l.Tabs {
		w := map[string]any{"layout": nodeLayout(t.Layout)}
		if t.Name != "" {
			w["window_label"] = t.Name
		}
		windows = append(windows, w)
	}
	args := map[string]any{"initial_windows": windows}
	if session != "" {
		args["label"] = session
	}
	return args
}

// expandHome is cwd with a leading ~ or ~/ replaced by the server's home. Rex
// does not expand it: a pane whose cwd stayed ~ started in Rex's own directory.
func expandHome(cwd string) string {
	if cwd != "~" && !strings.HasPrefix(cwd, "~/") {
		return cwd
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return cwd
	}
	return home + cwd[1:]
}

// addFloats adds each tab's floats to the window Rex made for that tab.
func (c *Ctx) addFloats(sessionID string, l *layouts.Layout, windows []struct {
	WindowID string `json:"window_id"`
}) error {
	if len(windows) != len(l.Tabs) {
		return fmt.Errorf("session.create: %d windows for %d tabs", len(windows), len(l.Tabs))
	}
	// The new session's calls go to it, not to the session the overlay runs in.
	sc := c.Client.At("", sessionID)
	for i, t := range l.Tabs {
		for _, fl := range t.Floats {
			args := map[string]any{"window_id": windows[i].WindowID, "bounds": fl.Bounds, "layout": nodeLayout(fl.Layout)}
			if _, err := sc.Call("session.new_layer", args); err != nil {
				return err
			}
		}
	}
	return nil
}

// nodeLayout is a layouts node as session.create's layout: a block for a
// pane, a split for a split.
func nodeLayout(n *layouts.Node) map[string]any {
	if n.Split == "" {
		return shellLayout(n.Label, n.Command, expandHome(n.Cwd))
	}
	dir := "vertical"
	if n.Split == "right" {
		dir = "horizontal"
	}
	ratio := n.Ratio
	if ratio == 0 {
		ratio = 0.5
	}
	return map[string]any{"split": map[string]any{
		"direction": dir,
		"ratio":     ratio,
		"before":    nodeLayout(n.A),
		"after":     nodeLayout(n.B),
	}}
}

// SaveLayout saves the target's session as the layout called name: it replaces
// the layout of that name in the file, or is added at its end. Per pane it keeps
// the layout the session has (splits and ratios), the working directory and,
// when the pane runs something other than a shell, that program's name. Both
// come from the process, best effort: a pane that cannot be read is saved as a
// plain shell. Nothing else is kept: no environment, no scrollback, no
// minimized state of the floats.
func SaveLayout(c *Ctx, name string) Outcome {
	name = strings.TrimSpace(name)
	if name == "" {
		return fail(errors.New("type a layout name"))
	}
	if c.LayoutsFile == "" {
		return fail(errors.New("no layouts file"))
	}
	v, err := c.view()
	if err != nil {
		return fail(err)
	}
	l, err := c.layoutOf(v, name)
	if err != nil {
		return fail(err)
	}
	f, err := layouts.Load(c.LayoutsFile)
	if err != nil {
		return fail(err)
	}
	f.Put(l)
	if err := layouts.Save(c.LayoutsFile, f); err != nil {
		return fail(err)
	}
	return Outcome{Next: Stay, Info: "saved layout " + name}
}

// layoutOf is the session v as a layout called name: its windows as tabs, and
// its floats, except the overlay's own.
func (c *Ctx) layoutOf(v *view.View, name string) (layouts.Layout, error) {
	l := layouts.Layout{Name: name}
	for _, w := range v.Windows {
		t := w.Tiled()
		if t == nil || t.Layout == nil {
			continue
		}
		tree, err := c.treeOf(t.Layout, t.Blocks)
		if err != nil {
			return l, err
		}
		tab := layouts.Tab{Name: tabName(w.Label), Layout: tree}
		for _, fl := range w.Floats() {
			if fl.Has(c.Self) || fl.Layout == nil || fl.HasLabel(alertLabel) {
				continue
			}
			ft, err := c.treeOf(fl.Layout, fl.Blocks)
			if err != nil {
				return l, err
			}
			// The overlay's tool floats (dz:scratch, dz:<tool>) keep their label:
			// their toggles find the float by it.
			if lbl := blockLabel(fl.Blocks, fl.Layout.BlockID); fl.Layout.Split == nil && strings.HasPrefix(lbl, "dz:") {
				ft.Label = lbl
			}
			tab.Floats = append(tab.Floats, layouts.Float{Bounds: fl.Bounds, Layout: ft})
		}
		l.Tabs = append(l.Tabs, tab)
	}
	if len(l.Tabs) == 0 {
		return l, errors.New("the session has no panes to save")
	}
	return l, nil
}

// treeOf is a layout node of the session as a layouts node.
func (c *Ctx) treeOf(n *view.Node, blocks []view.Block) (*layouts.Node, error) {
	if n == nil {
		return nil, errors.New("the session's layout has a missing pane")
	}
	if n.Split == nil {
		return c.paneOf(n.BlockID, blocks), nil
	}
	dir := "down"
	if n.Split.Direction == "horizontal" {
		dir = "right"
	}
	a, err := c.treeOf(n.Split.Before, blocks)
	if err != nil {
		return nil, err
	}
	b, err := c.treeOf(n.Split.After, blocks)
	if err != nil {
		return nil, err
	}
	return &layouts.Node{Split: dir, Ratio: n.Split.Ratio, A: a, B: b}, nil
}

// paneOf is the pane block as a layouts node: its label when the user set one,
// its working directory and, when it runs a program that is not a shell, the
// program's name. The labels the overlay itself gives (dz:) are not kept.
func (c *Ctx) paneOf(block string, blocks []view.Block) *layouts.Node {
	n := &layouts.Node{}
	for _, b := range blocks {
		if b.BlockID == block && b.Label != defaultLabel && !strings.HasPrefix(b.Label, "dz:") {
			n.Label = b.Label
		}
	}
	p, err := c.processOf(block)
	if err != nil {
		return n
	}
	n.Cwd = p.cwd()
	if p.Foreground != nil {
		prog := filepath.Base(strings.TrimPrefix(p.Foreground.Argv0, "-"))
		if prog != "" && prog != "." && !shells[prog] {
			n.Command = []string{prog}
		}
	}
	return n
}

// blockLabel is the label of block among blocks, "" when there is none.
func blockLabel(blocks []view.Block, block string) string {
	for _, b := range blocks {
		if b.BlockID == block {
			return b.Label
		}
	}
	return ""
}

// tabName is a window's label as the user set it: Rex names a window it was
// not given a label with "Window" and its ID, which is not kept.
func tabName(label string) string {
	if strings.HasPrefix(label, "Window ") {
		return ""
	}
	return label
}
