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
	"github.com/lthiagol/dissonauro/internal/ui"
	"github.com/lthiagol/dissonauro/internal/view"
)

// version is set at build time with -ldflags "-X main.version=…".
var version = "dev"

const usage = "usage: dissonauro overlay --target BLOCK | dissonauro version"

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
	if _, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "dissonauro:", err)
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
