package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lthiagol/dissonauro/internal/icons"
	"github.com/lthiagol/dissonauro/internal/rex"
)

// agentsModel is placesModel with more agents: the target idle, the other
// pane done with a title, play working with a msg, a pane in an unknown
// state; remote adds box's blocked agent.
func agentsModel(t *testing.T, remote bool) (*Model, *rex.Fake) {
	t.Helper()
	m, f := placesModel(t, remote)
	serveSessions(f, `{"sessions":[{"session_id":"`+s1+`","label":"two"},{"session_id":"s2","label":"play"}]}`,
		localViews, map[string]string{
			target:       `{"records":[{"state":"idle","app":"codex"}]}`,
			other:        `{"records":[{"state":"done","app":"claude-code"}]}`,
			"block:logs": `{"records":[{"state":"sleepy","app":"odd"}]}`,
			"block:play": `{"records":[{"state":"working","app":"claude-code","msg":"thinking hard"}]}`,
		})
	h := f.Handler
	f.Handler = func(session, method string, args map[string]any) (string, error, bool) {
		if method == "block.method" && args["method"] == "title" && args["block_id"] == other {
			return `{"title":"fix the bug"}`, nil, true
		}
		return h(session, method, args)
	}
	return m, f
}

// agentTexts is each row the cursor stops on, as drawn before its hint: the
// state symbol and the name.
func agentTexts(m *Model) []string {
	var out []string
	for _, r := range m.navRows() {
		if r.stop {
			out = append(out, strings.TrimSpace(icons.State(r.state)+" "+r.text))
		}
	}
	return out
}

func TestAgentsSortedByStateThenPlace(t *testing.T) {
	m, _ := agentsModel(t, true)
	run(m, press(m, "a"), nil)
	got := strings.Join(agentTexts(m), "|")
	want := "◉ claude-code|◐ claude-code|● fix the bug|○ codex|○ odd"
	if got != want {
		t.Fatalf("rows %q, want %q", got, want)
	}
	has(t, m, "› agents", "box › far › t", "thinking hard  local › play › main", "local › two › code", "unreachable")
}

func TestAgentRowsWithoutServerPartOnOneServer(t *testing.T) {
	m, _ := agentsModel(t, false)
	run(m, press(m, "a"), nil)
	has(t, m, "thinking hard  play › main", "● fix the bug  two › code", "○ codex  two › code")
	lacks(t, m, "local", "dz:overlay")
}

func TestAgentDigitAimsAndEnterJumps(t *testing.T) {
	m, f := agentsModel(t, false)
	run(m, press(m, "a"), nil)
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"app1","info":{"kind":"app"}}]}`
	if cmd := press(m, "2"); cmd != nil {
		t.Fatal("a digit must only aim")
	}
	if !strings.HasSuffix(cursorID(m), "/"+other) {
		t.Fatalf("cursor %q", cursorID(m))
	}
	if !quits(press(m, "enter")) {
		t.Fatalf("no close: %v", m.msg)
	}
	focused := false
	for _, c := range f.Calls {
		if c.Method == "session.focus_block" && c.Args["block_id"] == other {
			focused = true
		}
	}
	if !focused {
		t.Fatalf("calls %#v", f.Calls)
	}
}

func TestAgentFilterEnterJumpsWhileTyping(t *testing.T) {
	m, f := agentsModel(t, false)
	run(m, press(m, "a"), nil)
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"app1","info":{"kind":"app"}}]}`
	press(m, "/")
	typeText(m, "codex")
	if !quits(press(m, "enter")) {
		t.Fatalf("enter while typing did not jump to the best match: %v", m.msg)
	}
}

func TestAgentTapJumpsRemote(t *testing.T) {
	m, f := agentsModel(t, true)
	run(m, press(m, "a"), nil)
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"app1","info":{"kind":"app","label":"ipad"}}]}`
	tap(m, 20, lineOf(t, m, "box › far"))
	has(t, m, "ipad is not connected to box: connect it in the app", "› agents")
}

func TestAgentFilterFields(t *testing.T) {
	for q, want := range map[string]string{
		"thinking": "◐ claude-code", "codex": "○ codex|◉ claude-code", "fix the": "● fix the bug",
		"play": "◐ claude-code", "box": "◉ claude-code", "far": "◉ claude-code",
	} {
		m, _ := agentsModel(t, true)
		run(m, press(m, "a"), nil)
		press(m, "/")
		typeText(m, q)
		if got := strings.Join(agentTexts(m), "|"); got != want {
			t.Errorf("filter %q: %q, want %q", q, got, want)
		}
	}
}

func TestNoAgents(t *testing.T) {
	m, _ := placesModel(t, false)
	serveSessions(m.ctx.Client.(*rex.Fake), `{"sessions":[]}`, nil, nil)
	run(m, press(m, "a"), nil)
	has(t, m, "no agents")
}

func TestAgentsSwallowsRootKeys(t *testing.T) {
	m, f := agentsModel(t, false)
	run(m, press(m, "a"), nil)
	n, dos := len(f.Calls), len(f.Dos)
	for _, k := range []string{"b", "p", "s", "x", "h"} {
		run(m, press(m, k), nil)
	}
	if got := actingCalls(f, n); len(got) != 0 || len(f.Dos) != dos || m.layer != nil {
		t.Fatalf("root keys acted in agents: %v", got)
	}
	has(t, m, "› agents")
}

func TestRootHintsArriveAfterTheRead(t *testing.T) {
	m, _ := agentsModel(t, true)
	held := run(m, m.Init(), func(msg tea.Msg) bool { _, ok := msg.(serverMsg); return ok })
	has(t, m, "j  places", "a  agents")
	lacks(t, m, "3 sessions", "◐")
	for _, h := range held {
		m.Update(h)
	}
	has(t, m, "3 sessions", "◉1 ◐1 ●1 ○2")
	if lineOf(t, m, "a  agents") != lineOf(t, m, "j  places")+1 {
		t.Error("agents must follow places")
	}
}

func TestRootHintsEmptyWithoutAgents(t *testing.T) {
	m, f := placesModel(t, false)
	serveSessions(f, `{"sessions":[{"session_id":"s2","label":"play"}]}`, localViews, nil)
	run(m, m.Init(), nil)
	has(t, m, "1 session")
	if r := m.sections()[0].rows[1]; r.hint != "" {
		t.Fatalf("agents hint %q", r.hint)
	}
}
