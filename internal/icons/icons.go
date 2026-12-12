// Package icons is the one table of symbols the overlay draws: agent states
// (docs/navigatrs.md, "State symbols"), root rows, tools and the places tree.
// Two sets share the keys: Nerd (Nerd Font glyphs, the default) and Plain
// (UTF-8 symbols for fonts without them). The set is chosen once at start
// (Use); the UI asks it, never writes a symbol as a literal.
package icons

import "fmt"

// The agent states program_status reports, most urgent first.
const (
	Blocked = "blocked"
	Error   = "error"
	Working = "working"
	Done    = "done"
	Idle    = "idle"
)

// Urgency is the states in the order they need the user.
var Urgency = []string{Blocked, Error, Working, Done, Idle}

// Keys of the other icons: root rows (a layer's ID, "places", "agents"),
// tools (their name) and places tree rows.
const (
	Server = "server"
	Sess   = "session"
	Tab    = "tab"
	Pane   = "pane"
	Float  = "float"
)

// Set maps a key to its symbol; "" draws nothing, not even the space after.
type Set map[string]string

// Nerd is the Nerd Font set. The codepoints are the best-known ones; the
// nf- name beside each is what to look for when tweaking one.
var Nerd = Set{
	// root rows
	"places":       "",          // nf-fa-map_marker
	"agents":       "\U000f06a9", // nf-md-robot
	"navigation":   "",          // nf-fa-compass
	"panes":        "",          // nf-fa-columns
	"sessions":     "",          // nf-fa-desktop
	"tabs":         "\U000f04e9", // nf-md-tab
	"floats":       "",          // nf-fa-clone
	"hosts":        "\uf233",     // nf-fa-server
	"config":       "\uf013",     // nf-fa-cog
	"back":         "\uf060",     // nf-fa-arrow_left
	"scratch":      "\uf120",     // nf-fa-terminal
	"agent alerts": "\uf0f3",     // nf-fa-bell
	// tools
	"lazygit":    "", // nf-dev-git
	"btop":       "", // nf-fa-tachometer
	"yazi":       "", // nf-fa-folder_open
	"hunk":       "", // nf-oct-diff
	"lazydocker": "", // nf-linux-docker
	// places tree
	Server: "",          // nf-fa-server
	Sess:   "",          // nf-fa-desktop
	Tab:    "\U000f04e9", // nf-md-tab
	Pane:   "",          // nf-cod-terminal
	Float:  "",          // nf-fa-clone
	// agent states
	Blocked: "", // nf-fa-exclamation_circle
	Error:   "", // nf-fa-times_circle
	Working: "", // nf-fa-spinner
	Done:    "", // nf-fa-check_circle
	Idle:    "", // nf-fa-circle_o
}

// Plain is the UTF-8 set: only the agent states have a symbol.
var Plain = Set{
	"places": "", "agents": "", "navigation": "", "panes": "", "sessions": "", "tabs": "", "floats": "",
	"hosts": "", "config": "",
	"back": "", "scratch": "", "agent alerts": "",
	"lazygit": "", "btop": "", "yazi": "", "hunk": "", "lazydocker": "",
	Server: "", Sess: "", Tab: "", Pane: "", Float: "",
	Blocked: "◉",
	Error:   "✕",
	Working: "◐",
	Done:    "●",
	Idle:    "○",
}

var current = Nerd

// Sets are the sets by the name --icons and DZ_ICONS take.
var Sets = map[string]Set{"nerd": Nerd, "plain": Plain}

// Use chooses the set by name; called once at start.
func Use(name string) error {
	s, ok := Sets[name]
	if !ok {
		return fmt.Errorf("unknown icon set %q (want nerd or plain)", name)
	}
	current = s
	return nil
}

// Prefix is key's symbol and a space, or "" when the set has none.
func Prefix(key string) string {
	if s := current[key]; s != "" {
		return s + " "
	}
	return ""
}

// State is the symbol of an agent state; an unknown state gets idle's.
func State(state string) string {
	return current[Urgency[Rank(state)]]
}

// Rank is where state sits in Urgency; an unknown state ranks with idle.
func Rank(state string) int {
	for i, s := range Urgency {
		if s == state {
			return i
		}
	}
	return len(Urgency) - 1
}
