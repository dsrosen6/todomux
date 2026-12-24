// Package keymap turns key presses into named actions.
//
// A [Keymap] is a named set of [Binding]s, each mapping a key or key sequence
// to an [Action] in a [Context]. A [Resolver] feeds key strings (Bubble Tea
// v2's Key.String() format) through a keymap against a stack of contexts and
// returns the action, handling key sequences, count prefixes, the pending
// buffer and sequence timeouts. The package knows nothing about Bubble Tea:
// keys are strings and time is passed in.
package keymap

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// ErrUnknownAction is returned when an override names an action that
// doesn't exist.
var ErrUnknownAction = errors.New("unknown action")

// A Binding assigns a key, or sequence of keys, to an action in a context.
type Binding struct {
	Context Context
	Keys    []string // one key, or a sequence such as ["ctrl+w", "|"]
	Action  Action
}

// Sequence returns the binding's keys as written in config and help, e.g.
// "ctrl+w |".
func (b Binding) Sequence() string { return strings.Join(b.Keys, " ") }

// Label returns the binding's keys as shown to the user: see [Label].
func (b Binding) Label() string { return Label(b.Keys) }

// Label writes a sequence of keys as shown to the user: characters typed one
// after the other go together, as in "dd", and any other key stands apart,
// as in "ctrl+w |".
func Label(keys []string) string {
	var b strings.Builder
	for i, k := range keys {
		if i > 0 && (utf8.RuneCountInString(k) > 1 || utf8.RuneCountInString(keys[i-1]) > 1) {
			b.WriteByte(' ')
		}
		b.WriteString(k)
	}
	return b.String()
}

// A Keymap is a complete, named set of bindings. Its zero value has no
// bindings. Build one with [New]; the result is always consistent: every
// binding names a defined action and context, and no two bindings in one
// context conflict.
type Keymap struct {
	name     string
	bindings []Binding
	likeVim  bool
	// index maps a context to its bound sequences ("ctrl+w |") and
	// prefixes to the sequences they start.
	exact  map[Context]map[string]Action
	prefix map[Context]map[string]bool
}

// New builds a keymap from bindings. Keys are normalized to Bubble Tea's
// modifier order. It returns an error if a binding names an unknown action
// or context, has an invalid key, or conflicts with another binding in the
// same context: the same sequence, or one sequence a prefix of the other.
func New(name string, bindings []Binding) (Keymap, error) {
	k := Keymap{
		name:   name,
		exact:  map[Context]map[string]Action{},
		prefix: map[Context]map[string]bool{},
	}
	var errs []error
	for _, b := range bindings {
		nb, err := normalizeBinding(b)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if err := k.add(nb); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", nb.Action, err))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return Keymap{}, fmt.Errorf("keymap %s: %w", name, err)
	}
	return k, nil
}

func normalizeBinding(b Binding) (Binding, error) {
	if !b.Action.Valid() {
		return Binding{}, fmt.Errorf("%w %q", ErrUnknownAction, b.Action)
	}
	if !slices.Contains(contexts, b.Context) {
		return Binding{}, fmt.Errorf("%s: unknown context %q", b.Action, b.Context)
	}
	if len(b.Keys) == 0 {
		return Binding{}, fmt.Errorf("%s: binding has no keys", b.Action)
	}
	keys := make([]string, len(b.Keys))
	for i, key := range b.Keys {
		nk, err := normalizeKey(key)
		if err != nil {
			return Binding{}, fmt.Errorf("%s: %w", b.Action, err)
		}
		keys[i] = nk
	}
	b.Keys = keys
	return b, nil
}

// add indexes b, rejecting conflicts within its context.
func (k *Keymap) add(b Binding) error {
	if k.exact[b.Context] == nil {
		k.exact[b.Context] = map[string]Action{}
		k.prefix[b.Context] = map[string]bool{}
	}
	exact, prefix := k.exact[b.Context], k.prefix[b.Context]
	seq := b.Sequence()
	if other, ok := exact[seq]; ok {
		return fmt.Errorf("%q in %s is already bound to %s", seq, b.Context, other)
	}
	if prefix[seq] {
		return fmt.Errorf("%q in %s starts a longer binding", seq, b.Context)
	}
	for i := 1; i < len(b.Keys); i++ {
		p := strings.Join(b.Keys[:i], " ")
		if other, ok := exact[p]; ok {
			return fmt.Errorf("%q in %s starts with %q, bound to %s", seq, b.Context, p, other)
		}
	}
	for i := 1; i < len(b.Keys); i++ {
		prefix[strings.Join(b.Keys[:i], " ")] = true
	}
	exact[seq] = b.Action
	k.bindings = append(k.bindings, b)
	return nil
}

