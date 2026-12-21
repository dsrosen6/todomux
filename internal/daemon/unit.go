package daemon

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// unitMark starts every unit file todomux writes, and tells it from one
// somebody else wrote.
const unitMark = "# Written by todomux serve install"

// formatUnit is the systemd unit that runs s.
//
// It is Type=notify so that starting it waits until the server listens, and
// fails if it doesn't (see [Ready]). A start limit of 0 never gives up, so
// that an address which comes up late at boot, such as a VPN's, is only a
// matter of time.
func formatUnit(s Spec) (string, error) {
	for _, v := range append([]string{s.Binary, s.DataHome}, s.Args...) {
		if !utf8.ValidString(v) || strings.ContainsFunc(v, unicode.IsControl) {
			return "", fmt.Errorf("%q has characters a systemd service can't hold", v)
		}
	}
	if !filepath.IsAbs(s.Binary) || strings.ContainsAny(s.Binary, `"'\`) {
		return "", fmt.Errorf("systemd can't run %s: it needs an absolute path with no quotes or backslashes", s.Binary)
	}
	// systemd expands $ in arguments, but not in the program's path.
	exec := []string{quote(s.Binary)}
	for _, a := range s.Args {
		exec = append(exec, quote(strings.ReplaceAll(a, "$", "$$")))
	}
	return unitMark + `, which overwrites changes made here.
# To keep your own, use: systemctl --user edit todomux
[Unit]
Description=todomux server
Documentation=https://github.com/dsrosen6/todomux
StartLimitIntervalSec=0

[Service]
Type=notify
ExecStart=` + strings.Join(exec, " ") + `
Environment=` + quote("XDG_DATA_HOME="+s.DataHome) + `
UnsetEnvironment=TODOMUX_DB TODOMUX_TOKEN
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
`, nil
}

// quote writes one word of a unit's setting so that systemd reads it back
// as it is.
func quote(s string) string {
	s = strings.ReplaceAll(s, "%", "%%")
	plain := func(r rune) bool {
		return r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r)) || strings.ContainsRune("/._-:=@%+,", r)
	}
	if s != "" && strings.IndexFunc(s, func(r rune) bool { return !plain(r) }) < 0 {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// parseUnit reads back a unit formatUnit wrote, which may have been edited
// since.
func parseUnit(unit string) (Spec, error) {
	var s Spec
	for line := range strings.Lines(unit) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch strings.TrimSpace(key) {
		case "ExecStart":
			words, err := unquote(value)
			if err != nil {
				return Spec{}, fmt.Errorf("reading its ExecStart: %w", err)
			}
			if len(words) == 0 {
				continue
			}
			s.Binary, s.Args = words[0], words[1:]
			for i, a := range s.Args {
				s.Args[i] = strings.ReplaceAll(a, "$$", "$")
			}
		case "Environment":
			words, err := unquote(value)
			if err != nil {
				return Spec{}, fmt.Errorf("reading its Environment: %w", err)
			}
			for _, w := range words {
				if v, ok := strings.CutPrefix(w, "XDG_DATA_HOME="); ok {
					s.DataHome = v
				}
			}
		}
	}
	if len(s.Args) == 0 || s.Args[0] != "serve" {
		return Spec{}, errors.New("it doesn't run `todomux serve`")
	}
	return s, nil
}

// unquote splits a setting into the words quote wrote. Anything quote
// doesn't write, such as a %h, is an error.
func unquote(s string) ([]string, error) {
	var words []string
	var word strings.Builder
	in, quoted := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"':
			in, quoted = true, !quoted
		case !quoted && (c == ' ' || c == '\t'):
			if in {
				words = append(words, word.String())
				word.Reset()
				in = false
			}
		case c == '\\' || c == '%':
			next := s[i+1:]
			if next == "" || next[0] != c && (c != '\\' || next[0] != '"') {
				return nil, fmt.Errorf("can't read %q", s)
			}
			in = true
			word.WriteByte(next[0])
			i++
		default:
			in = true
			word.WriteByte(c)
		}
	}
	if quoted {
		return nil, fmt.Errorf("a quote isn't closed in %q", s)
	}
	if in {
		words = append(words, word.String())
	}
	return words, nil
}
