package update

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"

	"github.com/lthiagol/dissonauro/internal/rex"
)

// HiddenPrefix starts the label of the sessions update runs in. The overlay
// does not list them: not in the navigatrs, the search, the session counts or
// the 1–9 numbers (docs/navigatrs.md).
const HiddenPrefix = "dz-update-"

// InstallLine is the one-liner that bootstraps a server without dissonauro.
const InstallLine = "curl -fsSL " + BaseURL + "/latest/download/install.sh | sh"

// Host is one server `update --all` visits. Server is the -S value, the
// host's endpoint; empty means this machine's own server. NoEndpoint marks a
// listed host with no endpoint to reach it by: it is reported, not visited.
type Host struct {
	Label, Server string
	NoEndpoint    bool
}

// RexFunc runs the rex CLI with args. It returns stdout even when rex fails
// (wait --json prints the child's exit there), and the error as one line.
type RexFunc func(args ...string) ([]byte, error)

// AllOptions is what `update --all` acts on.
type AllOptions struct {
	Rex RexFunc
	// Args go after `dissonauro update` on each host (--check, --force).
	Args []string
	// Env is forwarded to each host's command as NAME=VALUE (DZ_BASE_URL,
	// which only tests set).
	Env []string
	Out io.Writer
	// cleanup is set by All.
	cleanup *cleanup
	// Local is the -S value of the local server: REX_SERVER when it is set,
	// else empty for the default one.
	Local string
	// HostsFile, when set, replaces `rex hosts list`: one "label endpoint"
	// per line. Tests use it, because the hosts list is the user's own and
	// shared by all their devices.
	HostsFile string
	// Interrupt, when it delivers, kills the session being used and calls
	// Exit(130), so an interrupted run leaves nothing behind.
	Interrupt <-chan os.Signal
	Exit      func(int)
	// Label names this run's throwaway sessions. It is unique, so a session
	// can be killed by it even when rex new's reply never came. All sets it.
	Label string
}

// All updates every host in turn and prints one line per host. Hosts are
// independent: only failing to list them is an error.
func All(o AllOptions) error {
	hosts, err := Others(o.HostsFile, o.Rex, o.Local)
	if err != nil {
		return err
	}
	hosts = append([]Host{{Label: "local", Server: o.Local}}, hosts...)
	if o.Label == "" {
		o.Label = fmt.Sprintf("%s%d-%x", HiddenPrefix, os.Getpid(), rand.Uint32())
	}
	o.cleanup = &cleanup{}
	if o.Interrupt != nil {
		done := make(chan struct{})
		defer close(done)
		go func() {
			select {
			case <-o.Interrupt:
				o.cleanup.run()
				o.Exit(130)
			case <-done:
			}
		}()
	}
	for _, h := range hosts {
		if h.NoEndpoint {
			fmt.Fprintf(o.Out, "%s: no endpoint\n", h.Label)
			continue
		}
		fmt.Fprintf(o.Out, "%s: %s\n", h.Label, UpdateHost(o, h))
	}
	return nil
}

// cleanup holds what kills the session being used now, for an interrupt.
type cleanup struct {
	mu sync.Mutex
	fn func()
}

// creating holds the lock while a session is being created, so an interrupt
// waits until its kill is known; created(fn) records the kill and lets go.
func (c *cleanup) creating() { c.mu.Lock() }

func (c *cleanup) created(fn func()) {
	c.fn = fn
	c.mu.Unlock()
}

// done forgets the kill once it has run.
func (c *cleanup) done() {
	c.mu.Lock()
	c.fn = nil
	c.mu.Unlock()
}

// run calls the pending kill once and holds the lock, so a run in progress
// cannot create another session after it.
func (c *cleanup) run() {
	c.mu.Lock()
	if c.fn != nil {
		c.fn()
		c.fn = nil
	}
}

// HostsFromFile reads "label endpoint" lines; blank and # lines are skipped.
func HostsFromFile(path string) ([]Host, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read the hosts file: %v", err)
	}
	var hosts []Host
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		if len(f) != 2 {
			return nil, fmt.Errorf("hosts file: want \"label endpoint\", got %q", l)
		}
		hosts = append(hosts, Host{Label: f[0], Server: f[1]})
	}
	return hosts, nil
}

