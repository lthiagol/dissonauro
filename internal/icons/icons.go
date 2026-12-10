// Package icons is the one table of symbols the overlay draws for agent
// states (docs/navigatrs.md, "State symbols"); the UI never writes them as
// literals.
package icons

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

var symbols = map[string]string{
	Blocked: "◉",
	Error:   "✕",
	Working: "◐",
	Done:    "●",
	Idle:    "○",
}

// State is the symbol of an agent state; an unknown state gets idle's.
func State(state string) string {
	if s, ok := symbols[state]; ok {
		return s
	}
	return symbols[Idle]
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
