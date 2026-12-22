package tui

import "github.com/dsrosen6/todomux/internal/tui/keymap"

// ContextTitles is contextTitles, for writing docs/keys.md in help's words.
var ContextTitles = contextTitles

// Stack is the keymap context stack that keys go through now.
func (m *Model) Stack() []keymap.Context { return m.stack() }
