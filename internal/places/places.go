// Package places reads every server the overlay can reach into a plain tree,
// servers › sessions › windows › panes with their agents, for the navigatrs
// (docs/navigatrs.md, "Where the data comes from"). It holds no UI.
package places

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/lthiagol/dissonauro/internal/icons"
	"github.com/lthiagol/dissonauro/internal/rex"
	"github.com/lthiagol/dissonauro/internal/update"
	"github.com/lthiagol/dissonauro/internal/view"
)

// OverlayLabel is the overlay's own block label; it is never listed.
const OverlayLabel = "dz:overlay"

// HiddenPrefix starts the label of the sessions the overlay's own tools run in
// (update's dz-update-…). They are not listed: not in the navigatrs, the search
// or the session counts.
const HiddenPrefix = "dz-"

// Parallel is how many calls run at once on one server.
const Parallel = 8

// Host is a server to read: Server is the -S value (its endpoint), empty for
// this one.
type Host = update.Host

// LocalLabel names this server when there is more than one.
const LocalLabel = "local"

// Server is one server's tree. Unreachable is set when session.list did not
// answer; Err then says why. NoEndpoint is set for a host with no endpoint to
// reach it by: it is unreachable too, and never called.
type Server struct {
	Label, Endpoint string
	Unreachable     bool
	NoEndpoint      bool
	Err             string
	Sessions        []Session
}

// Session is a session and its windows, in session.view order.
type Session struct {
	ID, Label    string
	ActiveWindow string
	Windows      []Window
	// Err says why session.view failed; the session is then listed
	// without tabs.
	Err string
}

// Window is a tab and its panes: the tiled ones in layout order, then the
// floats.
type Window struct {
	ID, Label    string
	FocusedBlock string
	Panes        []Pane
}

// Pane is a block. Title is the program's title (empty when it has none or
// the call failed); Agent is nil when no agent runs in it.
type Pane struct {
	BlockID, Label, Title string
	Float                 bool
	Agent                 *Agent
}

// Agent is the first program_status record of a pane.
type Agent struct {
	State, App, Msg string
}

// Name is what a pane is called: its title, else its label.
func (p Pane) Name() string {
	if p.Title != "" {
		return p.Title
	}
	return p.Label
}

// Hosts is the servers to read besides this one: hostsFile's lines when it
// is set (DZ_HOSTS_FILE), else this server's `rex hosts list` (read only),
// the same list `update --all` uses.
func Hosts(hostsFile string, run update.RexFunc) ([]Host, error) {
	if hostsFile != "" {
		return update.HostsFromFile(hostsFile)
	}
	return update.Hosts(run)
}

// Read reads one server through c (a Client of this server; At reaches h).
// self is the overlay's own block, which is skipped. It never fails: an
// unreachable server is a Server saying so, and a failed status or title
// leaves that field empty.
func Read(c rex.Client, h Host, self string) Server {
	s := Server{Label: h.Label, Endpoint: h.Server}
	if h.NoEndpoint {
		s.Unreachable, s.NoEndpoint, s.Err = true, true, "no endpoint"
		return s
	}
	var list struct {
		Sessions []struct {
			SessionID string `json:"session_id"`
			Label     string `json:"label"`
		} `json:"sessions"`
	}
	if err := decode(c.At(h.Server, ""), "session.list", map[string]any{}, &list); err != nil {
		s.Unreachable, s.Err = true, err.Error()
		return s
	}
	shown := list.Sessions[:0]
	for _, ls := range list.Sessions {
		if !strings.HasPrefix(ls.Label, HiddenPrefix) {
			shown = append(shown, ls)
		}
	}
	list.Sessions = shown
	s.Sessions = make([]Session, len(list.Sessions))
	views := make([]*view.View, len(list.Sessions))
	sem := make(chan struct{}, Parallel)
	var wg sync.WaitGroup
	for i, ls := range list.Sessions {
		s.Sessions[i] = Session{ID: ls.SessionID, Label: ls.Label}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			// A session whose view fails is still listed, without tabs.
			raw, err := call(c.At(h.Server, ls.SessionID), "session.view", nil)
			if err != nil {
				s.Sessions[i].Err = err.Error()
				return
			}
			v, err := view.Parse(raw)
			if err != nil {
				s.Sessions[i].Err = err.Error()
				return
			}
			views[i] = v
		}()
	}
	wg.Wait()
	for i, v := range views {
		if v != nil {
			s.Sessions[i].ActiveWindow = v.ActiveWindowID
			s.Sessions[i].Windows = windows(v, self)
		}
	}
	for i := range s.Sessions {
		ss := &s.Sessions[i]
		cl := c.At(h.Server, ss.ID)
		for wi := range ss.Windows {
			for pi := range ss.Windows[wi].Panes {
				p := &ss.Windows[wi].Panes[pi]
				wg.Add(2)
				go func() {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					p.Agent = agent(cl, p.BlockID)
				}()
				go func() {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					p.Title = title(cl, p.BlockID)
				}()
			}
		}
	}
	wg.Wait()
	return s
}

