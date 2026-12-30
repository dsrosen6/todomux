// Package wire is the format a todomux server and its clients speak: the
// API's paths, requests and replies, and their JSON. Both sides use it, so
// that there is one definition of the format.
//
// The API is HTTP/1.1 over TLS 1.3. The server's certificate is its own, and
// a client knows it by the [Fingerprint] in the [ConnectionCode] it was
// given. Each [todo.Service] method but Subscribe is a
// [Method]: a POST of a JSON object holding its arguments, answered with
// its result as JSON, or with an [Error]. Change events come over
// [EventsPath] as server-sent events (see [WriteEvent]), and
// [VersionPath] says which API the server speaks (see [Version]). Every
// request carries the token, as [SetToken] puts it there.
package wire

import (
	"net/http"
	"strings"
	"time"
)

// APIVersion is the version of the API this build speaks. It is separate
// from todomux's own version, and goes up only when a client and a server
// on either side of the change couldn't work together. That includes a new
// field or method a server must understand: servers refuse requests with
// members they don't know, while clients ignore unknown members of replies.
//
// Version 1 was spoken over plain HTTP, version 2 knew no Trash,
// version 3 had no find-tasks, in version 4 a Number view had no style,
// in version 5 a collection had no check, in version 6 an option had no
// color, in version 7 canvases couldn't be moved, in version 8 nothing
// could be locked, in version 9 collections couldn't be moved, in
// version 10 views couldn't, in version 11 tasks couldn't be moved or
// copied, in version 12 a change to a task couldn't depend on what the
// task has, and in version 13 no column had overdue dates.
const APIVersion = 14

// Paths of the two routes that aren't a [Method]. Both are GETs.
// [VersionPath], the form of [Version] and the way the token is sent must
// never change, so that any client can tell that a server is too old or too
// new for it.
const (
	VersionPath = "/api/version"
	EventsPath  = "/api/events"
)

// Version is the reply to a GET of [VersionPath]. `todomux version --json`
// prints it too, for an older todomux to ask one it has downloaded which API
// it speaks: neither the command nor this form may ever change.
type Version struct {
	// API is the [APIVersion] of the server, or of the todomux asked.
	API int `json:"api"`
	// App is its todomux version, as --version prints it, for
	// telling the user which side to update.
	App string `json:"app"`
}

// KeepAlive is how often a server sends something on an open event stream,
// a comment when there is no event. A client that hears nothing for
// several times as long can take the connection for dead.
const KeepAlive = 15 * time.Second

// SetToken puts the token in a request's headers, as a bearer token.
func SetToken(h http.Header, token string) {
	h.Set("Authorization", "Bearer "+token)
}

// Token returns the token in a request's headers, or "" when there is none.
func Token(h http.Header) string {
	scheme, token, _ := strings.Cut(h.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return token
}
