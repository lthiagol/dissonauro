// Package layers is docs/overlay.md's layer and item table, as data.
package layers

import (
	"fmt"

	"github.com/lthiagol/dissonauro/internal/actions"
	"github.com/lthiagol/dissonauro/internal/view"
)

// Ask is what an item asks before it runs.
type Ask int

const (
	AskNothing Ask = iota
	AskText        // a name; the action gets what was typed
	AskConfirm     // y/n; the action gets "y" or "n"
)

// Current names the value a text prompt starts with, so a rename edits the
// name it replaces.
type Current int

const (
	CurrentNone Current = iota
	CurrentPane
	CurrentTab
	CurrentSession
)

// Item is one row of a layer.
type Item struct {
	Key  string
	Desc string
	// Repeat items keep the overlay open; the others close it.
	Repeat bool
	Ask    Ask
	// Prompt is the question shown when Ask is not AskNothing.
	Prompt string
	// Current is the value the text prompt is prefilled with.
	Current Current
	// Layer, when set, opens that layer instead of running an action.
	Layer string
	Run   actions.Func
}

// Closes reports whether the item closes the overlay when it succeeds.
func (it Item) Closes() bool { return it.Layer == "" && !it.Repeat }

// Layer is one screen of the overlay.
type Layer struct {
	ID    string
	Key   string
	Title string
	Hint  string
	Items []Item
}

// Tool is a program shown as a toggled float (Key) or in a split (SplitKey).
type Tool struct {
	Key      string
	SplitKey string
	Name     string
	Argv     []string
}

// AllTools are the tools the overlay knows, in root order.
var AllTools = []Tool{
	{Key: "l", SplitKey: "L", Name: "lazygit", Argv: []string{"lazygit"}},
	{Key: "b", SplitKey: "B", Name: "btop", Argv: []string{"btop"}},
	{Key: "y", SplitKey: "Y", Name: "yazi", Argv: []string{"yazi"}},
	{Key: "h", SplitKey: "H", Name: "hunk", Argv: []string{"hunk", "diff"}},
	{Key: "d", SplitKey: "D", Name: "lazydocker", Argv: []string{"lazydocker"}},
}

// Tools are the tools whose program lookPath finds (exec.LookPath in the
// overlay): the overlay runs on the same machine as the tools.
func Tools(lookPath func(string) (string, error)) []Tool {
	var ts []Tool
	for _, t := range AllTools {
		if _, err := lookPath(t.Argv[0]); err == nil {
			ts = append(ts, t)
		}
	}
	return ts
}

// Root is the root layer's two sections: the layers, then the tools.
type Root struct {
	Layers []Layer
	Tools  []Item
}

// NewRoot builds the root from the layers and the available tools.
func NewRoot(tools []Tool) Root {
	r := Root{Layers: All()}
	for _, t := range tools {
		r.Tools = append(r.Tools,
			Item{Key: t.Key, Desc: t.Name, Run: actions.ToggleTool(t.Name, t.Argv)},
			Item{Key: t.SplitKey, Desc: t.Name + " in a split", Run: actions.SplitTool(t.Argv)},
		)
	}
	return r
}

// digits are items 1–9 running f(n).
func digits(desc string, repeat bool, f func(int) actions.Func) []Item {
	items := make([]Item, 0, 9)
	for n := 1; n <= 9; n++ {
		items = append(items, Item{Key: fmt.Sprint(n), Desc: fmt.Sprintf(desc, n), Repeat: repeat, Run: f(n)})
	}
	return items
}