// Name returns the keymap's name, e.g. "standard".
func (k Keymap) Name() string { return k.name }

// LikeVim reports whether what isn't a key behaves as in Vim too: a search
// of tasks highlights what matches and leaves every task in place, the
// command palette knows Vim's commands, text fields have modes, and a count goes with top and bottom
// (to that row), deleting and copying tasks and resizing widgets. Everything of the kind
// follows from this, and nothing from a keymap's name.
func (k Keymap) LikeVim() bool { return k.likeVim }

// Bindings returns a copy of every binding, in definition order.
func (k Keymap) Bindings() []Binding {
	out := make([]Binding, len(k.bindings))
	for i, b := range k.bindings {
		b.Keys = slices.Clone(b.Keys)
		out[i] = b
	}
	return out
}

// WithOverrides returns a copy of k in which each named action is bound to
// the given key sequences instead of its preset keys, in every context the
// preset bound it in (or for an action it leaves unbound, such as
// [ColumnResize], in the action's own contexts), except that printable keys
// are never bound in a text context, where they are text. Overrides are keyed by action name, as in the `keys`
// config; each sequence is written with spaces between keys ("ctrl+w |"). An
// empty list unbinds the action.
//
// It returns an error, wrapping [ErrUnknownAction] where relevant, if an
// action name is unknown, the keymap doesn't bind the action, a key is
// invalid, or the result has conflicting bindings.
func (k Keymap) WithOverrides(overrides map[string][]string) (Keymap, error) {
	out, bad := k.WithGoodOverrides(overrides)
	if len(bad) == 0 {
		return out, nil
	}
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(bad)) {
		errs = append(errs, fmt.Errorf("%s: %w", name, bad[name]))
	}
	return Keymap{}, fmt.Errorf("keys: %w", errors.Join(errs...))
}

// WithGoodOverrides is [Keymap.WithOverrides] without the overrides that
// can't be used: bad says what is wrong with each, by action name. Their
// actions keep the keys they have in k, but for those a good override has
// taken. Of two overrides that want the same key, the first by name is the
// good one.
func (k Keymap) WithGoodOverrides(overrides map[string][]string) (out Keymap, bad map[string]error) {
	bad = map[string]error{}
	names := slices.Sorted(maps.Keys(overrides))
	wanted := map[string][]Binding{}
	for _, name := range names {
		bindings, err := k.override(Action(name), overrides[name])
		if err != nil {
			bad[name] = err
		}
		wanted[name] = bindings
	}

	out = Keymap{name: k.name, likeVim: k.likeVim, exact: map[Context]map[string]Action{}, prefix: map[Context]map[string]bool{}}
	for _, b := range k.Bindings() {
		if _, ok := overrides[string(b.Action)]; !ok {
			_ = out.add(b) // k has no conflicts
		}
	}
	for _, name := range names {
		if bad[name] == nil {
			if err := out.addAll(wanted[name]); err != nil {
				bad[name] = err
			}
		}
	}
	for _, b := range k.Bindings() {
		if bad[string(b.Action)] != nil {
			_ = out.add(b) // unless the key is taken
		}
	}
	return out, bad
}

// override returns what binds action to seqs instead of its keys in k.
func (k Keymap) override(action Action, seqs []string) ([]Binding, error) {
	if !action.Valid() {
		return nil, fmt.Errorf("%w %q", ErrUnknownAction, action)
	}
	var ctxs []Context
	for _, b := range k.bindings {
		if b.Action == action && !slices.Contains(ctxs, b.Context) {
			ctxs = append(ctxs, b.Context)
		}
	}
	if len(ctxs) == 0 {
		ctxs = unboundByDefault[action]
	}
	if len(ctxs) == 0 {
		return nil, fmt.Errorf("not available in keymap %s", k.name)
	}
	var out []Binding
	for _, s := range seqs {
		keys, err := parseSequence(s)
		if err != nil {
			return nil, err
		}
		for _, c := range ctxs {
			if c.IsText() && isPrintable(keys[0]) {
				continue // a printable key is text there, never an action
			}
			out = append(out, Binding{Context: c, Keys: keys, Action: action})
		}
	}
	return out, nil
}

