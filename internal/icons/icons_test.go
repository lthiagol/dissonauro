package icons

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestSetsShareKeysAndAreOneCell(t *testing.T) {
	for k, v := range Nerd {
		p, ok := Plain[k]
		if !ok {
			t.Errorf("plain has no %q", k)
		}
		if w := ansi.StringWidth(v); w != 1 {
			t.Errorf("nerd %q is %d cells wide", k, w)
		}
		if w := ansi.StringWidth(p); p != "" && w != 1 {
			t.Errorf("plain %q is %d cells wide", k, w)
		}
	}
	for k := range Plain {
		if _, ok := Nerd[k]; !ok {
			t.Errorf("nerd has no %q", k)
		}
	}
}

func TestUse(t *testing.T) {
	defer Use("nerd")
	if err := Use("emoji"); err == nil {
		t.Error("Use(emoji) is no error")
	}
	if err := Use("plain"); err != nil {
		t.Fatal(err)
	}
	if State("weird") != "○" || Prefix("places") != "" || State(Blocked) != "◉" {
		t.Errorf("plain: %q %q %q", State("weird"), Prefix("places"), State(Blocked))
	}
	Use("nerd")
	if Prefix("places") != Nerd["places"]+" " || State("places") != Nerd[Idle] {
		t.Errorf("nerd: %q %q", Prefix("places"), State("places"))
	}
}
