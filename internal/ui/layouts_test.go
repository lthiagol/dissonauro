package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/lthiagol/dissonauro/internal/layouts"
	"github.com/lthiagol/dissonauro/internal/rex"
)

const twoLayouts = `{"layouts":[
 {"name":"dev","tabs":[{"name":"code","layout":{"split":"right","a":{},"b":{}}},{"layout":{}}]},
 {"name":"ops","tabs":[{"layout":{}}]}
]}`

// layoutsModel is the overlay with an app attached, and a layouts file holding
// raw (no file when raw is empty).
func layoutsModel(t *testing.T, raw string) (*Model, *rex.Fake, string) {
	t.Helper()
	m, f := hostsModel(t)
	path := filepath.Join(t.TempDir(), "layouts.json")
	if raw != "" {
		if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m.ctx.LayoutsFile = path
	f.Responses["session.create"] = `{"session_id":"session:new","initial_windows":[{"window_id":"win:a","block_ids":[],"revision":1},{"window_id":"win:b","block_ids":[],"revision":2}]}`
	return m, f, path
}

// createLabel is the label of the session.create call, and whether there was one.
func createLabel(f *rex.Fake) (any, bool) {
	for _, c := range f.Calls {
		if c.Method == "session.create" {
			return c.Args["label"], true
		}
	}
	return nil, false
}

func TestLayoutPickerListsTheLayoutsAndReadsOnly(t *testing.T) {
	m, f, _ := layoutsModel(t, twoLayouts)
	press(m, "s", "l")
	has(t, m, "› new session from layout", "dev  2 tabs", "ops  1 tab", "esc back")
	if len(methods(f)) != 0 || len(f.Dos) != 0 {
		t.Errorf("calls %v, dos %v: opening the picker runs nothing", methods(f), f.Dos)
	}
}

func TestLayoutPickerSaysWhenThereAreNoLayouts(t *testing.T) {
	m, _, _ := layoutsModel(t, "")
	press(m, "s", "l")
	has(t, m, "no layouts")
}

func TestLayoutPickerSaysWhyTheFileCannotBeRead(t *testing.T) {
	m, _, path := layoutsModel(t, `{"layouts": [}`)
	press(m, "s", "l")
	if !strings.HasPrefix(m.msg, path+": ") || strings.Contains(m.msg, "\n") {
		t.Errorf("message %q: want one line naming %s", m.msg, path)
	}
	has(t, m, "› sessions")
}

func TestLayoutPickerEnterAsksTheNameAndCreates(t *testing.T) {
	m, f, _ := layoutsModel(t, twoLayouts)
	press(m, "s", "l")
	press(m, "enter")
	has(t, m, "session name", "> dev█")
	if _, ok := createLabel(f); ok {
		t.Fatal("picking a layout created the session before the name was entered")
	}
	if !quits(press(m, "enter")) {
		t.Fatal("enter on the name did not finish")
	}
	if label, ok := createLabel(f); !ok || label != "dev" {
		t.Errorf("session.create label %v, %v: want the name prefilled with the layout's", label, ok)
	}
	want := rex.DoCall{Client: "client:app", Action: "session.select", Args: map[string]string{"session_id": "session:new"}}
	if len(f.Dos) != 1 || !reflect.DeepEqual(f.Dos[0], want) {
		t.Errorf("dos %#v", f.Dos)
	}
}

func TestLayoutPickerNameCanBeChanged(t *testing.T) {
	m, f, _ := layoutsModel(t, twoLayouts)
	press(m, "s", "l", "j")
	press(m, "enter", "ctrl+u")
	typeText(m, "api")
	press(m, "enter")
	if label, _ := createLabel(f); label != "api" {
		t.Errorf("session.create label %v, want api", label)
	}
}

func TestLayoutPickerEscKeepsThePicker(t *testing.T) {
	m, f, _ := layoutsModel(t, twoLayouts)
	press(m, "s", "l", "enter", "esc")
	has(t, m, "› new session from layout", "ops  1 tab")
	lacks(t, m, "session name")
	if _, ok := createLabel(f); ok {
		t.Error("esc at the name created a session")
	}
}

func TestLayoutPickerFilters(t *testing.T) {
	m, _, _ := layoutsModel(t, twoLayouts)
	press(m, "s", "l", "/")
	typeText(m, "ops")
	has(t, m, "ops  1 tab")
	lacks(t, m, "dev")
}

func TestSaveSessionAsLayoutFromTheSessionsLayer(t *testing.T) {
	m, f, path := layoutsModel(t, "")
	press(m, "s", "S", "ctrl+u")
	has(t, m, "layout name")
	typeText(m, "keep")
	press(m, "enter")
	has(t, m, "saved layout keep")
	if len(f.Dos) != 0 {
		t.Errorf("saving switched session: dos %#v", f.Dos)
	}
	got, err := layouts.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	l := got.Find("keep")
	if l == nil || len(l.Tabs) != 1 || l.Tabs[0].Layout == nil || l.Tabs[0].Layout.Split != "right" {
		t.Errorf("saved %+v", got)
	}
}
