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
