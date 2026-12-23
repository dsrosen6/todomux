package search

import (
	"slices"
	"strings"
	"unicode"
)

// A Query is the words typed into a search. A task matches when every
// word matches some text of it, in any order and ignoring case. A word
// matches as a straight run anywhere in a text ("fix" finds "prefix"), or
// as letters in order, allowed to skip, within one word of the text and
// starting at its first letter ("appt" finds "appointment"). A word with
// anything but letters and digits in it, such as "12/18" or "v1.2",
// matches only as a straight run.
//
// This is stricter than the command palette's matching, whose letters may
// be spread over a whole name: tasks hold far more text, where that
// would match nearly everything.
type Query struct {
	words []word
}

// word is one typed word, folded.
type word struct {
	runes []rune
	// skips is set when its letters may skip: it has no punctuation.
	skips bool
}

// NewQuery returns the query typed as s.
func NewQuery(s string) Query {
	var q Query
	for f := range strings.FieldsSeq(s) {
		r := fold(f)
		skips := !slices.ContainsFunc(r, func(r rune) bool { return !isWordRune(r) })
		q.words = append(q.words, word{runes: r, skips: skips})
	}
	return q
}

// Empty reports whether nothing but spaces was typed, so everything
// matches.
func (q Query) Empty() bool { return len(q.words) == 0 }

// same reports whether q and o have the same words.
func (q Query) same(o Query) bool {
	return slices.EqualFunc(q.words, o.words, func(a, b word) bool { return slices.Equal(a.runes, b.runes) })
}

// Matches reports whether every word matches in at least one of texts.
func (q Query) Matches(texts []string) bool {
	folded := make([][]rune, len(texts))
	for i, t := range texts {
		folded[i] = fold(t)
	}
	for _, w := range q.words {
		if !slices.ContainsFunc(folded, func(t []rune) bool { return w.mark(t, nil) }) {
			return false
		}
	}
	return true
}

// Score reports whether every word matches in text, and if so how well:
// higher is better. Best is a text that is what was typed, then one that
// starts with it; then it goes by how many words start a word of the text,
// and how many are anywhere in it as a straight run.
func (q Query) Score(text string) (score int, ok bool) {
	t := fold(text)
	var typed []rune
	for i, w := range q.words {
		n := w.score(t)
		if n == 0 {
			return 0, false
		}
		score += n
		if i > 0 {
			typed = append(typed, ' ')
		}
		typed = append(typed, w.runes...)
	}
	// More than the words can score between them.
	whole := len(q.words)*wordStart + 1
	switch {
	case slices.Equal(t, typed):
		score += 2 * whole
	case len(t) > len(typed) && slices.Equal(t[:len(typed)], typed):
		score += whole
	}
	return score, true
}

// How well one word matches a text, worst first; 0 is not at all.
const (
	skipped   = iota + 1 // its letters skip some
	run                  // a straight run inside a word
	wordStart            // a straight run from a word's start
)

// score says how well w matches in text.
func (w word) score(text []rune) int {
	best := 0
	for i := 0; i+len(w.runes) <= len(text); i++ {
		if !slices.Equal(text[i:i+len(w.runes)], w.runes) {
			continue
		}
		if i == 0 || !isWordRune(text[i-1]) {
			return wordStart
		}
		best = run
	}
	if best == 0 && w.mark(text, nil) {
		return skipped
	}
	return best
}

// marks returns which runes of text the query's words match, or nil when
// none does.
func (q Query) marks(text string) []bool {
	t := fold(text)
	out := make([]bool, len(t))
	hit := false
	for _, w := range q.words {
		if w.mark(t, out) {
			hit = true
		}
	}
	if !hit {
		return nil
	}
	return out
}

// mark reports whether w matches in text, setting out, unless it is nil,
// for the runes matched: each straight run, or when there is none, the
// letters matched in each word of text.
func (w word) mark(text []rune, out []bool) bool {
	n, hit := len(w.runes), false
	for i := 0; i+n <= len(text); i++ {
		if !slices.Equal(text[i:i+n], w.runes) {
			continue
		}
		hit = true
		if out == nil {
			return true
		}
		for j := i; j < i+n; j++ {
			out[j] = true
		}
	}
	if hit || !w.skips {
		return hit
	}
	for start := 0; start < len(text); {
		if !isWordRune(text[start]) {
			start++
			continue
		}
		end := start
		for end < len(text) && isWordRune(text[end]) {
			end++
		}
		if at := w.skipping(text[start:end]); at != nil {
			hit = true
			if out == nil {
				return true
			}
			for _, j := range at {
				out[start+j] = true
			}
		}
		start = end
	}
	return hit
}

// skipping returns where w's letters are in s, one word of a text, in
// order from its first letter, or nil when they aren't.
func (w word) skipping(s []rune) []int {
	if len(w.runes) > len(s) || s[0] != w.runes[0] {
		return nil
	}
	at := make([]int, 0, len(w.runes))
	for j, r := range s {
		if r == w.runes[len(at)] {
			at = append(at, j)
			if len(at) == len(w.runes) {
				return at
			}
		}
	}
	return nil
}

// fold returns s's runes without their case, one for one, so a place in
// them is the same place in s.
func fold(s string) []rune {
	r := []rune(s)
	for i, c := range r {
		// By way of upper case, so that letters with two lower-case
		// forms (σ and ς) are the same.
		r[i] = unicode.ToLower(unicode.ToUpper(c))
	}
	return r
}

// isWordRune reports whether r is part of a word: a letter or digit, or
// an accent joined to one.
func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
}
