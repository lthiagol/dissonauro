// Package rex talks to the Rex server by shelling out to the rex CLI.
package rex

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
)

// Client runs server API methods and client actions.
type Client interface {
	// Call runs `rex api call -s <session> METHOD JSON` and returns its output.
	Call(method string, args any) (json.RawMessage, error)
	// Do runs `rex -C <client> do ACTION k=v…`.
	Do(clientID, action string, args map[string]string) error
}

// CLI is the Client that execs the rex binary. The CLI finds the server by
// itself and honours REX_SERVER.
type CLI struct {
	// Session selects the session; a block id selects the session holding it,
	// and the CLI fills in session_id for every call.
	Session string
	// Bin is the rex executable; empty means "rex" on the PATH.
	Bin string
}

// NewCLI returns a CLI selecting the session that holds block.
func NewCLI(block string) *CLI { return &CLI{Session: block} }

func (c *CLI) bin() string {
	if c.Bin == "" {
		return "rex"
	}
	return c.Bin
}

func (c *CLI) Call(method string, args any) (json.RawMessage, error) {
	argv := []string{"api", "call", "-s", c.Session, method}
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
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(c.bin(), argv...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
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