// Others is the hosts this server's update --all and the navigatrs visit: the
// lines of hostsFile when it is set (DZ_HOSTS_FILE, tests only), else every
// host `rex hosts list` has (read only). A host is reached by its endpoint
// (Reach), not its label: a label is looked up in the hosts list and, when it
// is not there, resolved by DNS. The host that is this server is left out
// (Self); localServer is REX_SERVER, "" for the default server.
func Others(hostsFile string, run RexFunc, localServer string) ([]Host, error) {
	if hostsFile != "" {
		hosts, err := HostsFromFile(hostsFile)
		if err != nil {
			return nil, err
		}
		var others []Host
		for _, h := range hosts {
			if !Self("", []string{h.Server}, "", localServer) {
				others = append(others, h)
			}
		}
		return others, nil
	}
	entries, err := listHosts(run)
	if err != nil {
		return nil, err
	}
	var localID string
	if len(entries) > 0 {
		localID = LocalHostID(run)
	}
	var hosts []Host
	for _, e := range entries {
		// With REX_SERVER unset this machine's own server is the local one, so
		// the list's this_machine mark counts. With it set, this_machine is the
		// CLI's machine, which need not be REX_SERVER's server: not used.
		if (e.ThisMachine && localServer == "") || Self(e.HostID, e.Endpoints, localID, localServer) {
			continue
		}
		if r := Reach(e.Endpoints); r != "" {
			hosts = append(hosts, Host{Label: e.Label, Server: r})
		} else {
			hosts = append(hosts, Host{Label: e.Label, NoEndpoint: true})
		}
	}
	return hosts, nil
}

// listed is one host of `rex hosts list --json`.
type listed struct {
	Label       string
	Endpoints   []string
	HostID      string
	ThisMachine bool
}

