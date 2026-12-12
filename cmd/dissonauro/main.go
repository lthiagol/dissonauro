// Command dissonauro is the overlay that the Lua launcher opens in a float.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lthiagol/dissonauro/internal/actions"
	"github.com/lthiagol/dissonauro/internal/alert"
	"github.com/lthiagol/dissonauro/internal/history"
	"github.com/lthiagol/dissonauro/internal/hostsync"
	"github.com/lthiagol/dissonauro/internal/icons"
	"github.com/lthiagol/dissonauro/internal/keys"
	"github.com/lthiagol/dissonauro/internal/layers"
	"github.com/lthiagol/dissonauro/internal/layouts"
	"github.com/lthiagol/dissonauro/internal/places"
	"github.com/lthiagol/dissonauro/internal/rex"
	"github.com/lthiagol/dissonauro/internal/setup"
	"github.com/lthiagol/dissonauro/internal/theme"
	"github.com/lthiagol/dissonauro/internal/ui"
	"github.com/lthiagol/dissonauro/internal/update"
	"github.com/lthiagol/dissonauro/internal/view"
	"github.com/lthiagol/dissonauro/internal/watch"
)

// version is set at build time with -ldflags "-X main.version=…".
var version = "dev"

const usage = `usage: dissonauro overlay --target BLOCK [--launcher-version V] [--icons nerd|plain] [--theme macchiato|terminal] [--style panel|bar]
       dissonauro install [--config-dir DIR] [--no-reload]
       dissonauro uninstall [--config-dir DIR] [--no-reload]
       dissonauro update [--check] [--force] [--config-dir DIR] [--no-reload]
       dissonauro update --all [--check] [--force] [--hosts-file FILE]
       dissonauro hosts sync [--dry-run] [--prune] [--hosts-file FILE]
       dissonauro watch [--on blocked,done] [--theme T] [--icons I] | --start | --stop | --status
       dissonauro version`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	switch os.Args[1] {
	case "version":
		fmt.Println(version)
	case "overlay":
		os.Exit(overlay(os.Args[2:]))
	case "install":
		os.Exit(runSetup("install", setup.Install, os.Args[2:]))
	case "uninstall":
		os.Exit(runSetup("uninstall", setup.Uninstall, os.Args[2:]))
	case "update":
		os.Exit(runUpdate(os.Args[2:]))
	case "hosts":
		os.Exit(runHosts(os.Args[2:]))
	case "watch":
		os.Exit(runWatch(os.Args[2:]))
	case "alert":
		os.Exit(runAlert(os.Args[2:]))
	default:
		fmt.Fprintf(os.Stderr, "dissonauro: unknown subcommand %q\n%s\n", os.Args[1], usage)
		os.Exit(2)
	}
}

