// Package fuzzy is the matcher of the overlay's filters (docs/overlay.md,
// "Filters"): fzf-style subsequence matching. The query's runes must occur in
// the text in order; the score says how well they fit, so a ranked list puts
// the match a person means first.
package fuzzy

import (
	"math"
	"strings"
	"unicode"
)

// Match is a query that fits a text: its score (higher is better) and the
// positions, in runes of the text, of the query's runes in order.
type Match struct {
	Score int
	Pos   []int
}

// The scores, in points. A matched rune earns hit; a rune that starts a word
// or the text earns a bonus, and the text's first rune a bigger one; a rune
// right after the previous match earns consecutive. Text skipped between two
// matches costs gap a rune, and text skipped before the first one costs lead a
// rune, up to leadMax runes.
const (
	hit         = 1
	wordStart   = 8
	textStart   = 12
	consecutive = 10
	gap         = 1
	lead        = 1
	leadMax     = 16
	none        = math.MinInt
)

// separators end a word: a rune right after one starts a word.
const separators = " /-_›"

// Find matches query in text. An empty query matches every text with score 0.
// Matching ignores case unless query has an upper-case letter (smart case).
// Find returns the best-scoring way the query fits; ok is false when it does
// not fit.
func Find(query, text string) (Match, bool) {
	q := []rune(query)
	if len(q) == 0 {
		return Match{}, true
	}
	t := []rune(text)
	cmp := t
	if !hasUpper(q) {
		q = lower(q)
		cmp = lower(t)
	}
	n := len(q)
	// best[i][j] is the best score of a fit for q[:i+1] that puts q[i] at
	// t[j]; from[i][j] is the position of q[i-1] in that fit.
	best := make([][]int, n)
	from := make([][]int, n)
	for i := range best {
		best[i] = make([]int, len(t))
		from[i] = make([]int, len(t))
	}
	for i := 0; i < n; i++ {
		// run is the best of best[i-1][k] less gap for each rune skipped
		// between k and j, over every k before j; runAt is its k.
		run, runAt := none, -1
		for j := range t {
			best[i][j], from[i][j] = none, -1
			if i == 0 {
				if cmp[j] == q[0] {
					best[0][j] = hit + boundary(t, j) - min(j, leadMax)*lead
				}
				continue
			}
			if j == 0 {
				continue
			}
			if run != none {
				run -= gap
			}
			if p := best[i-1][j-1]; p != none && (run == none || p > run) {
				run, runAt = p, j-1
			}
			if cmp[j] != q[i] {
				continue
			}
			score, at := none, -1
			if p := best[i-1][j-1]; p != none {
				score, at = p+consecutive, j-1
			}
			if run != none && (score == none || run > score) {
				score, at = run, runAt
			}
			if score != none {
				best[i][j] = score + hit + boundary(t, j)
				from[i][j] = at
			}
		}
	}
	end, endScore := -1, none
	for j := range t {
		if s := best[n-1][j]; s != none && (endScore == none || s > endScore) {
			end, endScore = j, s
		}
	}
	if end < 0 {
		return Match{}, false
	}
	pos := make([]int, n)
	for i, j := n-1, end; i >= 0; i-- {
		pos[i] = j
		j = from[i][j]
	}
	return Match{Score: endScore, Pos: pos}, true
}

// boundary is the bonus for a match at t[j]: the text's start, or a word's.
func boundary(t []rune, j int) int {
	switch {
	case j == 0:
		return wordStart + textStart
	case strings.ContainsRune(separators, t[j-1]):
		return wordStart
	}
	return 0
}

func hasUpper(q []rune) bool {
	for _, r := range q {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

// lower folds each rune, so the runes keep their positions.
func lower(rs []rune) []rune {
	out := make([]rune, len(rs))
	for i, r := range rs {
		out[i] = unicode.ToLower(r)
	}
	return out
}