// windows turns a view into windows of panes, without the overlay's block.
func windows(v *view.View, self string) []Window {
	var ws []Window
	for _, w := range v.Windows {
		win := Window{ID: w.WindowID, Label: w.Label, FocusedBlock: w.FocusedBlockID}
		add := func(b view.Block, float bool) {
			if b.BlockID == self || b.Label == OverlayLabel {
				return
			}
			win.Panes = append(win.Panes, Pane{BlockID: b.BlockID, Label: b.Label, Float: float})
		}
		if t := w.Tiled(); t != nil {
			byID := map[string]view.Block{}
			for _, b := range t.Blocks {
				byID[b.BlockID] = b
			}
			seen := map[string]bool{}
			for _, n := range t.Layout.Leaves() {
				if b, ok := byID[n.BlockID]; ok && !seen[n.BlockID] {
					seen[n.BlockID] = true
					add(b, false)
				}
			}
			// Blocks the layout does not name still exist: list them after.
			for _, b := range t.Blocks {
				if !seen[b.BlockID] {
					add(b, false)
				}
			}
		}
		for _, l := range w.Floats() {
			for _, b := range l.Blocks {
				add(b, true)
			}
		}
		ws = append(ws, win)
	}
	return ws
}

// agent is the pane's first program_status record, nil for none or a failure.
func agent(c rex.Client, block string) *Agent {
	var r struct {
		Records []struct {
			State string `json:"state"`
			App   string `json:"app"`
			Msg   string `json:"msg"`
		} `json:"records"`
	}
	if decode(c, "block.method", map[string]any{"block_id": block, "method": "program_status"}, &r) != nil || len(r.Records) == 0 {
		return nil
	}
	a := r.Records[0]
	return &Agent{State: a.State, App: a.App, Msg: a.Msg}
}

// title is the pane's title, empty for none or a failure.
func title(c rex.Client, block string) string {
	var r struct {
		Title string `json:"title"`
	}
	if decode(c, "block.method", map[string]any{"block_id": block, "method": "title"}, &r) != nil {
		return ""
	}
	return r.Title
}

func decode(c rex.Client, method string, args, out any) error {
	raw, err := call(c, method, args)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s: %v", method, err)
	}
	return nil
}

// Timeout bounds every call; a var so tests can shorten it.
var Timeout = rex.CallTimeout

// call runs one call and gives up after Timeout, whatever the Client does
// (the CLI kills its rex; a stuck call of another Client is left behind).
func call(c rex.Client, method string, args any) (json.RawMessage, error) {
	type result struct {
		raw json.RawMessage
		err error
	}
	ch := make(chan result, 1)
	go func() {
		raw, err := c.Call(method, args)
		ch <- result{raw, err}
	}()
	select {
	case r := <-ch:
		return r.raw, r.err
	case <-time.After(Timeout):
		return nil, fmt.Errorf("%s: no answer within %v", method, Timeout)
	}
}

// Tally counts agents by state, most urgent first: the states that have
// agents, each with its count.
type Tally []StateCount

type StateCount struct {
	State string
	Count int
}

// Count tallies the agents of panes; an unknown state counts as idle.
func Count(panes []Pane) Tally {
	n := make([]int, len(icons.Urgency))
	for _, p := range panes {
		if p.Agent != nil {
			n[icons.Rank(p.Agent.State)]++
		}
	}
	var t Tally
	for i, s := range icons.Urgency {
		if n[i] > 0 {
			t = append(t, StateCount{s, n[i]})
		}
	}
	return t
}

// String is the tally as drawn: `◉1 ◐2`.
func (t Tally) String() string {
	var parts []string
	for _, c := range t {
		parts = append(parts, fmt.Sprintf("%s%d", icons.State(c.State), c.Count))
	}
	return strings.Join(parts, " ")
}

// Panes is every pane of the session.
func (s Session) Panes() []Pane {
	var ps []Pane
	for _, w := range s.Windows {
		ps = append(ps, w.Panes...)
	}
	return ps
}
