// Package update replaces the running binary with the latest release and
// re-runs install so the Lua follows (docs/distribution.md, "Releases").
package update

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// BaseURL is where releases live. Tests point Options.BaseURL elsewhere.
const BaseURL = "https://github.com/lthiagol/dissonauro/releases"

// httpTimeout bounds each request, so a stalled connection cannot hang update.
// A variable so a test can shorten it.
var httpTimeout = 5 * time.Minute

// Options is what an update acts on. Zero fields take their defaults.
type Options struct {
	BaseURL     string
	Version     string   // the running binary's version
	Check       bool     // only report whether an update exists
	Force       bool     // update a dev build too
	Exe         string   // the executable to replace (default: os.Executable)
	InstallArgs []string // forwarded to the new binary's install
	GOOS        string
	GOARCH      string
	Client      *http.Client
	Out         io.Writer
	// RunInstall runs the new binary's install; tests replace it.
	RunInstall func(exe string, args []string) error
}

// Asset is the release asset name for a platform.
func Asset(goos, goarch string) string { return "dissonauro-" + goos + "-" + goarch }

// Run performs the update and prints one line on what it did.
func Run(o Options) error {
	o = defaults(o)
	if o.Version == "dev" && !o.Force {
		fmt.Fprintln(o.Out, "this is a dev build: not updating (use --force to replace it with the latest release)")
		return nil
	}
	latest, err := Latest(o.Client, o.BaseURL)
	if err != nil {
		return err
	}
	if latest == o.Version {
		fmt.Fprintf(o.Out, "already at %s\n", latest)
		return nil
	}
	if o.Check {
		fmt.Fprintf(o.Out, "update available: %s → %s (run dissonauro update)\n", o.Version, latest)
		return nil
	}
	bin, err := download(o, latest)
	if err != nil {
		return err
	}
	exe, err := executable(o.Exe)
	if err != nil {
		return err
	}
	if err := Replace(exe, bin); err != nil {
		return err
	}
	if err := o.RunInstall(exe, o.InstallArgs); err != nil {
		return fmt.Errorf("updated to %s, but its install failed: %v", latest, err)
	}
	fmt.Fprintf(o.Out, "updated %s → %s\n", o.Version, latest)
	return nil
}

func defaults(o Options) Options {
	if o.BaseURL == "" {
		o.BaseURL = BaseURL
	}
	o.BaseURL = strings.TrimRight(o.BaseURL, "/")
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.GOARCH == "" {
		o.GOARCH = runtime.GOARCH
	}
	if o.Client == nil {
		o.Client = &http.Client{Timeout: httpTimeout}
	}
	if o.Out == nil {
		o.Out = os.Stdout
	}
	if o.RunInstall == nil {
		o.RunInstall = runInstall
	}
	return o
}

// Latest reads the latest tag from where BASE/latest redirects
// (…/releases/tag/<tag>): no API call, so no token or rate limit.
func Latest(c *http.Client, base string) (string, error) {
	nc := *c
	nc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := nc.Get(base + "/latest")
	if err != nil {
		return "", fmt.Errorf("cannot reach the releases: %v", err)
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	if resp.StatusCode < 300 || resp.StatusCode > 399 || loc == "" {
		return "", fmt.Errorf("cannot find the latest release: %s gave %s without a redirect", base+"/latest", resp.Status)
	}
	tag := path.Base(strings.TrimRight(loc, "/"))
	if !strings.Contains(loc, "/tag/") || tag == "" {
		return "", fmt.Errorf("cannot find the latest release: unexpected redirect to %s", loc)
	}
	return tag, nil
}

// download fetches this platform's asset for tag and checks it against
// checksums.txt.
func download(o Options, tag string) ([]byte, error) {
	name := Asset(o.GOOS, o.GOARCH)
	dir := o.BaseURL + "/download/" + tag + "/"
	sums, err := get(o.Client, dir+"checksums.txt")
	if err != nil {
		return nil, err
	}
	want, err := checksum(sums, name)
	if err != nil {
		return nil, err
	}
	bin, err := get(o.Client, dir+name)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(bin)
	if got := hex.EncodeToString(sum[:]); got != want {
		return nil, fmt.Errorf("checksum mismatch for %s %s: got %s, want %s", name, tag, got, want)
	}
	return bin, nil
}

func get(c *http.Client, url string) ([]byte, error) {
	resp, err := c.Get(url)
	if err != nil {
		return nil, fmt.Errorf("download failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed: %s: %s", url, resp.Status)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("download failed: %s: %v", url, err)
	}
	return b, nil
}

// checksum finds name's sha256 in a sha256sum-format file.
func checksum(sums []byte, name string) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", fmt.Errorf("checksums.txt has no entry for %s", name)
}

// executable is the real file behind exe (or the running binary), so a
// symlinked install replaces its target, not the link.
func executable(exe string) (string, error) {
	if exe == "" {
		e, err := os.Executable()
		if err != nil {
			return "", fmt.Errorf("cannot find my own executable: %v", err)
		}
		exe = e
	}
	real, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return "", fmt.Errorf("cannot find my own executable: %v", err)
	}
	return real, nil
}

// Replace writes bin next to exe and renames it over exe, so exe is never
// half-written: a crash leaves the old binary or the new one.
func Replace(exe string, bin []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(exe), ".dissonauro-update-*")
	if err != nil {
		return fmt.Errorf("cannot write next to %s: %v", exe, err)
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	_, werr := tmp.Write(bin)
	// Sync before the rename: without it a power loss can leave a zero-length
	// binary under the new name.
	serr := tmp.Sync()
	cerr := tmp.Close()
	if err := errors.Join(werr, serr, cerr); err != nil {
		return fmt.Errorf("cannot write the new binary: %v", err)
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return fmt.Errorf("cannot make the new binary executable: %v", err)
	}
	if err := os.Rename(tmp.Name(), exe); err != nil {
		return fmt.Errorf("cannot replace %s: %v", exe, err)
	}
	return nil
}

// runInstall runs the new binary's install in this terminal.
func runInstall(exe string, args []string) error {
	cmd := exec.Command(exe, append([]string{"install"}, args...)...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
