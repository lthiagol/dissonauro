package ui

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/lthiagol/dissonauro/internal/places"
	"github.com/lthiagol/dissonauro/internal/rex"
)

var twoHosts = []places.Host{{Label: "box", Server: "unix:///b.sock"}, {Label: "work", Server: "unix:///w.sock"}}

// hostsModel is the overlay with an app attached (the hosts actions go to it)
// and hs as the hosts list.
func hostsModel(t *testing.T, hs ...places.Host) (*Model, *rex.Fake) {
	t.Helper()
	m, f := newModel(t, 90, 30)
	f.Responses["session.list_clients"] = `{"clients":[{"client_id":"client:app","info":{"kind":"app"}}]}`
	m.Hosts = func() ([]places.Host, error) { return hs, nil }
	return m, f
}

func TestHostsPickerListsTheHostsAndReadsOnly(t *testing.T) {
	m, f := hostsModel(t, twoHosts...)
	press(m, "o", "c")
	has(t, m, "› connect a host", "box  unix:///b.sock", "work  unix:///w.sock", "esc back")
	lacks(t, m, "host name")
	if len(methods(f)) != 0 || len(f.Dos) != 0 {
		t.Errorf("calls %v, dos %v: opening the picker runs nothing", methods(f), f.Dos)
	}
}

func TestHostsPickerEnterPicksTheCursorRow(t *testing.T) {
	m, f := hostsModel(t, twoHosts...)
	press(m, "o", "c", "j")
	if !quits(press(m, "enter")) {
		t.Fatal("enter did not pick")
	}
	want := []rex.DoCall{{Client: "client:app", Action: "client.host.connect", Args: map[string]string{"host": "work"}}}
	if !reflect.DeepEqual(f.Dos, want) {
		t.Errorf("dos %#v", f.Dos)
	}
}

func TestHostsPickerDisconnectsThePickedHost(t *testing.T) {
	m, f := hostsModel(t, twoHosts...)
	if !quits(press(m, "o", "d", "enter")) {
		t.Fatal("enter did not pick")
	}
	want := []rex.DoCall{{Client: "client:app", Action: "client.host.disconnect", Args: map[string]string{"host": "box"}}}
	if !reflect.DeepEqual(f.Dos, want) {
		t.Errorf("dos %#v", f.Dos)
	}
}

func TestHostsPickerTapPicks(t *testing.T) {
	m, f := hostsModel(t, twoHosts...)
	press(m, "o", "c")
	if !quits(tap(m, 5, lineOf(t, m, "work"))) {
		t.Fatal("a tap did not pick")
	}
	if len(f.Dos) != 1 || f.Dos[0].Args["host"] != "work" {
		t.Errorf("dos %#v", f.Dos)
	}
}

func TestHostsPickerFilters(t *testing.T) {
	m, _ := hostsModel(t, twoHosts...)
	press(m, "o", "c", "/")
	typeText(m, "wor")
	has(t, m, "work  unix:///w.sock")
	lacks(t, m, "box")
	// esc clears the filter, and the endpoint is matched too.
	press(m, "esc")
	has(t, m, "box  unix:///b.sock", "work  unix:///w.sock")
	press(m, "/")
	typeText(m, "b.sock")
	has(t, m, "box  unix:///b.sock")
	lacks(t, m, "work")
}

func TestHostsPickerFilterIsFuzzyAndRanked(t *testing.T) {
	m, f := hostsModel(t, places.Host{Label: "bigbox", Server: "unix:///x.sock"}, places.Host{Label: "box", Server: "unix:///b.sock"})
	press(m, "o", "c", "/")
	typeText(m, "box")
	// enter ends the typing and keeps the query; a pick is its own enter.
	if quits(press(m, "enter")) || len(f.Dos) != 0 {
		t.Fatalf("enter while typing picked: dos %#v", f.Dos)
	}
	if !quits(press(m, "enter")) {
		t.Fatal("enter did not pick the best match")
	}
	if len(f.Dos) != 1 || f.Dos[0].Args["host"] != "box" {
		t.Errorf("dos %#v, want box, the best match over bigbox", f.Dos)
	}
}

func TestHostsPickerFilterMatchesLettersInOrder(t *testing.T) {
	m, _ := hostsModel(t, twoHosts...)
	press(m, "o", "c", "/")
	typeText(m, "bx")
	has(t, m, "box  unix:///b.sock")
	lacks(t, m, "work")
}

func TestHostsPickerHighlightsTheMatch(t *testing.T) {
	truecolor(t)
	m, _ := hostsModel(t, twoHosts...)
	press(m, "o", "c", "/")
	typeText(m, "wk")
	// work is the cursor's row, so its matched w is drawn reversed too.
	if want := keyStyle().Bold(true).Inherit(lipgloss.NewStyle().Reverse(true)).Render("w"); !strings.Contains(m.View(), want) {
		t.Errorf("the matched w is not drawn in the key colour, bold:\n%q", m.View())
	}
}

func TestHostsPickerWithNoHostsSaysSo(t *testing.T) {
	m, f := hostsModel(t)
	press(m, "o", "c")
	has(t, m, "no hosts", "esc back")
	if quits(press(m, "enter")) || len(f.Dos) != 0 {
		t.Errorf("enter with no host ran something: dos %#v", f.Dos)
	}
}

func TestHostsPickerEscGoesBackToTheLayer(t *testing.T) {
	m, f := hostsModel(t, twoHosts...)
	press(m, "o", "c", "esc")
	has(t, m, "› hosts", "connect a host")
	lacks(t, m, "box  unix")
	press(m, "esc")
	has(t, m, "layers")
	lacks(t, m, "› hosts")
	if len(f.Dos) != 0 {
		t.Errorf("dos %#v", f.Dos)
	}
}

func TestHostsPickerSaysWhyTheListCannotBeRead(t *testing.T) {
	m, _ := hostsModel(t)
	m.Hosts = func() ([]places.Host, error) { return nil, errors.New("hosts list broken") }
	press(m, "o", "c")
	has(t, m, "› hosts", "hosts list broken")
	if m.nav != nil {
		t.Error("the picker opened over a list it could not read")
	}
}

func TestReloadConfigSaysDoneAndStaysOpen(t *testing.T) {
	m, f := newModel(t, 90, 30)
	f.Responses["server.config_reload"] = `{"generation":2,"diagnostics":[]}`
	if quits(press(m, "c", "r")) {
		t.Fatal("a clean reload closed the overlay")
	}
	has(t, m, "› config", "config reloaded")
	// The next key clears the note.
	press(m, "esc")
	lacks(t, m, "config reloaded")
}

func TestReloadConfigProblemsAreErrorsNotNotes(t *testing.T) {
	m, f := newModel(t, 90, 30)
	f.Responses["server.config_reload"] = `{"generation":3,"diagnostics":[{"severity":"error","message":"rex.bind: expected a string"}]}`
	press(m, "c", "r")
	has(t, m, "config: rex.bind: expected a string")
	lacks(t, m, "config reloaded")
}