// overlay runs the TUI on the target block. Its errors wait for a key: the
// float closes as soon as the program exits, which would hide them.
func overlay(args []string) int {
	fs := flag.NewFlagSet("overlay", flag.ContinueOnError)
	target := fs.String("target", "", "the block the overlay acts on")
	launcher := fs.String("launcher-version", "", "the version of the Lua launcher that opened the overlay")
	iconsFlag := fs.String("icons", "", "icon set: nerd (Nerd Font, the default) or plain; else $DZ_ICONS")
	themeFlag := fs.String("theme", "", "palette: macchiato (Catppuccin, the default) or terminal (the terminal's colours); else $DZ_THEME")
	styleFlag := fs.String("style", "", "overlay style: panel (the default) or bar (a thin float along the bottom); else $DZ_STYLE")
	if err := fs.Parse(args); err != nil {
		return fail(err.Error())
	}
	if err := useIcons(*iconsFlag, os.Getenv("DZ_ICONS")); err != nil {
		return fail("dissonauro overlay: " + err.Error())
	}
	if err := useTheme(*themeFlag, os.Getenv("DZ_THEME")); err != nil {
		return fail("dissonauro overlay: " + err.Error())
	}
	style, err := useStyle(*styleFlag, os.Getenv("DZ_STYLE"))
	if err != nil {
		return fail("dissonauro overlay: " + err.Error())
	}
	var barBounds []float64
	if style == "bar" {
		barBounds, err = parseBarBounds(os.Getenv("DZ_BAR_BOUNDS"))
		if err != nil {
			return fail("dissonauro overlay: " + err.Error())
		}
	}
	if *target == "" {
		return fail("dissonauro overlay: --target BLOCK is required")
	}
	client := rex.NewCLI(*target)
	raw, err := client.Call("session.view", nil)
	if err != nil {
		return fail(err.Error())
	}
	v, err := view.Parse(raw)
	if err != nil {
		return fail(err.Error())
	}
	// The last place (docs/overlay.md, "Last place") is kept on this server.
	dir, err := history.DefaultDir()
	if err != nil {
		return fail("dissonauro overlay: " + err.Error())
	}
	stateDir, historyNote := lastPlaceDir(dir)
	// The layouts file is read by the sessions layer (docs/layouts.md).
	layoutsFile, err := layouts.Path()
	if err != nil {
		return fail("dissonauro overlay: " + err.Error())
	}
	// The alerts row starts and stops the watcher (docs/overlay.md, "Agent alerts");
	// the watcher and its alert floats draw with the overlay's look.
	alerts, err := alertControl(dir, pick(*themeFlag, os.Getenv("DZ_THEME"), defaultTheme), pick(*iconsFlag, os.Getenv("DZ_ICONS"), defaultIcons))
	if err != nil {
		return fail("dissonauro overlay: " + err.Error())
	}
	ctx := &actions.Ctx{Client: client, Target: *target, Self: os.Getenv("REX_BLOCK"), StateDir: stateDir, LayoutsFile: layoutsFile, Alerts: alerts}
	m := ui.New(ctx, layers.NewRoot(layers.Tools(exec.LookPath), alerts.On), v)
	m.Note(joinNotes(ui.VersionMismatch(*launcher, version), historyNote))
	// The launcher sets DZ_PASSTHROUGH=ctrl+a when the leader is ctrl+a, so
	// a ctrl+a pressed in the overlay reaches the target (docs/overlay.md).
	m.PassCtrlA = os.Getenv("DZ_PASSTHROUGH") == "ctrl+a"
	// --style bar draws the overlay as a thin float along the bottom (ui/bar.go).
	m.Bar = style == "bar"
	m.BarBounds = barBounds
	// The launcher passes the app's keymap in DZ_KEYMAP when the app has one
	// (docs/overlay.md, "Native keys"); anything else is ignored.
	m.AppKeymap = keys.FromApp(os.Getenv("DZ_KEYMAP"))
	// The navigatrs read this server's hosts list, or DZ_HOSTS_FILE (tests).
	hostsFile := os.Getenv("DZ_HOSTS_FILE")
	m.Hosts = func() ([]places.Host, error) {
		return places.Hosts(hostsFile, update.CLIRex, os.Getenv("REX_SERVER"))
	}
	if _, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "dissonauro:", err)
		return 1
	}
	return 0
}

// lastPlaceDir is dir when the last place can be kept there. When it cannot,
// the overlay runs with history off, and the note says why: it is shown once,
// at start, since a move that failed to save would leave its overlay open in
// the place it left (docs/overlay.md, "Last place").
func lastPlaceDir(dir string) (string, string) {
	if err := history.Check(dir); err != nil {
		return "", "could not save the last place, so it is off for this run: " + err.Error()
	}
	return dir, ""
}

// joinNotes is the message line for two notes, either of which may be empty.
func joinNotes(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + "; " + b
}

// The look when neither the flag nor the environment names one.
const (
	defaultIcons = "nerd"
	defaultTheme = "macchiato"
)

// useIcons chooses the icon set: the --icons flag, else DZ_ICONS, else nerd.
func useIcons(flagValue, env string) error {
	return icons.Use(pick(flagValue, env, defaultIcons))
}

// useTheme chooses the palette: the --theme flag, else DZ_THEME, else macchiato.
func useTheme(flagValue, env string) error {
	return theme.Use(pick(flagValue, env, defaultTheme))
}

// pick is the flag's value, else the environment's, else def.
func pick(flagValue, env, def string) string {
	switch {
	case flagValue != "":
		return flagValue
	case env != "":
		return env
	}
	return def
}

// useStyle chooses the overlay style: the --style flag, else DZ_STYLE, else panel.
func useStyle(flagValue, env string) (string, error) {
	name := flagValue
	if name == "" {
		name = env
	}
	if name == "" {
		name = "panel"
	}
	if name != "panel" && name != "bar" {
		return "", fmt.Errorf("unknown style %q (want panel or bar)", name)
	}
	return name, nil
}

