package todo

import (
	"errors"
	"fmt"
)

// Service methods return errors that wrap one of these sentinels, so callers
// can test them with [errors.Is]. They say what kind of error one is, to
// code only: their text is never part of a message. [NotFoundf], [Invalidf],
// [Conflictf] and [Lockedf] make such an error.
var (
	// ErrNotFound means the referenced entity doesn't exist, or is in the
	// Trash.
	ErrNotFound = errors.New("not found")
	// ErrInvalid means the input breaks a rule, such as an empty name.
	ErrInvalid = errors.New("invalid")
	// ErrConflict means the input clashes with existing data, such as a
	// name that is already taken.
	ErrConflict = errors.New("conflict")
	// ErrLocked means the view or canvas to change is locked: see
	// [Service.LockView] and [Service.LockCanvas]. The message says which
	// one it is, and a client adds how its user unlocks it.
	ErrLocked = errors.New("locked")
)

// NotFoundf returns an error that wraps [ErrNotFound] and reads as the
// formatted message alone, which must say by itself what is wrong: "there
// is no task 100", not "task 100". It formats as [fmt.Errorf] does, %w
// included.
func NotFoundf(format string, args ...any) error {
	return kindError{fmt.Errorf(format, args...), ErrNotFound}
}

// Invalidf is [NotFoundf] for [ErrInvalid].
func Invalidf(format string, args ...any) error {
	return kindError{fmt.Errorf(format, args...), ErrInvalid}
}

// Conflictf is [NotFoundf] for [ErrConflict].
func Conflictf(format string, args ...any) error {
	return kindError{fmt.Errorf(format, args...), ErrConflict}
}

// Lockedf is [NotFoundf] for [ErrLocked].
func Lockedf(format string, args ...any) error {
	return kindError{fmt.Errorf(format, args...), ErrLocked}
}

// A kindError is an error of a kind that its message doesn't name.
type kindError struct {
	error
	kind error
}

func (e kindError) Unwrap() []error { return []error{e.error, e.kind} }

// Errors of a service on another machine, which a local one never returns.
// They are apart from the sentinels above: the data wasn't the problem.
var (
	// ErrUnreachable means the server couldn't be reached, or stopped
	// answering before it replied. The same call may work later.
	ErrUnreachable = errors.New("can't reach the todomux server")
	// ErrMaybeSaved comes with an ErrUnreachable when the request may
	// have reached the server, so that the change was made or wasn't.
	// Without it, a change that failed wasn't made.
	ErrMaybeSaved = errors.New("the change may or may not have been saved")
	// ErrRefused means the server won't work with this client: the token
	// is wrong, or one of the two needs updating. Trying again doesn't
	// help.
	ErrRefused = errors.New("the todomux server refused this client")
	// ErrOtherVersion comes with ErrRefused when the reason is that the
	// server speaks another API version: updating one of the two helps.
	ErrOtherVersion = errors.New("the todomux server speaks another API version")
)
