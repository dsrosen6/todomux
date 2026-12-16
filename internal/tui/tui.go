// Package tui is todomux's terminal app: the root Bubble Tea model, the
// canvas with its split tree of widgets, focus, chrome and the status bar.
//
// The root model turns keys into actions through the keymap and offers
// each action to the focused widget first; what the widget doesn't handle,
// the canvas does. What each widget shows lives in its own package
// (emptywidget, checklist, …) behind [widget.Widget]. The package talks to
// data only through [todo.Service].
package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/widget"
)

// An Option configures the app.
type Option func(*options)

type options struct {
	keymap       keymap.Keymap
	query        todo.QueryOptions
	canvas       string
	canvasOpened func(name string) error
	dates        datefmt.Format
	numberStyle  widget.NumberStyle
	mouse        bool
	dimUnfocused bool
	settings     Settings
}

// WithCanvas opens the canvas called name, ignoring case, at launch. The
// first canvas opens when none is called that, and by default.
func WithCanvas(name string) Option {
	return func(o *options) { o.canvas = name }
}

// WithCanvasOpened calls fn with the open canvas's name each time a canvas
// opens or the open one is renamed, so that the next launch can reopen it
// (see [WithCanvas]). An error fn returns shows in the status bar.
func WithCanvasOpened(fn func(name string) error) Option {
	return func(o *options) { o.canvasOpened = fn }
}

// WithDateFormat sets how dates are shown and typed. The default is ISO
// dates with a 24-hour clock.
func WithDateFormat(f datefmt.Format) Option {
	return func(o *options) { o.dates = f }
}

// WithKeymap sets the active keymap. The default is the standard keymap.
func WithKeymap(k keymap.Keymap) Option {
	return func(o *options) { o.keymap = k }
}

// WithQueryOptions sets the options sent with every view query. The
// default week starts on Monday.
func WithQueryOptions(q todo.QueryOptions) Option {
	return func(o *options) { o.query = q }
}

// WithNumberStyle sets how Number widgets draw their number. The default
// is big block digits.
func WithNumberStyle(s widget.NumberStyle) Option {
	return func(o *options) { o.numberStyle = s }
}

// WithMouse turns mouse support on or off. Off leaves the mouse to the
// terminal, for its own text selection. The default is on.
func WithMouse(on bool) Option {
	return func(o *options) { o.mouse = on }
}

// WithDimUnfocused dims the content of every widget but the focused one.
// The default is off.
func WithDimUnfocused(on bool) Option {
	return func(o *options) { o.dimUnfocused = on }
}

// WithSettings gives the Settings menu (ctrl+w , in the standard keymap)
// the client settings to show and change. Without it the menu doesn't
// open.
func WithSettings(s Settings) Option {
	return func(o *options) { o.settings = s }
}

// Settings is the Settings menu's access to the client settings, which
// live outside the app (in the config file). Its methods are called from
// commands, off the update loop.
type Settings interface {
	// List returns the settings the menu shows, in order.
	List() []Setting
	// Set saves the setting key as value and returns the options that
	// apply the new configuration. The setting must not change if saving
	// fails.
	Set(key, value string) ([]Option, error)
}

// Setting is one client setting as the Settings menu shows it.
type Setting struct {
	// Key is the setting's name, e.g. "week_start".
	Key string
	// Value is the current value.
	Value string
	// Values are the allowed values, in the order the menu cycles them.
	Values []string
	// SetBy names what forces the value from outside the config file, such
	// as an environment variable; the menu shows it and can't change the
	// value. Empty when the menu may change it.
	SetBy string
}

// Run runs the app over svc until the user quits or ctx is cancelled.
func Run(ctx context.Context, svc todo.Service, opts ...Option) error {
	m := New(ctx, svc, opts...)
	if _, err := tea.NewProgram(m, tea.WithContext(ctx)).Run(); err != nil {
		return err
	}
	return m.Err()
}

func defaultOptions() options {
	return options{
		keymap:      keymap.Standard(),
		query:       todo.QueryOptions{WeekStart: time.Monday},
		numberStyle: widget.NumberBig,
		mouse:       true,
	}
}
