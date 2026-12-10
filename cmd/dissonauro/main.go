// Command dissonauro is the overlay that the Lua launcher opens in a float.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lthiagol/dissonauro/internal/actions"
	"github.com/lthiagol/dissonauro/internal/layers"
	"github.com/lthiagol/dissonauro/internal/rex"
	"github.com/lthiagol/dissonauro/internal/setup"
	"github.com/lthiagol/dissonauro/internal/ui"
	"github.com/lthiagol/dissonauro/internal/update"
	"github.com/lthiagol/dissonauro/internal/view"
)

// version is set at build time with -ldflags "-X main.version=…".
var version = "dev"

const usage = `usage: dissonauro overlay --target BLOCK [--launcher-version V]
       dissonauro install [--config-dir DIR] [--no-reload]
       dissonauro uninstall [--config-dir DIR] [--no-reload]
       dissonauro update [--check] [--force] [--config-dir DIR] [--no-reload]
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
	if err := fs.Parse(args); err != nil {
		return fail(err.Error())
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
	ctx := &actions.Ctx{Client: client, Target: *target, Self: os.Getenv("REX_BLOCK")}
	m := ui.New(ctx, layers.NewRoot(layers.Tools(exec.LookPath)), v)
	m.Note(ui.VersionMismatch(*launcher, version))
	if _, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "dissonauro:", err)
		return 1
	}
	return 0
}

// runSetup runs install or uninstall on the config dir. Errors go to stderr
// as one line: these run in a terminal, not a float.
func runSetup(name string, do func(setup.Options) error, args []string) int {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	dir := fs.String("config-dir", "", "Rex's config dir (default: $REX_CONFIG's dir, else $XDG_CONFIG_HOME/rex, else ~/.config/rex)")
	noReload := fs.Bool("no-reload", false, "do not run rex config reload")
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
		o.Reload = func() error { return exec.Command("rex", "config", "reload").Run() }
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
	noReload := fs.Bool("no-reload", false, "forwarded to install")
	if err := fs.Parse(args); err != nil {
		return 2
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
