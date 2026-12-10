package view

import (
	"os"
	"testing"
)

func load(t *testing.T, name string) *View {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	v, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// ids maps the fixture's block labels to block ids.
func ids(v *View) map[string]string {
	m := map[string]string{}
	for _, w := range v.Windows {
		for _, l := range w.Layers {
			for _, b := range l.Blocks {
				m[b.Label] = b.BlockID
			}
		}
	}
	return m
}

func TestOnePane(t *testing.T) {
	v := load(t, "one")
	b := v.Windows[0].FocusedBlockID
	w, l := v.Locate(b)
	if w == nil || !l.Tiled() {
		t.Fatal("block not found in the tiled layer")
	}
	for _, d := range []Direction{Left, Down, Up, Right} {
		if n, ok := l.Neighbour(b, d); ok {
			t.Errorf("%s: got neighbour %s in a one-pane window", d, n)
		}
	}
	if _, _, _, ok := l.SplitAround(b, "horizontal"); ok {
		t.Error("split found in a one-pane window")
	}
	if w, _ := v.Locate("block:nope"); w != nil {
		t.Error("located a missing block")
	}
}

func TestTwoSideBySide(t *testing.T) {
	v := load(t, "two")
	l := v.Windows[0].Tiled()
	left, right := l.Blocks[0].BlockID, l.Blocks[1].BlockID
	if n, _ := l.Neighbour(left, Right); n != right {
		t.Errorf("right of left: got %q", n)
	}
	if n, _ := l.Neighbour(right, Left); n != left {
		t.Errorf("left of right: got %q", n)
	}
	if _, ok := l.Neighbour(left, Left); ok {
		t.Error("something left of the left pane")
	}
	if _, ok := l.Neighbour(left, Down); ok {
		t.Error("something below the left pane")
	}
	s, b, a, ok := l.SplitAround(right, "horizontal")
	if !ok || b != left || a != right || s.Ratio != 0.5 {
		t.Errorf("split: %v %s %s %v", ok, b, a, s)
	}
	if _, _, _, ok := l.SplitAround(right, "vertical"); ok {
		t.Error("vertical split found")
	}
}

func TestGrid(t *testing.T) {
	v := load(t, "grid")
	id := ids(v)
	l := v.Windows[0].Tiled()
	cases := []struct {
		from string
		d    Direction
		want string
	}{
		{"tl", Right, "tr"}, {"tl", Down, "bl"}, {"tl", Left, ""}, {"tl", Up, ""},
		{"tr", Left, "tl"}, {"tr", Down, "br"},
		{"bl", Up, "tl"}, {"bl", Right, "br"},
		{"br", Up, "tr"}, {"br", Left, "bl"}, {"br", Right, ""}, {"br", Down, ""},
	}
	for _, c := range cases {
		got, _ := l.Neighbour(id[c.from], c.d)
		if got != id[c.want] {
			t.Errorf("%s %s: got %q, want %s", c.from, c.d, got, c.want)
		}
	}
	// The vertical split around br is the right column's, inside the root.
	s, b, a, ok := l.SplitAround(id["br"], "vertical")
	if !ok || b != id["tr"] || a != id["br"] || s.Before.Rect[0] != 0.5 {
		t.Errorf("vertical around br: %v %s %s", ok, b, a)
	}
	// The horizontal one is the root, between the two columns.
	s, b, a, ok = l.SplitAround(id["br"], "horizontal")
	if !ok || b != id["tl"] || a != id["tr"] || s.Before.Rect != [4]float64{0, 0, 0.5, 1} {
		t.Errorf("horizontal around br: %v %s %s", ok, b, a)
	}
	s, b, a, _ = l.SplitAround(id["tl"], "vertical")
	if b != id["tl"] || a != id["bl"] || s.Before.Rect[0] != 0 {
		t.Errorf("vertical around tl: %s %s", b, a)
	}
}

func TestFloats(t *testing.T) {
	v := load(t, "floats")
	w := &v.Windows[0]
	fs := w.Floats()
	if len(fs) != 2 {
		t.Fatalf("got %d floats", len(fs))
	}
	if !fs[0].HasLabel("dz:one") || !fs[0].Minimized() {
		t.Error("first float should be dz:one, minimized")
	}
	if !fs[1].HasLabel("dz:two") || fs[1].Minimized() {
		t.Error("second float should be dz:two, normal")
	}
	_, l := v.Locate(fs[1].Blocks[0].BlockID)
	if l != fs[1] {
		t.Error("Locate did not find the float's layer")
	}
	if w.Tiled() == nil || w.Tiled().Has(fs[0].Blocks[0].BlockID) {
		t.Error("tiled layer wrong")
	}
	if v.WindowIndex(fs[0].Blocks[0].BlockID) != 0 {
		t.Error("window index")
	}
}
