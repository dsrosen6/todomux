package cli

import (
	"path/filepath"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/connection"
)

// About says which todomux this is, and where its settings and tasks are.
// It holds no secret.
type About struct {
	// Version is what --version prints.
	Version string
	// Config is the config file's path, whether or not there is one.
	Config string
	// Database is the local database's path, empty when the tasks come
	// from a server.
	Database string
	// Server is the server's name, or an address if it has none, and
	// Address all its addresses. Both are empty without one.
	Server, Address string
	// ServerVersion is the server's version, empty when it isn't known.
	ServerVersion string
	// Lost is why the server can't be reached now, nil while it can.
	Lost error
}

// about describes the source of tasks in use now.
func (c *Connections) about() About {
	src := c.Current()
	c.l.mu.Lock()
	a := About{Version: appVersion(), Config: absolute(c.l.paths.Config)}
	db := c.l.cfg.DB
	c.l.mu.Unlock()
	if src.Server == "" {
		a.Database = absolute(db)
		return a
	}
	a.Server, a.Address = src.Server, src.Address
	if src.Service == nil {
		a.Lost = todo.ErrUnreachable
		return a
	}
	if s, ok := src.Service.(connection.Source); ok {
		_, a.Lost = s.Connection()
	}
	a.ServerVersion = serverVersion(src.Service)
	return a
}

// absolute is path from the root, or as it is if that can't be told.
func absolute(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}
