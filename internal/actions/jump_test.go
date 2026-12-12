package actions

import (
	"strings"
	"testing"

	"github.com/lthiagol/dissonauro/internal/rex"
)

const jumpView = `{"session_id":"s1","windows":[
 {"window_id":"w1","layers":[{"kind":"tiled","blocks":[{"block_id":"t"},{"block_id":"p"}]}]},
 {"window_id":"w2","layers":[{"kind":"tiled","blocks":[{"block_id":"q"}]}]}]}`

const jumpClients = `{"clients":[{"client_id":"cli","info":{"kind":"cli"}},{"client_id":"app1","info":{"kind":"app","label":"ipad"}}]}`

func jumpCtx() (*Ctx, *rex.Fake) {
	c, f := newCtx(jumpView, "t", "ov")
	f.Responses["session.list_clients"] = jumpClients
	return c, f
}

func focusedOn(t *testing.T, f *rex.Fake, session, block string) {
	t.Helper()
	for _, c := range f.Calls {
		if c.Method == "session.focus_block" && c.Session == session && c.Args["block_id"] == block {
			return
		}
	}
	t.Errorf("no session.focus_block %s in %s: %#v", block, session, f.Calls)
}

func TestJumpLocalSameWindow(t *testing.T) {
	c, f := jumpCtx()
	checkOutcome(t, Jump(Place{Session: "s1", Block: "p"})(c, ""), Close, "p")
	focusedOn(t, f, "s1", "p")
	if len(f.Dos) != 0 {
		t.Errorf("selected a session: %+v", f.Dos)
	}
}

func TestJumpLocalOtherWindow(t *testing.T) {
	c, f := jumpCtx()
	checkOutcome(t, Jump(Place{Session: "s1", Block: "q"})(c, ""), CloseOnly, "")
	focusedOn(t, f, "s1", "q")
}

func TestJumpLocalOtherSession(t *testing.T) {
	c, f := jumpCtx()
	checkOutcome(t, Jump(Place{Session: "s2", Block: "z"})(c, ""), CloseOnly, "")
	focusedOn(t, f, "s2", "z")
	if len(f.Dos) != 1 || f.Dos[0].Client != "app1" || f.Dos[0].Action != "session.select" || f.Dos[0].Args["session_id"] != "s2" {
		t.Errorf("dos %+v", f.Dos)
	}
}

func remoteCtx(remoteClients string) (*Ctx, *rex.Fake, *rex.Fake) {
	c, f := jumpCtx()
	h := rex.NewFake()
	h.Responses["client.list"] = remoteClients
	f.Servers = map[string]*rex.Fake{"unix:///b.sock": h}
	return c, f, h
}

func TestJumpRemote(t *testing.T) {
	c, f, h := remoteCtx(`{"clients":[{"client_id":"other","info":{"kind":"app","label":"mac"},"connection_state":"connected"},
		{"client_id":"old","info":{"kind":"app","label":"ipad"},"connection_state":"disconnected"},
		{"client_id":"there","info":{"kind":"app","label":"ipad"},"connection_state":"connected"}]}`)
	checkOutcome(t, Jump(Place{Server: "unix:///b.sock", ServerLabel: "box", Session: "r1", Block: "c1"})(c, ""), CloseOnly, "")
	focusedOn(t, h, "r1", "c1")
	if len(h.Dos) != 1 || h.Dos[0].Client != "there" || h.Dos[0].Args["session_id"] != "r1" {
		t.Errorf("remote dos %+v", h.Dos)
	}
	if len(f.Dos) != 0 {
		t.Errorf("local dos %+v", f.Dos)
	}
}

func TestJumpRemoteNotConnected(t *testing.T) {
	c, _, h := remoteCtx(`{"clients":[{"client_id":"other","info":{"kind":"app","label":"mac"},"connection_state":"connected"}]}`)
	o := Jump(Place{Server: "unix:///b.sock", ServerLabel: "box", Session: "r1", Block: "c1"})(c, "")
	if o.Next != Stay || o.Err == nil || o.Err.Error() != "ipad is not connected to box: connect it in the app" {
		t.Fatalf("got %+v", o)
	}
	for _, m := range h.Methods() {
		if m == "session.focus_block" {
			t.Error("focused although the device is not there")
		}
	}
}

func TestJumpRemoteNoLabel(t *testing.T) {
	c, f, _ := remoteCtx(`{"clients":[{"client_id":"x","info":{"kind":"app"},"connection_state":"connected"}]}`)
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"app1","info":{"kind":"app"}}]}`
	o := Jump(Place{Server: "unix:///b.sock", ServerLabel: "box", Session: "r1", Block: "c1"})(c, "")
	if o.Err == nil || !strings.HasPrefix(o.Err.Error(), "this app is not connected to box") {
		t.Fatalf("got %+v", o)
	}
}
