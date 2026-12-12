package watch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestQueueKeepsOrderAndRemovesByBlock(t *testing.T) {
	dir := t.TempDir()
	for _, b := range []string{"b1", "b2", "b3"} {
		if err := Push(dir, "session:s1", Queued{Block: b, State: "blocked", Title: "t" + b}); err != nil {
			t.Fatal(err)
		}
	}
	q, err := Queue(dir, "session:s1")
	if err != nil || len(q) != 3 || q[0].Block != "b1" || q[2].Title != "tb3" {
		t.Fatalf("queue %+v, err %v", q, err)
	}
	if err := Remove(dir, "session:s1", "b2"); err != nil {
		t.Fatal(err)
	}
	q, _ = Queue(dir, "session:s1")
	if len(q) != 2 || q[0].Block != "b1" || q[1].Block != "b3" {
		t.Errorf("after remove: %+v", q)
	}
}

func TestQueueIsPerSession(t *testing.T) {
	dir := t.TempDir()
	Push(dir, "session:s1", Queued{Block: "b1"})
	if q, _ := Queue(dir, "session:s2"); len(q) != 0 {
		t.Errorf("another session's queue: %+v", q)
	}
}

func TestClearAndEmptyQueueLeaveNoFile(t *testing.T) {
	dir := t.TempDir()
	Push(dir, "session:s1", Queued{Block: "b1"})
	if err := Clear(dir, "session:s1"); err != nil {
		t.Fatal(err)
	}
	if q, _ := Queue(dir, "session:s1"); len(q) != 0 {
		t.Errorf("queue after clear: %+v", q)
	}
	if _, err := os.Stat(queuePath(dir, "session:s1")); !os.IsNotExist(err) {
		t.Errorf("queue file after clear: %v", err)
	}
	Push(dir, "session:s1", Queued{Block: "b1"})
	Remove(dir, "session:s1", "b1")
	if _, err := os.Stat(queuePath(dir, "session:s1")); !os.IsNotExist(err) {
		t.Errorf("queue file after the last remove: %v", err)
	}
	if err := Clear(dir, "session:s9"); err != nil {
		t.Errorf("clear of an empty queue: %v", err)
	}
}

func TestUnreadableQueueIsAnError(t *testing.T) {
	dir := t.TempDir()
	path := queuePath(dir, "session:s1")
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte("not json"), 0o644)
	if _, err := Queue(dir, "session:s1"); err == nil {
		t.Errorf("want an error for a queue that is not JSON")
	}
}