// parseBarBounds reads the bar's bounds from DZ_BAR_BOUNDS, "x,y,w,h" as the
// launcher sets it from bar_height. Empty is none: the overlay takes its
// default bar.
func parseBarBounds(env string) ([]float64, error) {
	if env == "" {
		return nil, nil
	}
	parts := strings.Split(env, ",")
	if len(parts) != 4 {
		return nil, fmt.Errorf("DZ_BAR_BOUNDS wants x,y,w,h, got %q", env)
	}
	out := make([]float64, len(parts))
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("DZ_BAR_BOUNDS wants x,y,w,h, got %q", env)
		}
		out[i] = v
	}
	if out[3] <= 0 {
		return nil, fmt.Errorf("DZ_BAR_BOUNDS has no height: %q", env)
	}
	return out, nil
}

// runSetup runs install or uninstall on the config dir. Errors go to stderr
// as one line: these run in a terminal, not a float.
func runSetup(name string, do func(setup.Options) error, args []string) int {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	dir := fs.String("config-dir", "", "Rex's config dir (default: $REX_CONFIG's dir, else $XDG_CONFIG_HOME/rex, else ~/.config/rex)")
	noReload := fs.Bool("no-reload", os.Getenv("DZ_NO_RELOAD") == "1", "do not run rex config reload")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	o := setup.Options{Dir: *dir, Version: version, Out: os.Stdout}
	if o.Dir == "" {
		d, err := setup.DefaultDir()
		if err != nil {
			fmt.Fprintf(os.Stderr, "dissonauro %s: %v\n", name, err)
			return 1
		}
		o.Dir = d
	}
	if !*noReload {
		o.Reload = reloadRex
	}
	if err := do(o); err != nil {
		fmt.Fprintf(os.Stderr, "dissonauro %s: %v\n", name, err)
		return 1
	}
	return 0
}

// runUpdate replaces this binary with the latest release, then runs the new
// binary's install with the same --config-dir/--no-reload so the Lua follows.
// DZ_BASE_URL points it at another releases tree; only tests set it.
func runUpdate(args []string) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	check := fs.Bool("check", false, "only say whether a newer release exists")
	force := fs.Bool("force", false, "update a dev build too")
	dir := fs.String("config-dir", "", "forwarded to install")
	noReload := fs.Bool("no-reload", os.Getenv("DZ_NO_RELOAD") == "1", "forwarded to install")
	all := fs.Bool("all", false, "update this server and every host in rex hosts list")
	hostsFile := fs.String("hosts-file", os.Getenv("DZ_HOSTS_FILE"), `with --all: "label endpoint" lines instead of rex hosts list`)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *all {
		return runUpdateAll(*check, *force, *noReload, *dir, *hostsFile)
	}
	o := update.Options{BaseURL: os.Getenv("DZ_BASE_URL"), Version: version, Check: *check, Force: *force}
	if *dir != "" {
		o.InstallArgs = append(o.InstallArgs, "--config-dir", *dir)
	}
	if *noReload {
		o.InstallArgs = append(o.InstallArgs, "--no-reload")
	}
	if err := update.Run(o); err != nil {
		fmt.Fprintln(os.Stderr, "dissonauro update:", err)
		return 1
	}
	return 0
}

// alertControl is the agent alerts watcher of this server, in the state dir
// dir, drawing its alert floats with the look named (themeName, iconsName). It
// runs this binary, so the path is the one running now; it reaches the same
// server as this process, because it inherits REX_SERVER.
func alertControl(dir, themeName, iconsName string) (*watch.Control, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return &watch.Control{Dir: dir, Exe: exe, Theme: themeName, Icons: iconsName}, nil
}

