// Package rex talks to the Rex server by shelling out to the rex CLI.
package rex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// Client runs server API methods and client actions.
type Client interface {
	// Call runs `rex api call -s <session> METHOD JSON` and returns its output.
	Call(method string, args any) (json.RawMessage, error)
	// Do runs `rex -C <client> do ACTION k=v…`.
	Do(clientID, action string, args map[string]string) error
	// At is a Client on another server (a host's label or an endpoint, as
	// `rex -S` takes it; empty is this one) and session (empty: none, for
	// server-wide methods). Its calls give up after CallTimeout.
	At(server, session string) Client
}

// CallTimeout bounds each call of a Client made by At: a server that does not
// answer must not hold up the others (docs/navigatrs.md).
const CallTimeout = 3 * time.Second

// CLI is the Client that execs the rex binary. The CLI finds the server by
// itself and honours REX_SERVER.
type CLI struct {
	// Session selects the session; a block id selects the session holding it,
	// and the CLI fills in session_id for every call.
	Session string
	// Bin is the rex executable; empty means "rex" on the PATH.
	Bin string
	// Server is the -S value; empty lets the CLI find the server by itself.
	Server string
	// Timeout, when set, kills a call that takes longer.
	Timeout time.Duration
	// Ctx, when set, kills a call when it is done (the watcher's SIGTERM).
	Ctx context.Context
	// NoAutostart runs every call with --autostart=false, so a call never
	// starts a server: a stopped one is an error. At does not carry it, so
	// calls on other servers keep rex's default.
	NoAutostart bool
}

// NewCLI returns a CLI selecting the session that holds block.
func NewCLI(block string) *CLI { return &CLI{Session: block} }

func (c *CLI) bin() string {
	if c.Bin == "" {
		return "rex"
	}
	return c.Bin
}

func (c *CLI) At(server, session string) Client {
	return &CLI{Session: session, Bin: c.Bin, Server: server, Timeout: CallTimeout}
}

func (c *CLI) Call(method string, args any) (json.RawMessage, error) {
	argv := []string{"api", "call"}
	if c.Session != "" {
		argv = append(argv, "-s", c.Session)
	}
	argv = append(argv, method)
	if args != nil {
		js, err := json.Marshal(args)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", method, err)
		}
		argv = append(argv, string(js))
	}
	out, err := c.run(argv)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", method, err)
	}
	return json.RawMessage(out), nil
}

func (c *CLI) Do(clientID, action string, args map[string]string) error {
	argv := []string{"-C", clientID, "do", action}
	argv = append(argv, KeyValues(args)...)
	if _, err := c.run(argv); err != nil {
		return fmt.Errorf("%s: %v", action, err)
	}
	return nil
}

// KeyValues turns args into sorted k=v words, so the command line is stable.
func KeyValues(args map[string]string) []string {
	kv := make([]string, 0, len(args))
	for k, v := range args {
		kv = append(kv, k+"="+v)
	}
	sort.Strings(kv)
	return kv
}

func (c *CLI) run(argv []string) ([]byte, error) {
	if c.Server != "" {
		argv = append([]string{"-S", c.Server}, argv...)
	}
	if c.NoAutostart {
		argv = append([]string{"--autostart=false"}, argv...)
	}
	ctx := c.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if c.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.Timeout)
		defer cancel()
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, c.bin(), argv...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("no answer within %v", c.Timeout)
		}
		if ctx.Err() == context.Canceled {
			return nil, errors.New("stopped")
		}
		if msg := OneLine(stderr.String()); msg != "" {
			return nil, errors.New(msg)
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}

// OneLine squeezes the CLI's stderr into one readable line: the "Error: "
// prefix goes, and the lines are joined.
func OneLine(s string) string {
	var parts []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "Error:"))
		if l != "" {
			parts = append(parts, l)
		}
	}
	return strings.Join(parts, "; ")
}
