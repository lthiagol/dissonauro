// Package layers is docs/overlay.md's layer and item table, as data.
package layers

import (
	"fmt"

	"github.com/lthiagol/dissonauro/internal/actions"
	"github.com/lthiagol/dissonauro/internal/keys"
	"github.com/lthiagol/dissonauro/internal/view"
)

// Ask is what an item asks before it runs.
type Ask int

const (
	AskNothing Ask = iota
	AskText        // a name; the action gets what was typed
	AskConfirm     // y/n; the action gets "y" or "n"
	AskHost        // a host picked from the hosts list; the action gets its label
	AskLayout      // a layout picked from the layouts file; the picker then asks the session's name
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
	// Hint, when set, is the row's hint, read each time the row is drawn (the
	// agent alerts row shows on or off).
	Hint func() string
	// Section is the heading the item is grouped under in its layer ("focus",
	// "split"); items with the same section are drawn together, in order.
	Section string
	// Repeat items keep the overlay open; the others close it.
	Repeat bool
	Ask    Ask
	// Prompt is the question shown when Ask is not AskNothing.
	Prompt string
	// Current is the value the text prompt is prefilled with.
	Current Current
	// Layer, when set, opens that layer instead of running an action.
	Layer string
	// Native is the Rex action this item mirrors, whose first binding the
	// overlay shows beside it; zero when Rex has no such action.
	Native keys.Native
	Run    actions.Func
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

// NewRoot builds the root from the layers and the available tools. The
// scratch float is a tool of its own: it needs no program. on tells whether
// the agent alerts run, for the alerts row's hint; nil leaves it without one.
func NewRoot(tools []Tool, on func() bool) Root {
	r := Root{Layers: All()}
	r.Tools = append(r.Tools, Item{Key: "`", Desc: "scratch", Run: actions.ToggleScratch})
	for _, t := range tools {
		r.Tools = append(r.Tools,
			Item{Key: t.Key, Desc: t.Name, Run: actions.ToggleTool(t.Name, t.Argv)},
			Item{Key: t.SplitKey, Desc: t.Name + " in a split", Run: actions.SplitTool(t.Argv)},
		)
	}
	alerts := Item{Key: "w", Desc: "agent alerts", Repeat: true, Run: actions.ToggleAlerts}
	if on != nil {
		alerts.Hint = func() string { return onOff(on()) }
	}
	r.Tools = append(r.Tools, alerts)
	return r
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// digits are items 1–9 running f(n), in section.
func digits(section, desc string, repeat bool, f func(int) actions.Func) []Item {
	items := make([]Item, 0, 9)
	for n := 1; n <= 9; n++ {
		items = append(items, Item{Key: fmt.Sprint(n), Desc: fmt.Sprintf(desc, n), Section: section, Repeat: repeat, Run: f(n)})
	}
	return items
}

// split is Rex's pane.split in one direction.
func split(direction string) keys.Native {
	return keys.Native{Action: "pane.split", Args: map[string]string{"direction": direction}}
}

// All are the layers the root opens, in root order.
func All() []Layer {
	return []Layer{
		{
			ID: "navigation", Key: "n", Title: "navigation",
			Hint: "move focus, swap panes, switch tabs and sessions",
			Items: []Item{
				{Key: "h", Section: "focus", Desc: "focus pane left", Repeat: true, Run: actions.Focus(view.Left)},
				{Key: "j", Section: "focus", Desc: "focus pane down", Repeat: true, Run: actions.Focus(view.Down)},
				{Key: "k", Section: "focus", Desc: "focus pane up", Repeat: true, Run: actions.Focus(view.Up)},
				{Key: "l", Section: "focus", Desc: "focus pane right", Repeat: true, Run: actions.Focus(view.Right)},
				{Key: "H", Section: "swap", Desc: "swap with pane left", Repeat: true, Run: actions.Swap(view.Left)},
				{Key: "J", Section: "swap", Desc: "swap with pane down", Repeat: true, Run: actions.Swap(view.Down)},
				{Key: "K", Section: "swap", Desc: "swap with pane up", Repeat: true, Run: actions.Swap(view.Up)},
				{Key: "L", Section: "swap", Desc: "swap with pane right", Repeat: true, Run: actions.Swap(view.Right)},
				{Key: "[", Section: "go", Desc: "previous session", Run: actions.PreviousSession},
				{Key: "]", Section: "go", Desc: "next session", Run: actions.NextSession},
				{Key: "{", Section: "go", Desc: "previous tab", Run: actions.PreviousTab},
				{Key: "}", Section: "go", Desc: "next tab", Run: actions.NextTab},
			},
		},
		{
			ID: "panes", Key: "p", Title: "panes",
			Hint: "split, close, zoom, resize and rename",
			Items: []Item{
				{Key: "v", Section: "split", Desc: "split right", Native: split("right"), Run: actions.SplitRight},
				{Key: "s", Section: "split", Desc: "split down", Native: split("down"), Run: actions.SplitDown},
				{Key: "f", Section: "move", Desc: "float this pane", Run: actions.FloatPane},
				{Key: "t", Section: "move", Desc: "move to a new tab", Run: actions.MoveToNewTab},
				{Key: "e", Section: "move", Desc: "swap with the largest pane", Run: actions.SwapLargest},
				{Key: "u", Section: "move", Desc: "unfloat into the tab", Run: actions.Unfloat},
				{Key: "h", Section: "size", Desc: "resize left", Repeat: true, Run: actions.Resize(view.Left)},
				{Key: "j", Section: "size", Desc: "resize down", Repeat: true, Run: actions.Resize(view.Down)},
				{Key: "k", Section: "size", Desc: "resize up", Repeat: true, Run: actions.Resize(view.Up)},
				{Key: "l", Section: "size", Desc: "resize right", Repeat: true, Run: actions.Resize(view.Right)},
				{Key: "x", Section: "pane", Desc: "close pane", Native: keys.Native{Action: "pane.close"}, Run: actions.ClosePane},
				{Key: "z", Section: "pane", Desc: "zoom / unzoom", Native: keys.Native{Action: "pane.zoom"}, Run: actions.Zoom},
				{Key: "n", Section: "pane", Desc: "rename pane", Ask: AskText, Prompt: "pane name", Current: CurrentPane, Run: actions.RenamePane},
				{Key: "c", Section: "pane", Desc: "clear pane", Run: actions.ClearPane},
			},
		},
		{
			ID: "sessions", Key: "s", Title: "sessions",
			Hint: "create, rename, collapse, close and switch",
			Items: append(append([]Item{
				{Key: "n", Section: "session", Desc: "new session", Ask: AskText, Prompt: "session name", Run: actions.NewSession},
				{Key: "r", Section: "session", Desc: "rename session", Ask: AskText, Prompt: "session name", Current: CurrentSession, Run: actions.RenameSession},
				{Key: "x", Section: "session", Desc: "close session", Ask: AskConfirm, Prompt: "close this session?", Run: actions.CloseSession},
				// The layout picker makes the item that runs (with the layout's name), so
				// this Run is never called: it names the action the picker starts.
				{Key: "l", Section: "layout", Desc: "new session from layout", Ask: AskLayout, Prompt: "layout", Run: actions.NewSessionFromLayout("")},
				{Key: "S", Section: "layout", Desc: "save this session as a layout", Ask: AskText, Prompt: "layout name", Current: CurrentSession, Run: actions.SaveLayout},
			}, digits("switch", "show session %d", false, actions.ShowSession)...),
				Item{Key: "h", Section: "app", Desc: "new session on a host", Run: actions.NewSessionOnHost},
				Item{Key: "o", Section: "app", Desc: "collapse other sessions", Run: actions.CollapseOtherSessions},
			),
		},
		{
			ID: "tabs", Key: "t", Title: "tabs",
			Hint: "create, rename, close, switch and reorder",
			Items: append([]Item{
				{Key: "n", Section: "tab", Desc: "new tab", Run: actions.NewTab},
				{Key: "r", Section: "tab", Desc: "rename tab", Ask: AskText, Prompt: "tab name", Current: CurrentTab, Run: actions.RenameTab},
				{Key: "x", Section: "tab", Desc: "close tab", Run: actions.CloseTab},
				{Key: "<", Section: "move", Desc: "move tab back", Repeat: true, Run: actions.MoveTabBack},
				{Key: ">", Section: "move", Desc: "move tab forward", Repeat: true, Run: actions.MoveTabForward},
				{Key: "w", Section: "move", Desc: "move tab to a new window", Run: actions.MoveTabToNewWindow},
			}, digits("go", "go to tab %d", false, actions.GoTab)...),
		},
		{
			ID: "floats", Key: "f", Title: "floats",
			Hint: "create, float, raise, size, minimize and show",
			Items: append([]Item{
				{Key: "n", Section: "float", Desc: "new floating shell", Run: actions.NewFloat},
				{Key: "p", Section: "float", Desc: "float this pane", Run: actions.FloatPane},
				{Key: "r", Section: "stack", Desc: "raise this float", Repeat: true, Run: actions.RaiseFloat},
				{Key: "o", Section: "stack", Desc: "lower this float", Repeat: true, Run: actions.LowerFloat},
				{Key: "-", Section: "this", Desc: "minimize or restore this float", Run: actions.ToggleFloatMinimized},
				{Key: "x", Section: "this", Desc: "close this float", Run: actions.CloseFloat},
				{Key: "s", Section: "size", Desc: "small", Run: actions.FloatResize(actions.SmallFloat)},
				{Key: "c", Section: "size", Desc: "centered", Run: actions.FloatResize(actions.CenteredFloat)},
				{Key: "l", Section: "size", Desc: "large", Run: actions.FloatResize(actions.LargeFloat)},
				{Key: "m", Section: "show", Desc: "minimize every float", Run: actions.MinimizeFloats},
			}, digits("show", "show float %d", false, actions.ShowFloat)...),
		},
		{
			ID: "hosts", Key: "o", Title: "hosts",
			Hint: "connect, disconnect and forward ports in the app",
			Items: []Item{
				{Key: "c", Section: "host", Desc: "connect a host", Ask: AskHost, Run: actions.ConnectHost},
				{Key: "d", Section: "host", Desc: "disconnect a host", Ask: AskHost, Run: actions.DisconnectHost},
				{Key: "f", Section: "port", Desc: "forward a port", Run: actions.ForwardPort},
			},
		},
		{
			ID: "config", Key: "c", Title: "config",
			Hint: "reload the config file",
			Items: []Item{
				{Key: "r", Section: "server", Desc: "reload config", Repeat: true, Run: actions.ReloadConfig},
			},
		},
	}
}
