// Package keys reads Rex's keymap (client.keymap, the same answer as
// `rex keymap --json`): the bindings of the server's config, and the actions
// they may name. The overlay shows a binding beside the action it mirrors and
// lists them all in the ? sheet (docs/overlay.md, "Native keys").
package keys

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Native is the Rex action an overlay item mirrors: its name and the args a
// binding must give it. A zero Native mirrors nothing.
type Native struct {
	Action string
	Args   map[string]string
}

// Binding is one line of the keymap: keys run Action with Args.
type Binding struct {
	Keys   []string       `json:"keys"`
	Action string         `json:"action"`
	Args   map[string]any `json:"args"`
	// Mode is the mode the binding lives in; it applies only while that mode
	// is active, so it is never the first binding of a key in the overlay.
	Mode   string `json:"mode"`
	Source string `json:"source"`
}

// Action is what the keymap says about an action name. Title and Category
// are "" for an action that has none.
type Action struct {
	Name     string  `json:"name"`
	Title    *string `json:"title"`
	Category *string `json:"category"`
}

// Keymap is the server's answer: the bindings, the top of each key's stack
// first (the order Rex tries them in), and the actions they name.
type Keymap struct {
	Bindings []Binding `json:"bindings"`
	Actions  []Action  `json:"actions"`
}

// UnmarshalJSON reads a keymap. The launcher's Lua encodes an empty list as
// {}, which a list does not take, so an actions {} is no actions; a missing
// one is none too.
func (km *Keymap) UnmarshalJSON(raw []byte) error {
	type plain Keymap
	var aux struct {
		plain
		Actions json.RawMessage `json:"actions"`
	}
	if err := json.Unmarshal(raw, &aux); err != nil {
		return err
	}
	*km = Keymap(aux.plain)
	km.Actions = nil
	if len(aux.Actions) == 0 || strings.TrimSpace(string(aux.Actions)) == "{}" {
		return nil
	}
	return json.Unmarshal(aux.Actions, &km.Actions)
}

// Parse reads a client.keymap answer.
func Parse(raw []byte) (Keymap, error) {
	var km Keymap
	if err := json.Unmarshal(raw, &km); err != nil {
		return Keymap{}, fmt.Errorf("keymap: %v", err)
	}
	return km, nil
}

// AppSource is the source of a binding the device's app brings: the launcher
// passes the app's own client.keymap in DZ_KEYMAP, and its bindings read
// "(app)" in the ? sheet.
const AppSource = "app"

// FromApp reads the launcher's DZ_KEYMAP: the app's client.keymap answer as
// compact JSON. Empty, not JSON, or with no bindings, it is no app keymap and
// nothing is said: an old launcher or a new overlay must not break the overlay.
func FromApp(raw string) *Keymap {
	if raw == "" {
		return nil
	}
	km, err := Parse([]byte(raw))
	if err != nil || len(km.Bindings) == 0 {
		return nil
	}
	return &km
}

// Merge is the keymap the overlay shows: the app's bindings first, marked
// AppSource, then the server's. A server binding that the app already has
// (same keys, same action) is left out, so a key the app and the server both
// bind is listed once, as the app's. Actions of both are kept, the server's first.
func Merge(app *Keymap, server Keymap) Keymap {
	if app == nil {
		return server
	}
	out := Keymap{Actions: append(append([]Action{}, server.Actions...), app.Actions...)}
	have := map[string]bool{}
	for _, b := range app.Bindings {
		have[bindingID(b)] = true
		b.Source = AppSource
		out.Bindings = append(out.Bindings, b)
	}
	for _, b := range server.Bindings {
		if !have[bindingID(b)] {
			out.Bindings = append(out.Bindings, b)
		}
	}
	return out
}

// bindingID is what two bindings share when they are the same shortcut.
func bindingID(b Binding) string {
	return strings.Join(b.Keys, " ") + "\x00" + b.Action
}

// Find is the first binding that runs n, top of the stack first, with every
// arg n names. A mode's binding does not count.
func (km Keymap) Find(n Native) (Binding, bool) {
	if n.Action == "" {
		return Binding{}, false
	}
	for _, b := range km.Bindings {
		if b.Action == n.Action && b.Mode == "" && len(b.Keys) > 0 && hasArgs(b.Args, n.Args) {
			return b, true
		}
	}
	return Binding{}, false
}

// hasArgs reports whether got has every string arg in want with its value.
func hasArgs(got map[string]any, want map[string]string) bool {
	for k, v := range want {
		s, ok := got[k].(string)
		if !ok || s != v {
			return false
		}
	}
	return true
}

// Action is what the keymap says about name; a name it does not list has no
// title or category.
func (km Keymap) Action(name string) Action {
	for _, a := range km.Actions {
		if a.Name == name {
			return a
		}
	}
	return Action{Name: name}
}

// Text is s, or "" for a nil pointer.
func Text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// modifiers in the order macOS draws them, each with its symbol.
var modifiers = []struct{ name, glyph string }{
	{"ctrl", "⌃"}, {"alt", "⌥"}, {"shift", "⇧"}, {"cmd", "⌘"},
}

var modifierAlias = map[string]string{
	"control": "ctrl", "option": "alt", "opt": "alt", "super": "cmd", "meta": "cmd",
}

var namedKeys = map[string]string{
	"enter": "↩", "return": "↩", "esc": "⎋", "tab": "⇥", "backspace": "⌫",
	"delete": "⌦", "space": "Space", "up": "↑", "down": "↓", "left": "←",
	"right": "→", "pgup": "⇞", "pgdn": "⇟", "home": "↖", "end": "↘",
}

// Glyphs draws a binding's keys the way a Mac does: modifiers as symbols in
// macOS order, a letter after a modifier in capitals, a key sequence's keys
// apart. Rex's own spelling is kept for a key it does not name.
func Glyphs(keys []string) string {
	seqs := make([]string, 0, len(keys))
	for _, k := range keys {
		seqs = append(seqs, glyph(k))
	}
	return strings.Join(seqs, " ")
}

func glyph(k string) string {
	parts := strings.Split(k, "+")
	key := parts[len(parts)-1]
	mods := map[string]bool{}
	for _, p := range parts[:len(parts)-1] {
		if alias, ok := modifierAlias[p]; ok {
			p = alias
		}
		mods[p] = true
	}
	var b strings.Builder
	// A modifier this table does not know keeps Rex's spelling, in front.
	var other []string
	for p := range mods {
		if !isModifier(p) {
			other = append(other, p+"+")
		}
	}
	sort.Strings(other)
	b.WriteString(strings.Join(other, ""))
	for _, m := range modifiers {
		if mods[m.name] {
			b.WriteString(m.glyph)
		}
	}
	if g, ok := namedKeys[key]; ok {
		b.WriteString(g)
	} else if len([]rune(key)) == 1 && len(parts) > 1 {
		// A letter with a modifier is a capital, as on a Mac; a bare key is typed as it is.
		b.WriteString(strings.ToUpper(key))
	} else {
		b.WriteString(key)
	}
	return b.String()
}

func isModifier(name string) bool {
	for _, m := range modifiers {
		if m.name == name {
			return true
		}
	}
	return false
}
