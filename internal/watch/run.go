package watch

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/lthiagol/dissonauro/internal/rex"
)

// Retry is the first wait before the watcher follows `rex events` again. Each
// failure while the server stays away doubles the wait, up to MaxRetry.
const Retry = 5 * time.Second

// Healthy is how long a run of `rex events` must last to count as the server
// being back.
const Healthy = 5 * time.Second

// MaxRetry caps the wait between two tries while the server stays away.
const MaxRetry = time.Minute

// LogEvery is how often a watcher whose server stays away says so again.
const LogEvery = time.Hour

// RunOptions is one run of the watcher on a server.
type RunOptions struct {
	// Ctx ends the run when it is done (a SIGTERM to the watcher); Background
	// when nil.
	Ctx context.Context
	// Dir is the state dir: the lock lives there.
	Dir      string
	States   []string
	Notifier *Notifier
	Log      io.Writer
	// Retry is the first wait before following again; Retry when zero.
	Retry time.Duration
	// Healthy is how long a run of `rex events` must last to count as the
	// server being back; Healthy when zero.
	Healthy time.Duration
	// LogEvery is how often a server that stays away is logged; LogEvery when
	// zero.
	LogEvery time.Duration
}

// Run holds the server's lock and follows `rex events` until its context is
// done. When the events stop (the server went away), it waits and follows
// again, backing off while the server stays away. It logs the first failure,
// the recovery, and again every LogEvery while the server is still away.
// It returns only when the lock cannot be taken, which is ErrRunning when a
// watcher already runs, or when its context is done.
func Run(o RunOptions) error {
	release, err := Acquire(o.Dir)
	if err != nil {
		return err
	}
	defer release()
	ctx := o.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	fmt.Fprintf(o.Log, "dissonauro watch: agent alerts on: %s\n", strings.Join(o.States, ", "))
	retry, healthy, logEvery := o.Retry, o.Healthy, o.LogEvery
	if retry == 0 {
		retry = Retry
	}
	if healthy == 0 {
		healthy = Healthy
	}
	if logEvery == 0 {
		logEvery = LogEvery
	}
	tr := NewTracker(time.Now(), o.States)
	wait := retry
	// down is set from the first failure until the server is back; since and
	// lastLog say when the outage began and when it was last logged.
	var down bool
	var since, lastLog time.Time
	for {
		up := make(chan struct{})
		done := make(chan error, 1)
		go func() { done <- follow(ctx, o, tr, healthy, func() { close(up) }) }()
		var err error
		select {
		case <-up:
			if down {
				fmt.Fprintf(o.Log, "dissonauro watch: rex events is back: alerts are on again\n")
				down = false
			}
			wait = retry
			err = <-done
		case err = <-done:
		}
		if ctx.Err() != nil {
			fmt.Fprintln(o.Log, "dissonauro watch: agent alerts off")
			return nil
		}
		now := time.Now()
		switch {
		case !down:
			down, since, lastLog = true, now, now
			fmt.Fprintf(o.Log, "dissonauro watch: rex events stopped: %v; following again in %v\n", err, wait)
		case now.Sub(lastLog) >= logEvery:
			lastLog = now
			fmt.Fprintf(o.Log, "dissonauro watch: rex events still stopped since %v: %v\n", since.Format(time.RFC3339), err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		wait = nextWait(wait)
	}
}

// nextWait is the wait after wait: double it, up to MaxRetry.
func nextWait(wait time.Duration) time.Duration {
	if wait *= 2; wait > MaxRetry {
		return MaxRetry
	}
	return wait
}

// follow runs `rex events --all --json` until it exits or ctx is done, and
// hands its lines to Follow. up is called once, from a timer, when the events
// have run for healthy: the server is back. follow returns why the events
// stopped.
func follow(ctx context.Context, o RunOptions, tr *Tracker, healthy time.Duration, up func()) error {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "rex", "--autostart=false", "events", "--all", "--json")
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	alive := time.AfterFunc(healthy, up)
	Follow(out, tr, o.Notifier, o.Notifier.Log)
	alive.Stop()
	if err := cmd.Wait(); err != nil {
		if msg := rex.OneLine(stderr.String()); msg != "" {
			return fmt.Errorf("%s", msg)
		}
		return err
	}
	return fmt.Errorf("the events ended")
}

// Follow reads `rex events --all --json` lines from r and notifies each alert
// the tracker makes. A line that is not an event is said once on log and
// skipped.
func Follow(r io.Reader, tr *Tracker, n *Notifier, log io.Writer) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
	for sc.Scan() {
		e, ok, err := ParseEvent(sc.Bytes())
		if err != nil {
			fmt.Fprintf(log, "dissonauro watch: cannot read an event: %v\n", err)
			continue
		}
		if !ok {
			continue
		}
		if a, alert := tr.Observe(e); alert {
			n.Notify(a)
		}
	}
}
