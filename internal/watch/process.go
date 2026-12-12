package watch

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// IsWatch reports whether pid is a running `dissonauro watch`. Stop signals
// only a pid that passes, so a pid left in a stale lock file never reaches
// another process.
func IsWatch(pid int) bool {
	args, ok := commandLine(pid)
	return ok && isWatchArgs(args)
}

// isWatchArgs reports whether argv is `dissonauro watch …`: a binary named
// dissonauro, then the watch subcommand.
func isWatchArgs(argv []string) bool {
	return len(argv) >= 2 && filepath.Base(argv[0]) == "dissonauro" && argv[1] == "watch"
}

// commandLine is the argv of pid; false when the process is not there.
func commandLine(pid int) ([]string, bool) {
	if runtime.GOOS == "linux" {
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
		if err != nil {
			return nil, false
		}
		return strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00"), true
	}
	// macOS has no /proc: ps prints the command, split on its spaces.
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "command=").Output()
	if err != nil {
		return nil, false
	}
	return strings.Fields(string(out)), true
}
