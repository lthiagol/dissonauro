package watch

import (
	"testing"
	"time"
)

// The lines are `rex events --all --json` as rex sends them, with made-up ids.
const (
	statusLine  = `{"type":"session_event","payload":{"session_id":"session:s1","event":{"type":"block_event","payload":{"block_id":"block:b1","creator_name":"com.superlogical.terminal","name":"program_status_changed","payload":{"id":"","record":{"state":"blocked","app":"dzdemo","effective_app":"dzdemo","updated_at":"2026-12-12T05:23:54.5513909Z","owner":{"pid":4242,"name":"bash"}},"reason":"report"}}}}}`
	clearedLine = `{"type":"session_event","payload":{"session_id":"session:s1","event":{"type":"block_event","payload":{"block_id":"block:b1","creator_name":"com.superlogical.terminal","name":"program_status_changed","payload":{"id":"","record":null,"reason":"exit"}}}}}`
	processLine = `{"type":"session_event","payload":{"session_id":"session:s1","event":{"type":"block_event","payload":{"block_id":"block:b1","creator_name":"com.superlogical.terminal","name":"process_changed","payload":{"generation":2,"foreground":{"pid":1}}}}}}`
	clientLine  = `{"type":"session_event","payload":{"session_id":"session:s1","event":{"type":"client_connected","payload":{"client_id":"client:c1"}}}}`
	joinedLine  = `{"type":"client_joined","payload":{"client":{"client_id":"client:c2","info":{"kind":"app"}}}}`
)

func TestParseStatusChange(t *testing.T) {
	e, ok, err := ParseEvent([]byte(statusLine))
	if err != nil || !ok {
		t.Fatalf("ok %v, err %v", ok, err)
	}
	if e.Session != "session:s1" || e.Block != "block:b1" || e.State != "blocked" || e.App != "dzdemo" {
		t.Errorf("event %+v", e)
	}
	want := time.Date(2026, 12, 12, 5, 23, 54, 551390900, time.UTC)
	if !e.At.Equal(want) {
		t.Errorf("at %v, want %v", e.At, want)
	}
}

func TestParseClearedStatus(t *testing.T) {
	e, ok, err := ParseEvent([]byte(clearedLine))
	if err != nil || !ok {
		t.Fatalf("ok %v, err %v", ok, err)
	}
	if e.State != "" || !e.At.IsZero() {
		t.Errorf("event %+v, want no state and no time", e)
	}
}

func TestParseIgnoresOtherEvents(t *testing.T) {
	for _, l := range []string{processLine, clientLine, joinedLine} {
		if _, ok, err := ParseEvent([]byte(l)); ok || err != nil {
			t.Errorf("%.40s: ok %v, err %v; want ignored", l, ok, err)
		}
	}
}

func TestParseNotJSON(t *testing.T) {
	if _, _, err := ParseEvent([]byte("rex: not json")); err == nil {
		t.Errorf("want an error for a line that is not JSON")
	}
}
