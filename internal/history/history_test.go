package history

import (
	"os"
	"path/filepath"
	"testing"
)

var (
	here = Place{Server: LocalLabel, Session: "session:a", Block: "block:1"}
	far  = Place{Server: "work", Endpoint: "unix:///tmp/w.sock", Session: "session:b", Block: "block:2"}
)

func TestNoFileNoPrevious(t *testing.T) {
	dir := t.TempDir()
	ps, err := Load(dir)
	if err != nil || len(ps) != 0 {
		t.Fatalf("load: %v %v", ps, err)
	}
	if _, ok, err := Previous(dir); ok || err != nil {
		t.Fatalf("previous: ok %v err %v", ok, err)
	}
}

func TestRecordThenPreviousIsTheLeftPlace(t *testing.T) {
	dir := t.TempDir()
	if err := Record(dir, here, far); err != nil {
		t.Fatal(err)
	}
	p, ok, err := Previous(dir)
	if err != nil || !ok {
		t.Fatalf("previous: ok %v err %v", ok, err)
	}
	if p.Server != "local" || p.Session != here.Session || p.Block != here.Block {
		t.Errorf("previous %+v, want %+v", p, here)
	}
	if p.Time.IsZero() {
		t.Error("no time recorded")
	}
}

// Going back is a move from far to here: recording it again makes the next
// previous far, so tab swaps the two.
func TestGoingBackSwapsTheTwo(t *testing.T) {
	dir := t.TempDir()
	if err := Record(dir, here, far); err != nil {
		t.Fatal(err)
	}
	back, _, _ := Previous(dir)
	if err := Record(dir, far, back); err != nil {
		t.Fatal(err)
	}
	p, _, _ := Previous(dir)
	if p.Server != "work" || p.Block != far.Block || p.Endpoint != far.Endpoint {
		t.Errorf("after going back, previous %+v, want %+v", p, far)
	}
}

func TestOnlyTheLastTwoAreKept(t *testing.T) {
	dir := t.TempDir()
	third := Place{Server: LocalLabel, Session: "session:c", Block: "block:3"}
	Record(dir, here, far)
	Record(dir, far, third)
	ps, err := Load(dir)
	if err != nil || len(ps) != 2 || ps[0].Block != far.Block || ps[1].Block != third.Block {
		t.Fatalf("kept %+v, %v", ps, err)
	}
}

func TestCorruptFileIsAnError(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, File), []byte("{not json"), 0o600)
	if _, _, err := Previous(dir); err == nil {
		t.Fatal("no error for a corrupt file")
	}
}

func TestWriteLeavesNoTempFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state", "dissonauro")
	if err := Record(dir, here, far); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != File {
		t.Fatalf("dir holds %v, %v", entries, err)
	}
}

func TestCheckCreatesAWritableDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state", "dissonauro")
	if err := Check(dir); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("dir holds %v, %v: the probe must be removed", entries, err)
	}
}

func TestCheckFailsWhenTheDirCannotBeMade(t *testing.T) {
	// A file where the dir should be.
	dir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Check(dir); err == nil {
		t.Fatal("no error for a file in the dir's place")
	}
}

func TestCheckFailsWhenTheDirIsReadOnly(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)
	if err := Check(dir); err == nil {
		t.Skip("the directory is writable here (root?)")
	}
}

func TestDefaultDirFromEnv(t *testing.T) {
	t.Setenv("DZ_STATE_DIR", "/x/dz")
	if d, err := DefaultDir(); err != nil || d != "/x/dz" {
		t.Errorf("DZ_STATE_DIR: %q %v", d, err)
	}
	t.Setenv("DZ_STATE_DIR", "")
	t.Setenv("XDG_STATE_HOME", "/x/state")
	if d, err := DefaultDir(); err != nil || d != "/x/state/dissonauro" {
		t.Errorf("XDG_STATE_HOME: %q %v", d, err)
	}
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", "/x/home")
	if d, err := DefaultDir(); err != nil || d != "/x/home/.local/state/dissonauro" {
		t.Errorf("HOME: %q %v", d, err)
	}
}
