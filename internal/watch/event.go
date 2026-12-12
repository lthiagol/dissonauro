// Package watch is the agent alerts (docs/overlay.md, "Agent alerts"): a
// watcher on the server follows `rex events` and, when a pane's agent turns
// into a watched state, marks the pane's tab unread in the app and opens an
// alert float in the session. The float is package alert.
package watch

import (
	"encoding/json"
	"time"
)

// Event is a pane's program status change, as `rex events --all --json` sends
// it. State is "" when the report was cleared.
type Event struct {
	Session string
	Block   string
	State   string
	App     string
	// At is the record's updated_at; zero when the event has none.
	At time.Time
}

// eventLine is the part of one `rex events --all --json` line the watcher
// reads: a session_event wrapping a block_event named program_status_changed.
type eventLine struct {
	Type    string `json:"type"`
	Payload struct {
		SessionID string `json:"session_id"`
		Event     struct {
			Type    string `json:"type"`
			Payload struct {
				BlockID string `json:"block_id"`
				Name    string `json:"name"`
				Payload struct {
					Record *struct {
						State     string `json:"state"`
						App       string `json:"app"`
						UpdatedAt string `json:"updated_at"`
					} `json:"record"`
				} `json:"payload"`
			} `json:"payload"`
		} `json:"event"`
	} `json:"payload"`
}

// ParseEvent reads one line of `rex events --all --json`. ok is false for any
// other event, which the watcher ignores; err is a line that is not JSON.
func ParseEvent(line []byte) (e Event, ok bool, err error) {
	var l eventLine
	if err := json.Unmarshal(line, &l); err != nil {
		return Event{}, false, err
	}
	if l.Type != "session_event" || l.Payload.Event.Type != "block_event" {
		return Event{}, false, nil
	}
	b := l.Payload.Event.Payload
	if b.Name != "program_status_changed" {
		return Event{}, false, nil
	}
	e = Event{Session: l.Payload.SessionID, Block: b.BlockID}
	if r := b.Payload.Record; r != nil {
		e.State = r.State
		e.App = r.App
		if t, err := time.Parse(time.RFC3339Nano, r.UpdatedAt); err == nil {
			e.At = t
		}
	}
	return e, true, nil
}
