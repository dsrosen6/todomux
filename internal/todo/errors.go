package todo

import "errors"

// Service methods return errors that wrap one of these sentinels, so callers
// can test them with [errors.Is].
var (
	// ErrNotFound means the referenced entity doesn't exist.
	ErrNotFound = errors.New("not found")
	// ErrInvalid means the input breaks a rule, such as an empty name.
	ErrInvalid = errors.New("invalid")
	// ErrConflict means the input clashes with existing data, such as a
	// name that is already taken.
	ErrConflict = errors.New("conflict")
)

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
)
