package keymap

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// SequenceTimeout is how long a pending key sequence waits for its next key,
// unless it started in a prefix context or takes a motion ([Action.Operated]),
// when it waits indefinitely.
const SequenceTimeout = time.Second

// maxCount caps count prefixes so typing many digits can't overflow.
const maxCount = 99999

// An Outcome says what a key did.
type Outcome int

const (
	// Unbound: the key matches no binding. In a text context it is text
	// for the text field; elsewhere the TUI ignores it. Any pending count
	// is dropped.
	Unbound Outcome = iota
	// Resolved: the key completed a binding; Result.Action is set.
	Resolved
	// Pending: the key started or continued a sequence, or typed a count
	// digit. Show [Resolver.Pending] in the status line.
	Pending
	// Discarded: the key didn't continue the pending sequence. The
	// sequence and the key are dropped, as tmux does after its prefix; this
	// is how esc clears pending keys.
	Discarded
)

// A Result is what a key resolved to.
type Result struct {
	Outcome Outcome
	Action  Action // set when Outcome is Resolved
	Count   int    // the count typed with the action; 0 when none
}

// A Resolver turns a stream of keys into actions through a keymap. It holds
// the pending sequence and count between keys. It is not safe for
// concurrent use; the TUI owns one.
type Resolver struct {
	keymap  Keymap
	keys    []string  // pending sequence
	count   int       // pending count, 0 when none
	motion  bool      // whether the pending sequence takes a motion
	steps   int       // the pending count of that motion, 0 when none
	timeout bool      // whether the pending sequence times out
	since   time.Time // when the pending sequence's last key arrived
}

// NewResolver returns a resolver over k.
func NewResolver(k Keymap) *Resolver {
	return &Resolver{keymap: k}
}

// Keymap returns the keymap the resolver uses.
func (r *Resolver) Keymap() Keymap { return r.keymap }

// Feed resolves key, pressed at now, against stack (most specific context
// first). A pending sequence that has timed out is dropped first, so the
// key starts afresh.
//
// Digits typed outside a text context, and not bound in the stack, build a
// count ("5j"). 0 only continues one, and then does so even if it is bound:
// 10j is ten down where 0 alone goes to the first column. The count is
// returned with the action it precedes. After a key that takes a motion they
// build the motion's own count, and the two are multiplied, as in Vim: 2d3j
// goes over as many tasks as d6j.
func (r *Resolver) Feed(key string, stack []Context, now time.Time) Result {
	r.Expire(now)
	if key == "0" && r.count > 0 && len(r.keys) == 0 && !slices.ContainsFunc(stack, Context.IsText) {
		return r.digit(key)
	}
	if key == "0" && r.steps > 0 && len(r.keys) == 1 {
		return r.digit(key)
	}
	seq := append(slices.Clip(r.keys), key)
	m := r.keymap.lookup(stack, seq)
	switch {
	case m.action != "":
		count := r.count
		if r.steps > 0 {
			count = min(max(1, count)*r.steps, maxCount)
		}
		r.Reset()
		return Result{Outcome: Resolved, Action: m.action, Count: count}
	case m.pending:
		r.keys = seq
		r.since = now
		if len(seq) == 1 {
			r.motion = r.keymap.takesMotion(m.context, key)
			r.timeout = !m.context.isPrefix() && !r.motion
		}
		return Result{Outcome: Pending}
	case r.motion && len(r.keys) == 1 && isDigit(key) && key != "0":
		return r.digit(key)
	case len(r.keys) > 0:
		r.Reset()
		return Result{Outcome: Discarded}
	case !m.text && isDigit(key) && key != "0":
		return r.digit(key)
	default:
		r.Reset()
		return Result{Outcome: Unbound}
	}
}

// digit adds key, a digit, to the count, or to the pending motion's.
func (r *Resolver) digit(key string) Result {
	count := &r.count
	if len(r.keys) > 0 {
		count = &r.steps
	}
	*count = min(*count*10+int(key[0]-'0'), maxCount)
	return Result{Outcome: Pending}
}

// Pending returns the pending count and keys for the status line, e.g.
// "ctrl+w", "5 ctrl+w" or "d 3", or "" when nothing is pending.
func (r *Resolver) Pending() string {
	parts := make([]string, 0, len(r.keys)+2)
	if r.count > 0 {
		parts = append(parts, strconv.Itoa(r.count))
	}
	parts = append(parts, r.keys...)
	if r.steps > 0 {
		parts = slices.Insert(parts, len(parts)-len(r.keys)+1, strconv.Itoa(r.steps))
	}
	return strings.Join(parts, " ")
}

// PendingKeys returns the keys of the pending sequence, without any count,
// or nil when no sequence is pending. Hints use it to list what the next
// key can do.
func (r *Resolver) PendingKeys() []string { return slices.Clone(r.keys) }

// Deadline reports when the pending sequence times out. ok is false when
// nothing will time out: no sequence is pending, it started in a prefix
// context or takes a motion, or only a count is pending. The TUI schedules a tick for the
// deadline and calls [Resolver.Expire] so the pending display clears.
func (r *Resolver) Deadline() (deadline time.Time, ok bool) {
	if len(r.keys) == 0 || !r.timeout {
		return time.Time{}, false
	}
	return r.since.Add(SequenceTimeout), true
}

// Expire drops the pending sequence and count if the sequence has timed out
// at now, and reports whether it did.
func (r *Resolver) Expire(now time.Time) bool {
	deadline, ok := r.Deadline()
	if !ok || now.Before(deadline) {
		return false
	}
	r.Reset()
	return true
}

// Reset drops any pending sequence and count.
func (r *Resolver) Reset() {
	r.keys = nil
	r.count = 0
	r.motion = false
	r.steps = 0
	r.timeout = false
	r.since = time.Time{}
}
