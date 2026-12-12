package fuzzy

import (
	"reflect"
	"sort"
	"testing"
)

func TestFindPositions(t *testing.T) {
	for _, c := range []struct {
		q, text string
		pos     []int
	}{
		{"fb", "foo bar", []int{0, 4}},
		{"rsz", "resize left", []int{0, 2, 4}},
		{"lf", "resize left", []int{7, 9}},
		{"tail", "logs · tail", []int{7, 8, 9, 10}},
		{"ab", "a_b", []int{0, 2}},
		{"fsess", "farsess", []int{0, 3, 4, 5, 6}},
		{"ü", "Über", []int{0}},
	} {
		m, ok := Find(c.q, c.text)
		if !ok {
			t.Errorf("Find(%q, %q): no match", c.q, c.text)
			continue
		}
		if !reflect.DeepEqual(m.Pos, c.pos) {
			t.Errorf("Find(%q, %q) at %v, want %v", c.q, c.text, m.Pos, c.pos)
		}
	}
}

func TestFindRejects(t *testing.T) {
	for _, c := range []struct{ q, text string }{
		{"zyx", "xyz"},
		{"xyzz", "xyz"},
		{"fb", ""},
		{"log", "lg"},
		{"Log", "logs"},
		{"Ü", "über"},
	} {
		if m, ok := Find(c.q, c.text); ok {
			t.Errorf("Find(%q, %q) matched at %v, want no match", c.q, c.text, m.Pos)
		}
	}
}

func TestFindEmptyQueryMatchesEverything(t *testing.T) {
	m, ok := Find("", "anything")
	if !ok || m.Score != 0 || len(m.Pos) != 0 {
		t.Errorf("empty query: %+v %v, want score 0 and no positions", m, ok)
	}
}

func TestFindSmartCase(t *testing.T) {
	if _, ok := Find("log", "LOGS"); !ok {
		t.Error("a lower-case query should match upper-case text")
	}
	if _, ok := Find("Log", "logs"); ok {
		t.Error("an upper-case letter in the query should make it case-sensitive")
	}
}

// Ranking: the order a filter shows. Each case lists texts best first.
func TestRankingOrder(t *testing.T) {
	for _, c := range []struct {
		q     string
		texts []string
	}{
		// consecutive runs beat matches at word starts, which beat matches inside words
		{"log", []string{"logs · tail", "l o g", "catalog"}},
		// a word start beats a match inside a word
		{"fb", []string{"foo bar", "foobar"}},
		// a separator starts a word too
		{"tail", []string{"tail", "logs / tail", "catalog tail"}},
		// shorter gaps beat longer ones
		{"ab", []string{"ab", "a b", "a....b"}},
	} {
		var scores []int
		for _, s := range c.texts {
			m, ok := Find(c.q, s)
			if !ok {
				t.Fatalf("Find(%q, %q): no match", c.q, s)
			}
			scores = append(scores, m.Score)
		}
		if !sort.SliceIsSorted(scores, func(i, j int) bool { return scores[i] > scores[j] }) {
			t.Errorf("query %q: scores %v for %q, want them best first", c.q, scores, c.texts)
		}
	}
}
