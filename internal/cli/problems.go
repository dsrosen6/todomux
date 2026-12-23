package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/theme"
)

// A Problem is something the config file or the environment says that can't
// be used: a value that isn't allowed, or a setting there isn't. todomux
// goes on without it. (A problem with one of the [atLaunch] settings is an
// error instead.) Or it is a warning about what todomux does use: see
// [loaded.warnings].
type Problem struct {
	// Name is the setting's, as the config file spells it, "keys: " and an
	// action's for one entry of keys, "colors: " and a color's for one of
	// colors, or the environment variable's. It is empty for a warning
	// about the config file as a whole.
	Name string
	// Wrong says what is wrong, such as `"big" isn't valid`, and Allowed
	// what would be right, if that can be said in a few words.
	Wrong, Allowed string
	// Using is what is used instead, if anything is.
	Using string
	// Line tells the config file's line from any other, for
	// [Settings.RemoveLines]. It is empty for an environment variable and
	// for a warning: there is nothing to remove.
	Line string
	// Variable is set for an environment variable, and Warning for what is
	// in use all the same.
	Variable, Warning bool

	// key is the setting it is about, "" for one there isn't, and entry the
	// name of the one it is about in a setting made of entries.
	key, entry string
}

// String is the problem in one line.
func (p Problem) String() string {
	s := p.reason()
	if p.Name != "" {
		s = p.Name + ": " + s
	}
	if p.Using != "" {
		s += ", using " + p.Using
	}
	return s
}

// where is what it is in, for `config show`.
func (p Problem) where() string {
	if p.Variable {
		return p.Name
	}
	return "file"
}

func (p Problem) reason() string {
	if p.Allowed == "" {
		return p.Wrong
	}
	return p.Wrong + " (" + p.Allowed + ")"
}

// Problems are what is ignored of the configuration, and the warnings about
// it.
type Problems struct {
	// File is the config file's name, and Path where it is, with ~ for the
	// home directory.
	File, Path string
	List       []Problem
}

// Problems returns what is ignored of the config file and the environment,
// the file's lines first, in its order, and then the warnings.
func (s *Settings) Problems() Problems {
	s.l.mu.Lock()
	defer s.l.mu.Unlock()
	path := s.l.paths.Config
	if rest, ok := s.l.inHome(path); ok {
		path = filepath.Join("~", rest)
	}
	return Problems{File: filepath.Base(path), Path: path, List: slices.Concat(s.l.ignored, s.l.warnings())}
}

// inHome returns where in the home directory path is, if it is in it.
func (l *loaded) inHome(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, l.home+string(filepath.Separator))
	return rest, ok && l.home != ""
}

// goodToken is how many characters a token has before todomux stops warning
// that it is short.
const goodToken = 16

// warnings are about what is in use but should be put right. None of them
// says anything of a secret but that there is one.
func (l *loaded) warnings() []Problem {
	var out []Problem
	if l.used.missing && l.named {
		out = append(out, Problem{Warning: true, Wrong: "there is no such file", Using: "the defaults"})
	}
	if l.used.shared {
		entries, _ := l.used.entries() // it was read before
		if secrets := secretsIn(entries); len(secrets) > 0 {
			out = append(out, Problem{
				Warning: true,
				Wrong:   "it holds " + strings.Join(secrets, " and ") + ", and others on this machine can read it",
				Allowed: "`chmod 600 " + l.shellPath(l.paths.Config) + "` keeps it to you",
			})
		}
	}
	if n := len(l.cfg.Token); n > 0 && n < goodToken {
		p := Problem{
			Warning: true, Name: "token",
			Wrong:   fmt.Sprintf("shorter than %d characters, so it may be guessed", goodToken),
			Allowed: "`openssl rand -hex 32` makes a good one",
		}
		if o := l.origins["token"]; o.kind == fromEnv {
			p.Name, p.Variable = o.name, true
		}
		out = append(out, p)
	}
	return out
}

// shellPath is path as a shell takes it in any directory, short where it is
// in the home directory.
func (l *loaded) shellPath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if rest, ok := l.inHome(path); ok && plainWord.MatchString(rest) {
		return "~/" + rest
	}
	return shellQuote(path)
}

// RemoveLines removes from the config file those of lines, each a
// [Problem.Line], that are still there and still can't be used. Nothing else
// in the file changes but its spacing. What the file says then is in use.
func (s *Settings) RemoveLines(lines []string) error {
	s.l.mu.Lock()
	defer s.l.mu.Unlock()
	var failed error
	err := editConfig(s.l.paths.Config, func(entries []jsonEntry) ([]jsonEntry, bool) {
		var bad []string
		if bad, failed = s.l.badLines(entries); failed != nil {
			return nil, false
		}
		bad = slices.DeleteFunc(bad, func(line string) bool { return !slices.Contains(lines, line) })
		return withoutLines(entries, bad), len(bad) > 0
	})
	if err = errors.Join(err, failed); err != nil {
		return err
	}
	s.l.take(readConfigFile(s.l.paths.Config))
	return s.l.problem
}

