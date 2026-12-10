// Package view holds session.view's shape and the geometry the overlay needs:
// where a block is, its neighbours, and the split around it.
package view

import (
	"encoding/json"
	"fmt"
	"math"
)

// View is session.view's result.
type View struct {
	SessionID      string   `json:"session_id"`
	Label          string   `json:"label"`
	ActiveWindowID string   `json:"active_window_id"`
	Windows        []Window `json:"windows"`
}

type Window struct {
	WindowID       string  `json:"window_id"`
	Label          string  `json:"label"`
	FocusedBlockID string  `json:"focused_block_id"`
	Layers         []Layer `json:"layers"`
}

// Layer is the window's layout (kind "tiled") or a floating layer.
type Layer struct {
	LayerID string    `json:"layer_id"`
	Kind    string    `json:"kind"`
	State   string    `json:"state"` // "minimized", or empty/"normal"
	Bounds  []float64 `json:"bounds"`
	Layout  *Node     `json:"layout"`
	Blocks  []Block   `json:"blocks"`
}

type Block struct {
	BlockID string `json:"block_id"`
	Label   string `json:"label"`
	Flavor  string `json:"flavor"`
}

// Node is a leaf (BlockID) or a split. Rect is [x, y, w, h] in window fractions.
type Node struct {
	Rect    [4]float64 `json:"rect"`
	BlockID string     `json:"block_id"`
	Split   *Split     `json:"split"`
}

type Split struct {
	SplitID   string  `json:"split_id"`
	Direction string  `json:"direction"` // "horizontal": side by side; "vertical": stacked
	Ratio     float64 `json:"ratio"`
	Before    *Node   `json:"before"`
	After     *Node   `json:"after"`
}

// Direction is a way to move from a block.
type Direction string

const (
	Left  Direction = "left"
	Down  Direction = "down"
	Up    Direction = "up"
	Right Direction = "right"
)

// Axis is the split direction a move in d crosses.
func (d Direction) Axis() string {
	if d == Left || d == Right {
		return "horizontal"
	}
	return "vertical"
}

func Parse(raw []byte) (*View, error) {
	var v View
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("session.view: %v", err)
	}
	return &v, nil
}

// Locate finds the window and layer holding block, or nils.
func (v *View) Locate(block string) (*Window, *Layer) {
	for wi := range v.Windows {
		w := &v.Windows[wi]
		for li := range w.Layers {
			if w.Layers[li].Has(block) {
				return w, &w.Layers[li]
			}
		}
	}
	return nil, nil
}

// WindowIndex is the position of the window holding block, or -1.
func (v *View) WindowIndex(block string) int {
	for i := range v.Windows {
		for _, l := range v.Windows[i].Layers {
			if l.Has(block) {
				return i
			}
		}
	}
	return -1
}

func (l *Layer) Has(block string) bool {
	for _, b := range l.Blocks {
		if b.BlockID == block {
			return true
		}
	}
	return false
}

func (l *Layer) Tiled() bool     { return l.Kind == "tiled" }
func (l *Layer) Minimized() bool { return l.State == "minimized" }

// HasLabel reports whether a block of the layer carries label.
func (l *Layer) HasLabel(label string) bool {
	for _, b := range l.Blocks {
		if b.Label == label {
			return true
		}
	}
	return false
}

// Tiled is the window's layout layer.
func (w *Window) Tiled() *Layer {
	for i := range w.Layers {
		if w.Layers[i].Tiled() {
			return &w.Layers[i]
		}
	}
	return nil
}

// Floats are the window's floating layers in session.view order.
func (w *Window) Floats() []*Layer {
	var fs []*Layer
	for i := range w.Layers {
		if !w.Layers[i].Tiled() {
			fs = append(fs, &w.Layers[i])
		}
	}
	return fs
}

// Leaves lists the block leaves under n, before sides first.
func (n *Node) Leaves() []*Node {
	if n == nil {
		return nil
	}
	if n.Split == nil {
		return []*Node{n}
	}
	return append(n.Split.Before.Leaves(), n.Split.After.Leaves()...)
}

const eps = 1e-6

// Neighbour is the block next to block on side d in layer: among the leaves
// whose rect touches block's edge on that side, the one overlapping it most
// along the other axis. ok is false when there is none.
func (l *Layer) Neighbour(block string, d Direction) (string, bool) {
	leaves := l.Layout.Leaves()
	var t *Node
	for _, n := range leaves {
		if n.BlockID == block {
			t = n
		}
	}
	if t == nil {
		return "", false
	}
	best, bestOverlap := "", 0.0
	for _, c := range leaves {
		if c == t || !touches(t.Rect, c.Rect, d) {
			continue
		}
		var o float64
		if d.Axis() == "horizontal" {
			o = overlap(t.Rect[1], t.Rect[3], c.Rect[1], c.Rect[3])
		} else {
			o = overlap(t.Rect[0], t.Rect[2], c.Rect[0], c.Rect[2])
		}
		if o > bestOverlap+eps {
			best, bestOverlap = c.BlockID, o
		}
	}
	return best, best != ""
}

// touches reports whether c sits against t's edge on side d.
func touches(t, c [4]float64, d Direction) bool {
	switch d {
	case Left:
		return near(c[0]+c[2], t[0])
	case Right:
		return near(t[0]+t[2], c[0])
	case Up:
		return near(c[1]+c[3], t[1])
	default:
		return near(t[1]+t[3], c[1])
	}
}

func near(a, b float64) bool { return math.Abs(a-b) < eps }

func overlap(a, alen, b, blen float64) float64 {
	return math.Min(a+alen, b+blen) - math.Max(a, b)
}

// SplitAround finds the innermost split of the given axis ("horizontal" or
// "vertical") on the path from the layout's root to block, and one block from
// each of its sides (for session.resize_pane).
func (l *Layer) SplitAround(block, axis string) (s *Split, before, after string, ok bool) {
	var walk func(n *Node) bool
	walk = func(n *Node) bool {
		if n == nil {
			return false
		}
		if n.Split == nil {
			return n.BlockID == block
		}
		inBefore := walk(n.Split.Before)
		if !inBefore && !walk(n.Split.After) {
			return false
		}
		// Deeper splits were checked first, so the first match is innermost.
		if s == nil && n.Split.Direction == axis {
			s = n.Split
			before = n.Split.Before.Leaves()[0].BlockID
			after = n.Split.After.Leaves()[0].BlockID
		}
		return true
	}
	walk(l.Layout)
	return s, before, after, s != nil
}
