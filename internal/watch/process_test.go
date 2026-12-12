package watch

import (
	"os"
	"testing"
)

// The pid of the test process is no dissonauro watch: Stop never signals it.
func TestIsWatchRefusesANonDissonauroPid(t *testing.T) {
	if IsWatch(os.Getpid()) {
		t.Errorf("the test process passes as a watcher")
	}
	if IsWatch(0) {
		t.Errorf("pid 0 passes as a watcher")
	}
}

func TestIsWatchArgs(t *testing.T) {
	cases := []struct {
		argv []string
		want bool
	}{
		{[]string{"/home/u/.local/bin/dissonauro", "watch", "--state-dir", "d"}, true},
		{[]string{"dissonauro", "watch"}, true},
		{[]string{"dissonauro", "overlay", "--target", "b"}, false},
		{[]string{"/bin/sleep", "watch"}, false},
		{[]string{"sleep", "dissonauro", "watch"}, false},
		{[]string{"dissonauro"}, false},
		{[]string{}, false},
	}
	for _, c := range cases {
		if got := isWatchArgs(c.argv); got != c.want {
			t.Errorf("isWatchArgs(%q) = %v, want %v", c.argv, got, c.want)
		}
	}
}
