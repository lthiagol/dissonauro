// Package alert is the alert float of agent alerts (docs/overlay.md, "Agent
// alerts"): one line for the oldest alert of its session. enter goes to the
// pane, esc dismisses the session's alerts.
package alert

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/lthiagol/dissonauro/internal/actions"
	"github.com/lthiagol/dissonauro/internal/icons"
	"github.com/lthiagol/dissonauro/internal/theme"
	"github.com/lthiagol/dissonauro/internal/watch"
)

// poll is how often the float reads its queue: alerts that come while it is
// open join it.
const poll = 500 * time.Millisecond

// Model is the float. Its queue is read from the state dir every poll.
type Model struct {
	ctx     *actions.Ctx
	dir     string
	session string
	queue   []watch.Queued
	// msg is an error from the last key, shown under the alert.
	msg   string
	width int
}

// New is the float for session, its queue in dir. ctx acts on the float's own
// block (Self and Target), so a jump is measured from the float.
func New(ctx *actions.Ctx, dir, session string) (*Model, error) {
	m := &Model{ctx: ctx, dir: dir, session: session}
	q, err := watch.Queue(dir, session)
	if err != nil {
		return nil, err
	}
	m.queue = q
	return m, nil
}

type tick time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(poll, func(t time.Time) tea.Msg { return tick(t) })
}

func (m *Model) Init() tea.Cmd { return tickCmd() }

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case tick:
		m.reload()
		return m, tickCmd()
	case tea.KeyMsg:
		switch msg.String() {
		case "enter":
			return m, m.enter()
		case "esc":
			return m, m.dismiss()
		case "ctrl+c":
			return m, tea.Quit
		}
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionRelease && msg.Button == tea.MouseButtonLeft {
			return m, m.enter()
		}
	}
	return m, nil
}

// reload takes the queue as the watcher left it. A queue that cannot be read
// is said on the message line; the float keeps what it had.
func (m *Model) reload() {
	q, err := watch.Queue(m.dir, m.session)
	if err != nil {
		m.msg = err.Error()
		return
	}
	m.queue = q
}

// enter goes to the oldest alert's pane, as an overlay's jump does, and takes
// that alert off the queue. With more alerts waiting the float stays open on
// the next one, in its window: it does not take the keyboard back. With none
// left it closes. A jump that fails stays open with the error.
func (m *Model) enter() tea.Cmd {
	if len(m.queue) == 0 {
		return tea.Quit
	}
	a := m.queue[0]
	o := actions.Jump(actions.Place{Session: m.session, Block: a.Block})(m.ctx, "")
	if o.Err != nil {
		m.msg = o.Err.Error()
		return nil
	}
	if o.Next == actions.Close && o.Target != "" {
		if _, err := m.ctx.Client.Call("session.focus_block", map[string]any{"block_id": o.Target}); err != nil {
			m.msg = err.Error()
			return nil
		}
	}
	if err := watch.Remove(m.dir, m.session, a.Block); err != nil {
		m.msg = err.Error()
		return nil
	}
	m.reload()
	if len(m.queue) == 0 {
		return tea.Quit
	}
	return nil
}

// dismiss drops the session's alerts and closes the float. A queue that cannot
// be cleared stays, with the error on the line.
func (m *Model) dismiss() tea.Cmd {
	if err := watch.Clear(m.dir, m.session); err != nil {
		m.msg = err.Error()
		return nil
	}
	return tea.Quit
}

// Line is the alert's text: the state's symbol, the pane's name, the state, how
// many more wait, and the keys.
func (m *Model) Line() string {
	if len(m.queue) == 0 {
		return "no alerts · esc close"
	}
	a := m.queue[0]
	sym := theme.Fg(theme.Current().StateColour(a.State)).Render(icons.State(a.State))
	more := ""
	if n := len(m.queue) - 1; n > 0 {
		more = fmt.Sprintf(" (+%d)", n)
	}
	return fmt.Sprintf("%s %s is %s%s · enter go · esc dismiss", sym, a.Title, a.State, more)
}

func (m *Model) View() string {
	lines := []string{m.Line()}
	if m.msg != "" {
		lines = append(lines, theme.Fg(theme.Current().Error).Render(m.msg))
	}
	text := strings.Join(lines, "\n")
	// The size is not known before the first WindowSizeMsg: no wrapping yet.
	if m.width >= 1 {
		text = lipgloss.NewStyle().Width(m.width).Render(text)
	}
	// The float is painted with the palette's base colour, as the overlay is.
	var painted []string
	for _, l := range strings.Split(text, "\n") {
		painted = append(painted, theme.Current().Paint(l))
	}
	return strings.Join(painted, "\n")
}