// badLines returns the lines that couldn't be used in a config file of
// entries.
func (l *loaded) badLines(entries []jsonEntry) ([]string, error) {
	data, err := writeObject(entries)
	if err != nil {
		return nil, err
	}
	as, err := l.merge(configFile{data: data})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range as.fileProblems() {
		out = append(out, p.Line)
	}
	return out, nil
}

// composite are the settings made of entries, each of which is a line of its
// own.
var composite = []string{"keys", "colors"}

// withoutLines returns entries without lines. Where they were all of keys or
// colors, that goes too.
func withoutLines(entries []jsonEntry, lines []string) []jsonEntry {
	var out []jsonEntry
	for _, e := range entries {
		if slices.Contains(lines, lineOf(e)) {
			continue
		}
		setting := strings.ToLower(e.key) // as viper reads keys
		if inner, err := readObject(e.value); err == nil && slices.Contains(composite, setting) {
			left := slices.DeleteFunc(slices.Clone(inner), func(i jsonEntry) bool { return slices.Contains(lines, lineOf(i, setting)) })
			if len(left) == 0 && len(inner) > 0 {
				continue
			}
			if b, err := writeObject(left); err == nil && len(left) < len(inner) {
				e.value = b
			}
		}
		out = append(out, e)
	}
	return out
}

// lineOf is the [Problem.Line] of e, a member of the object named by in. It
// gives nothing away: a setting todomux doesn't know may be a token with its
// name mistyped.
func lineOf(e jsonEntry, in ...string) string {
	var value bytes.Buffer
	_ = json.Compact(&value, e.value) // it was read as JSON
	sum := sha256.Sum256([]byte(strings.Join(append(in, e.key, value.String()), "\x00")))
	return hex.EncodeToString(sum[:])
}

// fileProblems are the ignored lines of the config file.
func (l *loaded) fileProblems() []Problem {
	return slices.DeleteFunc(slices.Clone(l.ignored), func(p Problem) bool { return p.Line == "" })
}

// ignoredInFile is the ignored lines of the config file as text, "" for none.
func (l *loaded) ignoredInFile() string {
	var b strings.Builder
	for _, p := range l.fileProblems() {
		fmt.Fprintln(&b, p)
	}
	return b.String()
}

// warn prints what is ignored of the configuration and the warnings about it,
// a line each.
func (l *loaded) warn(w io.Writer) {
	printWarnings(w, l.paths.Config, slices.Concat(l.ignored, l.warnings()))
}

// printWarnings prints problems with the config file at path, or with
// environment variables.
func printWarnings(w io.Writer, path string, problems []Problem) {
	for _, p := range problems {
		where := "config file " + path + ": "
		if p.Variable {
			where = "environment variable "
		}
		fmt.Fprintln(w, quoted(fmt.Sprintf("Warning: %s%s", where, p)))
	}
}

// An ignoredError is what an open app says of the config file's ignored
// lines, in its one line.
type ignoredError struct {
	file     string
	problems []Problem
}

func (e *ignoredError) Error() string {
	texts := make([]string, len(e.problems))
	for i, p := range e.problems {
		texts[i] = p.String()
	}
	if len(texts) == 1 {
		return e.file + ": " + texts[0]
	}
	return fmt.Sprintf("%s has %d problems: %s", e.file, len(texts), strings.Join(texts, "; "))
}

// sifted is what the config file says, sorted into what can be used and
// what can't.
type sifted struct {
	// good has one member for each setting the file sets, named as
	// todomux names it.
	good []jsonEntry
	// problems are in the file's order, in groups: those of the entries of
	// keys and colors, found later, go in the group that is there for them.
	problems [][]Problem
	// at is which group that is, by setting.
	at map[string]int
}

// all returns the problems there are.
func (s *sifted) all() []Problem { return slices.Concat(s.problems...) }

// entries returns the members of key, a setting made of them, if the file has
// it, and where in good it is. There is nothing to do if at is negative.
func (s *sifted) entries(key string) (entries []jsonEntry, at int, err error) {
	at = slices.IndexFunc(s.good, func(g jsonEntry) bool { return g.key == key })
	if at < 0 || isNull(s.good[at].value) {
		return nil, -1, nil
	}
	entries, err = readObject(s.good[at].value)
	return entries, at, err
}

// sift sorts the members of a config file, but leaves the entries of keys to
// [sifted.bind] and those of colors to [sifted.color]. Where a setting is there more than once, the last that can
// be used counts.
func sift(entries []jsonEntry) sifted {
	s := sifted{at: map[string]int{}}
	for _, e := range entries {
		st, known := lookupSetting(strings.ToLower(e.key)) // as viper reads keys
		switch {
		case !known:
			s.problems = append(s.problems, []Problem{{Name: written(e.key), Wrong: "not a setting todomux knows", Line: lineOf(e)}})
		case slices.Contains(atLaunch, st.key) || isNull(e.value) || st.valid(valueOf(e.value)):
			s.good = slices.DeleteFunc(s.good, func(g jsonEntry) bool { return g.key == st.key })
			s.good = append(s.good, jsonEntry{st.key, e.value})
			if slices.Contains(composite, st.key) {
				s.at[st.key] = len(s.problems)
				s.problems = append(s.problems, nil)
			}
		default:
			s.problems = append(s.problems, []Problem{{
				Name: written(e.key), Wrong: shown(string(e.value)) + " isn't valid", Allowed: st.want, Line: lineOf(e), key: st.key,
			}})
		}
	}
	return s
}

