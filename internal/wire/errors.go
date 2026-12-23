package wire

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/dsrosen6/todomux/internal/todo"
)

// Code says what kind of error an [Error] is.
type Code string

const (
	CodeNotFound Code = "not_found" // [todo.ErrNotFound]
	CodeInvalid  Code = "invalid"   // [todo.ErrInvalid]
	CodeConflict Code = "conflict"  // [todo.ErrConflict]
	CodeLocked   Code = "locked"    // [todo.ErrLocked]

	// CodeUnauthorized: the token is missing or wrong.
	CodeUnauthorized Code = "unauthorized"
	// CodeUnknownRoute: the API has no such path and HTTP method.
	CodeUnknownRoute Code = "unknown_route"
	// CodeTooLarge: the request's body is over the server's limit.
	CodeTooLarge Code = "too_large"
	// CodeUnavailable: the server is shutting down.
	CodeUnavailable Code = "unavailable"
	// CodeInternal: something went wrong in the server, whose log says
	// what.
	CodeInternal Code = "internal"
)

// codes gives each code's HTTP status and the error it stands for, if
// callers test for one.
var codes = map[Code]struct {
	status int
	is     error
}{
	CodeNotFound:     {http.StatusNotFound, todo.ErrNotFound},
	CodeInvalid:      {http.StatusBadRequest, todo.ErrInvalid},
	CodeConflict:     {http.StatusConflict, todo.ErrConflict},
	CodeLocked:       {http.StatusLocked, todo.ErrLocked},
	CodeUnauthorized: {http.StatusUnauthorized, ErrUnauthorized},
	CodeUnknownRoute: {status: http.StatusNotFound},
	CodeTooLarge:     {status: http.StatusRequestEntityTooLarge},
	CodeUnavailable:  {status: http.StatusServiceUnavailable},
	CodeInternal:     {status: http.StatusInternalServerError},
}

// ErrUnauthorized is what an [Error] with [CodeUnauthorized] wraps.
var ErrUnauthorized = errors.New("unauthorized")

// An Error is a failed request's reply, with the status of its code:
//
//	{"error": {"code": "conflict", "message": "view \"Today\" already exists"}}
//
// It reads as its message alone, which doesn't name the kind of error: that
// is the code's to say. By the code, [errors.Is] finds the error it stands
// for (such as [todo.ErrConflict]) as it would in the server.
type Error struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

// Unwrap returns the error e's code stands for, or nil.
func (e *Error) Unwrap() error { return codes[e.Code].is }

// Status is the HTTP status e is sent with.
func (e *Error) Status() int {
	if c, ok := codes[e.Code]; ok {
		return c.status
	}
	return http.StatusInternalServerError
}

type errorReply struct {
	Error *Error `json:"error"`
}

// ErrorOf returns err as it goes to the client: an Error as it is, and one
// wrapping a todo sentinel with its message. Any other is
// [CodeInternal], without its message, which may say more about the
// server than a client should see: the server logs it instead.
func ErrorOf(err error) *Error {
	if e, ok := errors.AsType[*Error](err); ok {
		return e
	}
	for _, code := range []Code{CodeNotFound, CodeInvalid, CodeConflict, CodeLocked} {
		if errors.Is(err, codes[code].is) {
			return &Error{Code: code, Message: err.Error()}
		}
	}
	return &Error{Code: CodeInternal, Message: "something went wrong in the todomux server; its log says what"}
}

// MarshalError returns the body of a failed request's reply.
func MarshalError(e *Error) ([]byte, error) {
	return Marshal(errorReply{Error: e})
}

// UnmarshalError reads the reply to a request that failed with the given
// HTTP status. A body that isn't an Error's, as from something other than
// a todomux server, gives an Error with no code naming the status.
func UnmarshalError(status int, body []byte) *Error {
	var r errorReply
	if err := Unmarshal(body, &r); err != nil || r.Error == nil || r.Error.Code == "" {
		return &Error{Message: fmt.Sprintf("unexpected reply: %d %s", status, http.StatusText(status))}
	}
	return r.Error
}
