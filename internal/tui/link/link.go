// Package link finds the web address in a task's text.
package link

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// scheme is how a link starts. No other kind of address is one: it could start
// any program, and an assistant or another machine can write a task's text.
// (?i) would let the ſ of "httpſ" through.
var scheme = regexp.MustCompile(`[hH][tT][tT][pP][sS]?://`)

// label is a Markdown link up to its address.
var label = regexp.MustCompile(`\[[^\[\]]*\]\(\s*<?`)

// openers are the brackets that text can stand in, by what closes each.
var openers = map[rune]rune{
	')': '(', ']': '[', '}': '{', '”': '“', '»': '«', '）': '（', '】': '【', '」': '「', '』': '『', '》': '《',
}

// around is what isn't part of an address at its end: punctuation, and brackets
// that nothing closes.
const around = ".,:;!?*_~|…‘’。，、；：！？" + "([{“«（【「『《"

// First returns the first link in text, or "" when there is none: an address
// that starts with http:// or https://, whatever the case. Punctuation around
// it isn't part of it, nor are the brackets or quotes it stands in, but
// brackets within it are. Of a Markdown link it is the address, even if the
// link's text is one too.
func First(text string) string {
	for at := 0; ; {
		loc := scheme.FindStringIndex(text[at:])
		if loc == nil {
			return ""
		}
		start, rest := at+loc[0], at+loc[1]
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		if before == '+' || before < utf8.RuneSelf && (unicode.IsLetter(before) || unicode.IsDigit(before)) {
			// Another kind, such as git+https: none of it is a link.
			end := strings.IndexFunc(text[rest:], unicode.IsSpace)
			if end < 0 {
				return ""
			}
			at = rest + end
			continue
		}
		for _, l := range label.FindAllStringIndex(text, -1) {
			if l[0] < start && start < l[1] {
				if target := scheme.FindStringIndex(text[l[1]:]); target != nil && target[0] == 0 {
					start, rest, before = l[1], l[1]+target[1], '('
				}
				break
			}
		}
		if a := address(text[rest:], before); a != "" {
			// Not every opener knows a scheme in capitals.
			return strings.ToLower(text[start:rest]) + a
		}
		at = rest
	}
}

// address returns what of s, the text after a link's scheme, belongs to the
// link, or "" when no host follows. before is the character before the link.
func address(s string, before rune) string {
	seen := map[rune]int{} // how many of each character, less the openers closed
	end := strings.IndexFunc(s, func(r rune) bool {
		if opener, ok := openers[r]; ok {
			seen[opener]--
			return seen[opener] < 0 // it closes one from before the link
		}
		seen[r]++
		quote := r == before && (r == '"' || r == '\'')
		return quote || unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune("<>`", r)
	})
	if end >= 0 {
		s = s[:end]
	}
	s = trim(s)
	if first, _ := utf8.DecodeRuneInString(s); first != '[' && !unicode.IsLetter(first) && !unicode.IsDigit(first) {
		return ""
	}
	return s
}

// trim takes the punctuation off the end of an address. A quote stays when it
// closes one within it.
func trim(s string) string {
	for s != "" {
		last, size := utf8.DecodeLastRuneInString(s)
		quote := (last == '"' || last == '\'') && strings.Count(s, string(last))%2 == 1
		if !quote && !strings.ContainsRune(around, last) {
			break
		}
		s = s[:len(s)-size]
	}
	return s
}