// bind returns the keymap called preset with the bindings in keys, less the
// entries that can't be used in it, which become problems.
func (s *sifted) bind(preset string) (keymap.Keymap, error) {
	k, err := keymap.Preset(preset)
	if err != nil {
		return k, err
	}
	entries, at, err := s.entries("keys")
	if err != nil || at < 0 {
		return k, err
	}
	lists, last := map[string][]string{}, map[string]int{}
	for i, e := range entries {
		if list, ok := keyList(e.value); ok {
			name := strings.ToLower(e.key)
			lists[name], last[name] = list, i
		}
	}
	k, bad := k.WithGoodOverrides(lists)

	var good []jsonEntry
	var problems []Problem
	for i, e := range entries {
		name := strings.ToLower(e.key)
		p := Problem{Name: "keys: " + written(e.key), Line: lineOf(e, "keys"), key: "keys", entry: name}
		_, isList := keyList(e.value)
		switch err := bad[name]; {
		case !keymap.Action(name).Valid():
			p.Wrong, p.Allowed = "not an action todomux knows", "the names are in docs/keys.md at github.com/dsrosen6/todomux"
		case !isList:
			p.Wrong, p.Allowed = shown(string(e.value))+" isn't valid", `a list of keys, such as ["a", "n"]`
		case last[name] != i:
			continue // there again below
		case err == nil:
			good = append(good, jsonEntry{name, e.value})
			continue
		default:
			p.Wrong = clean(err.Error())
		}
		problems = append(problems, p)
	}
	s.problems[s.at["keys"]] = problems
	s.good[at].value, err = writeObject(good)
	return k, err
}

// color takes the entries of colors that can't be used out, which become
// problems.
func (s *sifted) color() error {
	entries, at, err := s.entries("colors")
	if err != nil || at < 0 {
		return err
	}
	// Of two that can be used the last counts, as everywhere in the file.
	var good []jsonEntry
	var problems []Problem
	for _, e := range entries {
		name := strings.ToLower(e.key)
		p := Problem{Name: "colors: " + written(e.key), Line: lineOf(e, "colors"), key: "colors", entry: name}
		value, isColor := colorValue(e.value)
		switch {
		case !slices.Contains(theme.ColorNames(), name):
			p.Wrong, p.Allowed = "not a color todomux knows", eitherOf(theme.ColorNames())
		case !isColor:
			p.Wrong, p.Allowed = shown(string(e.value))+" isn't valid", `a hex color such as "#FF9E64", or a terminal color number from 0 to 255`
		default:
			good = append(slices.DeleteFunc(good, func(g jsonEntry) bool { return g.key == name }), jsonEntry{name, value})
			continue
		}
		problems = append(problems, p)
	}
	s.problems[s.at["colors"]] = problems
	s.good[at].value, err = writeObject(good)
	return err
}

// colorValue reads an entry of colors as the JSON string it stands for: a
// number may be there without quotes.
func colorValue(raw json.RawMessage) (json.RawMessage, bool) {
	text := string(bytes.TrimSpace(raw))
	if s, ok := valueOf(raw).(string); ok {
		text = s
	}
	if _, ok := theme.ParseColor(text); !ok {
		return nil, false
	}
	quoted, err := json.Marshal(text)
	return quoted, err == nil
}

// keyList reads an entry of keys, reporting whether it is a list of strings.
func keyList(raw json.RawMessage) ([]string, bool) {
	list, ok := valueOf(raw).([]any)
	out := make([]string, 0, len(list))
	for _, v := range list {
		s, isString := v.(string)
		ok = ok && isString
		out = append(out, s)
	}
	return out, ok
}

// boundTo lists the keys that the action called name has in k.
func boundTo(k keymap.Keymap, name string) string {
	var seqs []string
	for _, b := range k.Bindings() {
		if s := b.Sequence(); string(b.Action) == name && !slices.Contains(seqs, s) {
			seqs = append(seqs, s)
		}
	}
	switch {
	case !keymap.Action(name).Valid():
		return ""
	case len(seqs) == 0:
		return "no key"
	}
	return strings.Join(seqs, ", ")
}

// written is a name from the config file, safe to print.
func written(name string) string {
	if c := clean(name); c != "" {
		return c
	}
	return strconv.Quote(name)
}

// shown is a value from the config file or the environment, safe to print
// and cut short.
func shown(value string) string {
	var b bytes.Buffer
	if json.Compact(&b, []byte(value)) == nil {
		value = b.String()
	}
	return ansi.Truncate(clean(value), 40, "…")
}

func isNull(raw json.RawMessage) bool { return string(bytes.TrimSpace(raw)) == "null" }

func valueOf(raw json.RawMessage) any {
	var v any
	_ = json.Unmarshal(raw, &v) // it was read as JSON
	return v
}