// listHosts reads `rex hosts list --json`; a host with no label is skipped.
func listHosts(run RexFunc) ([]listed, error) {
	out, err := run("hosts", "list", "--json")
	if err != nil {
		return nil, fmt.Errorf("cannot list the hosts: %v", err)
	}
	// "home" is this machine's own server, which All adds as "local".
	var list struct {
		Hosts []struct {
			Label       string   `json:"label"`
			Endpoints   []string `json:"endpoints"`
			HostID      string   `json:"host_id"`
			ThisMachine bool     `json:"this_machine"`
		} `json:"hosts"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, fmt.Errorf("cannot read rex hosts list: %v", err)
	}
	var hosts []listed
	for _, h := range list.Hosts {
		if h.Label != "" {
			hosts = append(hosts, listed{Label: h.Label, Endpoints: h.Endpoints, HostID: h.HostID, ThisMachine: h.ThisMachine})
		}
	}
	return hosts, nil
}

// LocalHostID is the host_id this server reports in server.status, "" when it
// cannot be read (a stopped server, say). Without it a host that is this server
// is found by its endpoint only.
func LocalHostID(run RexFunc) string {
	out, err := run("--autostart=false", "api", "call", "server.status")
	if err != nil {
		return ""
	}
	var st struct {
		HostID string `json:"host_id"`
	}
	if json.Unmarshal(out, &st) != nil {
		return ""
	}
	return st.HostID
}

// Self tells whether a host of a hosts list is this server, the test hosts
// sync uses too (docs/distribution.md): its host_id is localID (what
// server.status reports here), or one of its endpoints is localServer
// (REX_SERVER). An empty localID or localServer matches nothing.
func Self(hostID string, endpoints []string, localID, localServer string) bool {
	return (localID != "" && hostID == localID) || (localServer != "" && slices.Contains(endpoints, localServer))
}

// Reach is the -S value that reaches a host with these endpoints: the first
// one, since rex takes one address per -S. "" when there is none.
func Reach(endpoints []string) string {
	if len(endpoints) == 0 {
		return ""
	}
	return endpoints[0]
}

// UpdateHost runs `dissonauro update` on h in a session of its own, which no
// client shows, waits for its exit, reads its screen and kills the session,
// so nothing is left behind. It returns the host's line.
func UpdateHost(o AllOptions, h Host) string {
	x := func(args ...string) ([]byte, error) {
		pre := []string{"--autostart=false"}
		if h.Server != "" {
			pre = append(pre, "-S", h.Server)
		}
		return o.Rex(append(pre, args...)...)
	}
	// --keep-open keeps the screen after the exit, for wait and capture.
	if o.Label == "" {
		o.Label = HiddenPrefix + "run"
	}
	argv := []string{"new", o.Label, "--keep-open", "--json"}
	for _, e := range o.Env {
		argv = append(argv, "--env", e)
	}
	argv = append(argv, "--", "dissonauro", "update")
	if o.cleanup == nil {
		o.cleanup = &cleanup{}
	}
	// kill closes the session by its label; "" when it is closed or was
	// never made, else why it could not be closed.
	kill := func() string {
		if _, err := x("kill", o.Label); err != nil && !strings.Contains(err.Error(), "not found") {
			return fmt.Sprintf("; could not close session %s: %v", o.Label, err)
		}
		return ""
	}
	o.cleanup.creating()
	out, err := x(append(argv, o.Args...)...)
	if err != nil && Unreachable(err.Error()) {
		o.cleanup.created(nil)
		return "unreachable"
	}
	// From here a session may exist, also when new's reply was lost: an
	// interrupt, and every return, kill it by its label.
	// An interrupt cannot return a line, so a failed kill goes to stderr.
	o.cleanup.created(func() {
		if m := kill(); m != "" {
			fmt.Fprintf(os.Stderr, "%s: interrupted%s\n", h.Label, m)
		}
	})
	line := func(s string) string {
		s += kill()
		o.cleanup.done()
		return s
	}
	if err != nil {
		return line("failed: " + err.Error())
	}
	var created struct {
		InitialWindows []struct {
			BlockIDs []string `json:"block_ids"`
		} `json:"initial_windows"`
	}
	if err := json.Unmarshal(out, &created); err != nil || len(created.InitialWindows) == 0 || len(created.InitialWindows[0].BlockIDs) == 0 {
		return line("failed: cannot read what rex new created")
	}
	block := created.InitialWindows[0].BlockIDs[0]

	out, err = x("wait", block, "--json")
	var exited struct {
		ExitCode *int `json:"exit_code"`
	}
	if jerr := json.Unmarshal(out, &exited); jerr != nil || exited.ExitCode == nil {
		if err != nil {
			return line("failed: " + err.Error())
		}
		return line("failed: cannot read the exit status")
	}
	screen, err := x("capture", "-b", block, "--trim", "--unwrap")
	if err != nil {
		return line("failed: " + err.Error())
	}
	return line(Classify(*exited.ExitCode, string(screen)))
}

var (
	updatedRe = regexp.MustCompile(`^updated \S+ → (\S+)$`)
	alreadyRe = regexp.MustCompile(`^already at (\S+)$`)
)

// Classify turns a host's `dissonauro update` exit status and screen into its
// line. 127 is the shell's "command not found".
func Classify(exit int, screen string) string {
	if exit == 127 {
		return "not installed: run " + InstallLine + " there"
	}
	var last string
	for _, l := range strings.Split(screen, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		last = l
		if exit != 0 {
			continue
		}
		if m := updatedRe.FindStringSubmatch(l); m != nil {
			return "updated to " + m[1]
		}
		if m := alreadyRe.FindStringSubmatch(l); m != nil {
			return "already " + m[1]
		}
	}
	if exit != 0 {
		if last == "" {
			last = fmt.Sprintf("exit status %d", exit)
		}
		return "failed: " + strings.TrimPrefix(last, "dissonauro update: ")
	}
	return last
}

// Unreachable tells a server that does not answer from other rex errors.
func Unreachable(msg string) bool {
	for _, s := range []string{"could not be reached", "unreachable", "no Rex server is running"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

// CLIRex runs the rex binary. A run without -S reaches the server rex finds
// by itself (REX_SERVER, else this machine's own).
func CLIRex(args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.Command("rex", args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// A process group of its own: the terminal's Ctrl-C reaches only
	// dissonauro, which then closes the session instead of rex dying midway.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Run(); err != nil {
		if msg := rex.OneLine(stderr.String()); msg != "" {
			return stdout.Bytes(), errors.New(msg)
		}
		return stdout.Bytes(), err
	}
	return stdout.Bytes(), nil
}