// All are the layers the root opens, in root order.
func All() []Layer {
	return []Layer{
		{
			ID: "navigation", Key: "n", Title: "navigation",
			Hint: "move focus, swap panes, switch tabs and sessions",
			Items: []Item{
				{Key: "h", Desc: "focus pane left", Repeat: true, Run: actions.Focus(view.Left)},
				{Key: "j", Desc: "focus pane down", Repeat: true, Run: actions.Focus(view.Down)},
				{Key: "k", Desc: "focus pane up", Repeat: true, Run: actions.Focus(view.Up)},
				{Key: "l", Desc: "focus pane right", Repeat: true, Run: actions.Focus(view.Right)},
				{Key: "H", Desc: "swap with pane left", Repeat: true, Run: actions.Swap(view.Left)},
				{Key: "J", Desc: "swap with pane down", Repeat: true, Run: actions.Swap(view.Down)},
				{Key: "K", Desc: "swap with pane up", Repeat: true, Run: actions.Swap(view.Up)},
				{Key: "L", Desc: "swap with pane right", Repeat: true, Run: actions.Swap(view.Right)},
				{Key: "[", Desc: "previous session", Run: actions.PreviousSession},
				{Key: "]", Desc: "next session", Run: actions.NextSession},
				{Key: "{", Desc: "previous tab", Run: actions.PreviousTab},
				{Key: "}", Desc: "next tab", Run: actions.NextTab},
			},
		},
		{
			ID: "panes", Key: "p", Title: "panes",
			Hint: "split, close, zoom, resize and rename",
			Items: []Item{
				{Key: "v", Desc: "split right", Run: actions.SplitRight},
				{Key: "s", Desc: "split down", Run: actions.SplitDown},
				{Key: "x", Desc: "close pane", Run: actions.ClosePane},
				{Key: "z", Desc: "zoom / unzoom", Run: actions.Zoom},
				{Key: "n", Desc: "rename pane", Ask: AskText, Prompt: "pane name", Current: CurrentPane, Run: actions.RenamePane},
				{Key: "c", Desc: "clear pane", Run: actions.ClearPane},
				{Key: "f", Desc: "float this pane", Run: actions.FloatPane},
				{Key: "h", Desc: "resize left", Repeat: true, Run: actions.Resize(view.Left)},
				{Key: "j", Desc: "resize down", Repeat: true, Run: actions.Resize(view.Down)},
				{Key: "k", Desc: "resize up", Repeat: true, Run: actions.Resize(view.Up)},
				{Key: "l", Desc: "resize right", Repeat: true, Run: actions.Resize(view.Right)},
			},
		},
		{
			ID: "sessions", Key: "s", Title: "sessions",
			Hint: "create, rename, collapse, close and switch",
			Items: append([]Item{
				{Key: "n", Desc: "new session", Ask: AskText, Prompt: "session name", Run: actions.NewSession},
				{Key: "h", Desc: "new session on a host", Run: actions.NewSessionOnHost},
				{Key: "r", Desc: "rename session", Ask: AskText, Prompt: "session name", Current: CurrentSession, Run: actions.RenameSession},
				{Key: "o", Desc: "collapse other sessions", Run: actions.CollapseOtherSessions},
				{Key: "x", Desc: "close session", Ask: AskConfirm, Prompt: "close this session?", Run: actions.CloseSession},
			}, digits("show session %d", false, actions.ShowSession)...),
		},
		{
			ID: "tabs", Key: "t", Title: "tabs",
			Hint: "create, rename, close, switch and reorder",
			Items: append([]Item{
				{Key: "n", Desc: "new tab", Run: actions.NewTab},
				{Key: "r", Desc: "rename tab", Ask: AskText, Prompt: "tab name", Current: CurrentTab, Run: actions.RenameTab},
				{Key: "x", Desc: "close tab", Run: actions.CloseTab},
				{Key: "<", Desc: "move tab back", Repeat: true, Run: actions.MoveTabBack},
				{Key: ">", Desc: "move tab forward", Repeat: true, Run: actions.MoveTabForward},
			}, digits("go to tab %d", false, actions.GoTab)...),
		},
		{
			ID: "floats", Key: "f", Title: "floats",
			Hint: "create, float, minimize and show",
			Items: append([]Item{
				{Key: "n", Desc: "new floating shell", Run: actions.NewFloat},
				{Key: "p", Desc: "float this pane", Run: actions.FloatPane},
				{Key: "m", Desc: "minimize every float", Run: actions.MinimizeFloats},
			}, digits("show float %d", false, actions.ShowFloat)...),
		},
	}
}