// addAll adds all of bindings, or none if one of them conflicts.
func (k *Keymap) addAll(bindings []Binding) error {
	was := k.bindings
	for _, b := range bindings {
		if err := k.add(b); err != nil {
			likeVim := k.likeVim
			*k, _ = New(k.name, was)
			k.likeVim = likeVim
			return err
		}
	}
	return nil
}

// takesMotion reports whether key, alone, starts an action with a motion
// ([Action.Operated]) in the context c.
func (k Keymap) takesMotion(c Context, key string) bool {
	return slices.ContainsFunc(k.bindings, func(b Binding) bool {
		_, _, ok := b.Action.Operated()
		return ok && b.Context == c && len(b.Keys) > 1 && b.Keys[0] == key
	})
}

// match is the outcome of looking a sequence up through a context stack.
type match struct {
	action  Action  // set when the sequence is bound
	pending bool    // the sequence starts a longer binding
	context Context // where the action or pending sequence was found
	text    bool    // no match, and a text context swallowed the lookup
}

// lookup walks stack, most specific first. The first context that binds the
// sequence, or starts a longer binding with it, wins. A text context stops
// the walk: what it doesn't bind belongs to the text field.
func (k Keymap) lookup(stack []Context, keys []string) match {
	seq := strings.Join(keys, " ")
	for _, c := range stack {
		if a, ok := k.exact[c][seq]; ok {
			return match{action: a, context: c}
		}
		if k.prefix[c][seq] {
			return match{pending: true, context: c}
		}
		if c.IsText() {
			return match{text: true}
		}
	}
	return match{}
}

// Effective returns the bindings reachable from stack, most specific
// context first: those not shadowed by a more specific context, and none
// below a text context. Help and hints are built from this.
func (k Keymap) Effective(stack []Context) []Binding {
	var out []Binding
	for _, c := range stack {
		for _, b := range k.bindings {
			if b.Context == c && k.reachable(stack, b) {
				b.Keys = slices.Clone(b.Keys)
				out = append(out, b)
			}
		}
		if c.IsText() {
			break
		}
	}
	return out
}

// reachable reports whether typing b's keys from stack resolves to b.
func (k Keymap) reachable(stack []Context, b Binding) bool {
	for i := 1; i < len(b.Keys); i++ {
		if !k.lookup(stack, b.Keys[:i]).pending {
			return false
		}
	}
	m := k.lookup(stack, b.Keys)
	return m.action == b.Action && m.context == b.Context
}

// KeysFor returns the key sequences that trigger action from stack, as
// written for display ("ctrl+w |", "dd"), in definition order.
func (k Keymap) KeysFor(action Action, stack []Context) []string {
	var out []string
	for _, b := range k.Effective(stack) {
		if b.Action == action {
			out = append(out, b.Label())
		}
	}
	return out
}

// ActionsIn returns the actions that belong to a context of stack, most
// specific context first and in help order within one: those k binds
// there, those the standard keymap binds there (so an action whose keys
// were taken away can still be found by name), and those left unbound by
// default for one of them. Each is listed once, in the first context it
// belongs to. Contexts below a text context are left out, as
// [Keymap.Effective] leaves them.
func (k Keymap) ActionsIn(stack []Context) []Action {
	var out []Action
	for _, c := range stack {
		in := map[Action]bool{}
		for _, km := range []Keymap{k, Standard()} {
			for _, b := range km.bindings {
				if b.Context == c {
					in[b.Action] = true
				}
			}
		}
		for a, cs := range unboundByDefault {
			if slices.Contains(cs, c) {
				in[a] = true
			}
		}
		for _, a := range Actions() {
			if in[a] && !slices.Contains(out, a) {
				out = append(out, a)
			}
		}
		if c.IsText() {
			break
		}
	}
	return out
}
