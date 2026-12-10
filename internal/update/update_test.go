package update

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// release serves a fake GitHub releases tree: /latest redirects to tag, and
// /download/<tag>/ holds the asset and checksums.txt.
func release(t *testing.T, tag string, bin []byte, sum string) *httptest.Server {
	t.Helper()
	if sum == "" {
		s := sha256.Sum256(bin)
		sum = hex.EncodeToString(s[:])
	}
	name := Asset("linux", "arm64")
	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/releases/tag/"+tag, http.StatusFound)
	})
	mux.HandleFunc("/releases/download/"+tag+"/"+name, func(w http.ResponseWriter, r *http.Request) { w.Write(bin) })
	mux.HandleFunc("/releases/download/"+tag+"/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s  dissonauro-darwin-arm64\n%s  %s\n", strings.Repeat("0", 64), sum, name)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

type run struct {
	out         bytes.Buffer
	exe         string
	installed   bool
	installExe  string
	installArgs []string
}

func setup(t *testing.T, srv *httptest.Server, version string) (*run, Options) {
	t.Helper()
	r := &run{exe: filepath.Join(t.TempDir(), "dissonauro")}
	if err := os.WriteFile(r.exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	return r, Options{
		BaseURL: srv.URL + "/releases", Version: version, Exe: r.exe,
		GOOS: "linux", GOARCH: "arm64", Out: &r.out,
		InstallArgs: []string{"--config-dir", "/x", "--no-reload"},
		RunInstall: func(exe string, args []string) error {
			r.installed, r.installExe, r.installArgs = true, exe, args
			return nil
		},
	}
}

func TestLatestFollowsNoRedirect(t *testing.T) {
	srv := release(t, "v1.2.0", nil, "")
	got, err := Latest(http.DefaultClient, srv.URL+"/releases")
	if err != nil || got != "v1.2.0" {
		t.Fatalf("Latest = %q, %v", got, err)
	}
}

func TestUpdateReplacesAndInstalls(t *testing.T) {
	srv := release(t, "v1.2.0", []byte("new"), "")
	r, o := setup(t, srv, "v1.1.0")
	if err := Run(o); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(r.exe); string(b) != "new" {
		t.Errorf("exe = %q, want new", b)
	}
	st, err := os.Stat(r.exe)
	if err != nil || st.Mode().Perm() != 0o755 {
		t.Errorf("mode = %v, %v; want 0755", st.Mode().Perm(), err)
	}
	if !r.installed || r.installExe != r.exe || strings.Join(r.installArgs, " ") != "--config-dir /x --no-reload" {
		t.Errorf("install = %v %q %q", r.installed, r.installExe, r.installArgs)
	}
	if got := r.out.String(); got != "updated v1.1.0 → v1.2.0\n" {
		t.Errorf("out = %q", got)
	}
	if ents, _ := os.ReadDir(filepath.Dir(r.exe)); len(ents) != 1 {
		t.Errorf("leftover files next to exe: %v", ents)
	}
}

func TestUpdateReplacesSymlinkTarget(t *testing.T) {
	srv := release(t, "v1.2.0", []byte("new"), "")
	r, o := setup(t, srv, "v1.1.0")
	link := filepath.Join(t.TempDir(), "dissonauro")
	if err := os.Symlink(r.exe, link); err != nil {
		t.Fatal(err)
	}
	o.Exe = link
	if err := Run(o); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced, not its target")
	}
	if b, _ := os.ReadFile(r.exe); string(b) != "new" {
		t.Errorf("target = %q, want new", b)
	}
}

func TestUpdateChecksumMismatch(t *testing.T) {
	srv := release(t, "v1.2.0", []byte("new"), strings.Repeat("a", 64))
	r, o := setup(t, srv, "v1.1.0")
	err := Run(o)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("err = %v, want checksum mismatch", err)
	}
	if b, _ := os.ReadFile(r.exe); string(b) != "old" || r.installed {
		t.Errorf("exe = %q, installed = %v; want untouched", b, r.installed)
	}
}

func TestUpdateAlreadyLatest(t *testing.T) {
	srv := release(t, "v1.2.0", []byte("new"), "")
	r, o := setup(t, srv, "v1.2.0")
	if err := Run(o); err != nil {
		t.Fatal(err)
	}
	if got := r.out.String(); got != "already at v1.2.0\n" || r.installed {
		t.Errorf("out = %q, installed = %v", got, r.installed)
	}
}

func TestUpdateCheckOnly(t *testing.T) {
	srv := release(t, "v1.2.0", []byte("new"), "")
	r, o := setup(t, srv, "v1.1.0")
	o.Check = true
	if err := Run(o); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(r.exe); string(b) != "old" || !strings.Contains(r.out.String(), "v1.1.0 → v1.2.0") {
		t.Errorf("exe = %q, out = %q", b, r.out.String())
	}
}

func TestUpdateDevNeedsForce(t *testing.T) {
	srv := release(t, "v1.2.0", []byte("new"), "")
	r, o := setup(t, srv, "dev")
	if err := Run(o); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(r.exe); string(b) != "old" || !strings.Contains(r.out.String(), "dev build") {
		t.Errorf("exe = %q, out = %q", b, r.out.String())
	}
	r.out.Reset()
	o.Force = true
	if err := Run(o); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(r.exe); string(b) != "new" {
		t.Errorf("forced: exe = %q", b)
	}
}

// A server that accepts and never answers must not hang update.
func TestStalledServerTimesOut(t *testing.T) {
	old := httpTimeout
	httpTimeout = 100 * time.Millisecond
	t.Cleanup(func() { httpTimeout = old })
	stall := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-stall }))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(stall) })
	_, o := setup(t, srv, "v1.1.0")
	err := Run(o)
	if err == nil || !strings.Contains(err.Error(), "cannot reach the releases") {
		t.Fatalf("err = %v, want a timeout", err)
	}
}

func TestUpdateMissingAsset(t *testing.T) {
	srv := release(t, "v1.2.0", []byte("new"), "")
	_, o := setup(t, srv, "v1.1.0")
	o.GOARCH = "riscv64"
	if err := Run(o); err == nil || !strings.Contains(err.Error(), "no entry for dissonauro-linux-riscv64") {
		t.Fatalf("err = %v", err)
	}
}