// runWatch runs the agent alerts watcher in the foreground (docs/overlay.md,
// "Agent alerts"), or with --start, --stop or --status, controls the one the
// server runs in the background.
func runWatch(args []string) int {
	fs := flag.NewFlagSet("watch", flag.ContinueOnError)
	on := fs.String("on", "blocked", "states that alert, comma-separated: blocked, error, working, done, idle")
	start := fs.Bool("start", false, "start the watcher on this server, unless it runs")
	stop := fs.Bool("stop", false, "stop the watcher on this server")
	status := fs.Bool("status", false, "say whether the watcher runs on this server")
	stateDir := fs.String("state-dir", "", "the state dir (default: the overlay's)")
	themeFlag := fs.String("theme", "", "palette of the alert floats: macchiato or terminal; else $DZ_THEME")
	iconsFlag := fs.String("icons", "", "icon set of the alert floats: nerd or plain; else $DZ_ICONS")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	states, err := parseStates(*on)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dissonauro watch:", err)
		return 2
	}
	if err := useTheme(*themeFlag, os.Getenv("DZ_THEME")); err != nil {
		fmt.Fprintln(os.Stderr, "dissonauro watch:", err)
		return 2
	}
	if err := useIcons(*iconsFlag, os.Getenv("DZ_ICONS")); err != nil {
		fmt.Fprintln(os.Stderr, "dissonauro watch:", err)
		return 2
	}
	dir := *stateDir
	if dir == "" {
		if dir, err = history.DefaultDir(); err != nil {
			fmt.Fprintln(os.Stderr, "dissonauro watch:", err)
			return 1
		}
	}
	c, err := alertControl(dir, pick(*themeFlag, os.Getenv("DZ_THEME"), defaultTheme), pick(*iconsFlag, os.Getenv("DZ_ICONS"), defaultIcons))
	if err != nil {
		fmt.Fprintln(os.Stderr, "dissonauro watch:", err)
		return 1
	}
	c.States = states
	switch {
	case *start:
		return watchResult(c.Start(), "agent alerts on", "dissonauro watch")
	case *stop:
		return watchResult(c.Stop(), "agent alerts off", "dissonauro watch")
	case *status:
		if !c.On() {
			fmt.Println("off")
		} else if pid := watch.Pid(dir); pid > 0 {
			fmt.Printf("on (pid %d)\n", pid)
		} else {
			fmt.Println("on")
		}
		return 0
	}
	return watchForeground(dir, states, c.Theme, c.Icons)
}

// watchResult says what a control did, or its error, and returns the status.
func watchResult(err error, said, cmd string) int {
	if err != nil {
		fmt.Fprintln(os.Stderr, cmd+":", err)
		return 1
	}
	fmt.Println(said)
	return 0
}

// watchForeground is the watcher itself: it runs until it is signalled (SIGTERM,
// as --stop sends). REX_SERVER, when it is set, is the server every call and the
// events go to. Its alert floats draw with the look named (themeName, iconsName).
func watchForeground(dir string, states []string, themeName, iconsName string) int {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "dissonauro watch:", err)
		return 1
	}
	env := map[string]string{}
	if s := os.Getenv("REX_SERVER"); s != "" {
		env["REX_SERVER"] = s
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	n := &watch.Notifier{
		Client: watch.Clients(ctx),
		Dir:    dir,
		Exe:    exe,
		Env:    env,
		Theme:  themeName,
		Icons:  iconsName,
		Log:    os.Stderr,
	}
	err = watch.Run(watch.RunOptions{Ctx: ctx, Dir: dir, States: states, Notifier: n, Log: os.Stderr})
	if err != nil {
		fmt.Fprintln(os.Stderr, "dissonauro watch:", err)
		return 1
	}
	return 0
}

// parseStates reads --on: the states that alert, each one a known state.
func parseStates(s string) ([]string, error) {
	known := map[string]bool{"working": true, "blocked": true, "done": true, "idle": true, "error": true}
	var out []string
	for _, f := range strings.Split(s, ",") {
		f = strings.TrimSpace(f)
		if !known[f] {
			return nil, fmt.Errorf("unknown state %q (want blocked, error, working, done or idle)", f)
		}
		out = append(out, f)
	}
	return out, nil
}

// alertCtx is the alert float's context: its jumps go from the float's own
// block. It has no StateDir, so a jump keeps no last place: the float is not a
// place the user left, and recording it would overwrite the overlay's last.json
// (docs/overlay.md, "Agent alerts").
func alertCtx(client rex.Client, self string) *actions.Ctx {
	return &actions.Ctx{Client: client, Target: self, Self: self}
}

// runAlert is the alert float (watch.Notifier): the oldest alert of its
// session, with enter to go to it and esc to dismiss. It runs in the float's
// own block, so REX_BLOCK is the float.
func runAlert(args []string) int {
	fs := flag.NewFlagSet("alert", flag.ContinueOnError)
	session := fs.String("session", "", "the session whose alerts it shows")
	stateDir := fs.String("state-dir", "", "the state dir of the queues")
	themeFlag := fs.String("theme", "", "palette: macchiato or terminal; else $DZ_THEME")
	iconsFlag := fs.String("icons", "", "icon set: nerd or plain; else $DZ_ICONS")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	self := os.Getenv("REX_BLOCK")
	if *session == "" || *stateDir == "" || self == "" {
		return fail("dissonauro alert: --session, --state-dir and REX_BLOCK are required")
	}
	// The look is the watcher's, passed on by the watcher (watch.Notifier).
	if err := useTheme(*themeFlag, os.Getenv("DZ_THEME")); err != nil {
		return fail("dissonauro alert: " + err.Error())
	}
	if err := useIcons(*iconsFlag, os.Getenv("DZ_ICONS")); err != nil {
		return fail("dissonauro alert: " + err.Error())
	}
	m, err := alert.New(alertCtx(rex.NewCLI(self), self), *stateDir, *session)
	if err != nil {
		return fail("dissonauro alert: " + err.Error())
	}
	if _, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "dissonauro:", err)
		return 1
	}
	return 0
}

