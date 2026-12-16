package keymap

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Keys are strings in the format of Bubble Tea v2's Key.String(): "a", "|",
// "?", "space", "enter", "ctrl+w", "shift+up". A key sequence is written
// with spaces between keys, e.g. "ctrl+w |".

// modifiers in the order Bubble Tea prints them.
var modifiers = []string{"ctrl", "alt", "shift", "meta", "hyper", "super"}

// namedKeys are the non-printable key names Bubble Tea prints, apart from
// function keys (f1 to f63).
var namedKeys = map[string]bool{
	"enter": true, "tab": true, "backspace": true, "esc": true, "space": true,
	"up": true, "down": true, "left": true, "right": true,
	"home": true, "end": true, "pgup": true, "pgdown": true,
	"insert": true, "delete": true, "begin": true, "find": true, "select": true,
}

// parseSequence splits a written key sequence into canonical keys.
func parseSequence(s string) ([]string, error) {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return nil, fmt.Errorf("empty key sequence")
	}
	keys := make([]string, len(fields))
	for i, f := range fields {
		k, err := normalizeKey(f)
		if err != nil {
			return nil, err
		}
		keys[i] = k
	}
	return keys, nil
}

// normalizeKey checks that k names a key and returns it with its modifiers
// in Bubble Tea's order, so "shift+ctrl+up" matches what Bubble Tea sends.
func normalizeKey(k string) (string, error) {
	mods, base := splitKey(k)
	if !validBase(base) {
		return "", fmt.Errorf("unknown key %q", k)
	}
	seen := map[string]bool{}
	if mods != "" {
		for m := range strings.SplitSeq(mods, "+") {
			if !isModifier(m) || seen[m] {
				return "", fmt.Errorf("unknown key %q: bad modifier %q", k, m)
			}
			seen[m] = true
		}
	}
	var b strings.Builder
	for _, m := range modifiers {
		if seen[m] {
			b.WriteString(m + "+")
		}
	}
	b.WriteString(base)
	return b.String(), nil
}

// splitKey splits k into its modifiers ("ctrl+alt") and base key ("w"). The
// "+" key is a base key too: "ctrl++" is ctrl and "+".
func splitKey(k string) (mods, base string) {
	if k == "+" {
		return "", "+"
	}
	if m, ok := strings.CutSuffix(k, "++"); ok {
		return m, "+"
	}
	if m, b, ok := strings.CutLast(k, "+"); ok {
		return m, b
	}
	return "", k
}

func isModifier(m string) bool { return slices.Contains(modifiers, m) }

func validBase(base string) bool {
	if namedKeys[base] || isFunctionKey(base) {
		return true
	}
	return utf8.RuneCountInString(base) == 1 && base != " "
}

// isFunctionKey reports whether base is f1 to f63.
func isFunctionKey(base string) bool {
	n, ok := strings.CutPrefix(base, "f")
	if !ok {
		return false
	}
	i, err := strconv.Atoi(n)
	return err == nil && i >= 1 && i <= 63 && strconv.Itoa(i) == n
}

// isDigit reports whether k is a count digit.
func isDigit(k string) bool {
	return len(k) == 1 && k[0] >= '0' && k[0] <= '9'
}

// isPrintable reports whether k types text: a single character or space.
func isPrintable(k string) bool {
	return k == "space" || utf8.RuneCountInString(k) == 1
}