// runHosts runs `dissonauro hosts sync`, which copies this server's hosts list
// to every server in it, one line each. DZ_HOSTS_FILE replaces the list, as it
// does for update --all; only tests set it.
func runHosts(args []string) int {
	if len(args) == 0 || args[0] != "sync" {
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	fs := flag.NewFlagSet("hosts sync", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "print what would change; write nothing")
	prune := fs.Bool("prune", false, "also remove the hosts a host has that this server's list does not name")
	hostsFile := fs.String("hosts-file", os.Getenv("DZ_HOSTS_FILE"), `"label endpoint" lines instead of rex hosts list`)
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	// This server is read, never started: a stopped one is an error, as
	// update --all reads it.
	local := rex.NewCLI("")
	local.NoAutostart = true
	o := hostsync.Options{Local: local, LocalServer: os.Getenv("REX_SERVER"), HostsFile: *hostsFile, DryRun: *dryRun, Prune: *prune, Out: os.Stdout}
	if err := hostsync.Sync(o); err != nil {
		fmt.Fprintln(os.Stderr, "dissonauro hosts sync:", err)
		return 1
	}
	return 0
}

// runUpdateAll runs `dissonauro update` on every Rex host, one line each.
// DZ_BASE_URL goes along to each host, so tests reach their fake releases.
// The local server is the one REX_SERVER names, else the default one. An
// interrupt kills the session in use before exiting.
func runUpdateAll(check, force, noReload bool, dir, hostsFile string) int {
	o, err := allOptions(check, force, noReload, dir, hostsFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dissonauro update:", err)
		return 2
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	o.Interrupt, o.Exit = sig, os.Exit
	if err := update.All(o); err != nil {
		fmt.Fprintln(os.Stderr, "dissonauro update:", err)
		return 1
	}
	return 0
}

// allOptions turns update's flags into what --all does on each host.
// --config-dir names a directory on this machine, which means nothing on the
// others, so it is refused; --no-reload goes along as DZ_NO_RELOAD=1.
func allOptions(check, force, noReload bool, dir, hostsFile string) (update.AllOptions, error) {
	o := update.AllOptions{Rex: update.CLIRex, Out: os.Stdout, Local: os.Getenv("REX_SERVER"), HostsFile: hostsFile}
	if dir != "" {
		return o, errors.New("--config-dir cannot be used with --all")
	}
	if check {
		o.Args = append(o.Args, "--check")
	}
	if force {
		o.Args = append(o.Args, "--force")
	}
	// DZ_NO_RELOAD=1 goes along too: tests set it so no host's install
	// reloads a server outside the sandbox.
	if v := os.Getenv("DZ_BASE_URL"); v != "" {
		o.Env = append(o.Env, "DZ_BASE_URL="+v)
	}
	if noReload {
		o.Env = append(o.Env, "DZ_NO_RELOAD=1")
	}
	return o, nil
}

// reloadRex asks Rex to read its config again: the server REX_SERVER names
// when it is set, else this machine's own, never starting one.
func reloadRex() error {
	args := []string{"--autostart=false"}
	if s := os.Getenv("REX_SERVER"); s != "" {
		args = append(args, "-S", s)
	}
	return exec.Command("rex", append(args, "config", "reload")...).Run()
}

// fail shows msg until a key is pressed, then returns exit status 1.
func fail(msg string) int {
	fmt.Fprintln(os.Stderr, msg)
	if _, err := tea.NewProgram(waitKey{msg}).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "dissonauro:", err)
	}
	return 1
}

// waitKey shows a message and quits on any key.
type waitKey struct{ msg string }

func (w waitKey) Init() tea.Cmd { return nil }

func (w waitKey) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tea.KeyMsg); ok {
		return w, tea.Quit
	}
	return w, nil
}

func (w waitKey) View() string { return w.msg + "\n\npress any key to close\n" }
