// Package tui is todomux's terminal app: the root Bubble Tea model, the
// canvas with its split tree of widgets, focus, chrome and the footer.
//
// The root model turns keys into actions through the keymap and offers
// each action to the focused widget first; what the widget doesn't handle,
// the canvas does. What each widget shows lives in its own package
// (emptywidget, checklist, …) behind [widget.Widget]. The package talks to
// data only through [todo.Service].
package tui

import (
	"context"
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/tui/datefmt"
	"github.com/dsrosen6/todomux/internal/tui/keymap"
	"github.com/dsrosen6/todomux/internal/tui/theme"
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
	numberStyle  todo.NumberStyle
	mouse        bool
	dimUnfocused bool
	vimModes     bool
	scrollbar    ScrollbarSize
	indicator    ScrollIndicator
	markers      bool
	dividers     widget.Dividers
	lines        widget.Lines
	doneLinger   time.Duration
	pageSize     TaskPageSize
	browserSize  BrowserSize
	theme        theme.Choice
	settings     Settings
	connections  Connections
	assistant    func() (AssistantSetup, error)
	about        func() About
	openLink     func(ctx context.Context, address string) error
	backup       func(context.Context) (string, error)
	updater      Updater
	updates      Updates
	problem      error
}

// WithCanvas opens the canvas called name, ignoring case, at launch. The
// first canvas opens when none is called that, and by default.
func WithCanvas(name string) Option {
	return func(o *options) { o.canvas = name }
}

// WithCanvasOpened calls fn with the open canvas's name each time a canvas
// opens or the open one is renamed, so that the next launch can reopen it
// (see [WithCanvas]). An error fn returns shows in the footer.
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

// WithQueryOptions sets the options sent with every call that reads
// dates. By default the week starts on Monday and the zone is the
// service's own; a zone given must be this process's ([time.Local] or the
// same one by name), as dates typed in the app are read on its clock.
func WithQueryOptions(q todo.QueryOptions) Option {
	return func(o *options) { o.query = q }
}

// WithNumberStyle sets how Number widgets draw their number when their
// view doesn't say. The default is solid big digits.
func WithNumberStyle(s todo.NumberStyle) Option {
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

// WithVimModes gives text fields that hold a value Vim's insert, normal and
// visual modes, in a keymap that is like Vim ([keymap.Keymap.LikeVim]). The
// default is on.
func WithVimModes(on bool) Option {
	return func(o *options) { o.vimModes = on }
}

// WithScrollbarSize sets how thick every scrollbar's thumb is. The
// default is [ScrollbarThin].
func WithScrollbarSize(s ScrollbarSize) Option {
	return func(o *options) { o.scrollbar = s }
}

// WithScrollIndicator sets what shows that a list is longer than its
// space. The default is [ScrollBoth].
func WithScrollIndicator(i ScrollIndicator) Option {
	return func(o *options) { o.indicator = i }
}

// WithColumnMarkers shows or hides the ‹N and N› at the ends of a
// Table's header that count the columns scrolled out of view. The default
// is shown.
func WithColumnMarkers(on bool) Option {
	return func(o *options) { o.markers = on }
}

// WithTableDividers sets how Tables divide their cells. The default is
// [widget.DividersFull].
func WithTableDividers(d widget.Dividers) Option {
	return func(o *options) { o.dividers = d }
}

// WithTableLines sets what Tables draw their lines with. The default is
// [widget.LinesFitted].
func WithTableLines(l widget.Lines) Option {
	return func(o *options) { o.lines = l }
}

// WithDoneLinger sets how long a task whose check was just toggled stays
// in a Checklist or Table after its view's filter drops it; 0 drops it at
// once. The default is 2 seconds.
func WithDoneLinger(d time.Duration) Option {
	return func(o *options) { o.doneLinger = d }
}

// WithTaskPageSize sets the size the task page opens at. The default is
// [TaskPageCentered].
func WithTaskPageSize(s TaskPageSize) Option {
	return func(o *options) { o.pageSize = s }
}

// WithBrowserSize sets the size the collection browser opens at. The
// default is [BrowserLarge].
func WithBrowserSize(s BrowserSize) Option {
	return func(o *options) { o.browserSize = s }
}

// WithUpdates sets what the app does about new releases by itself, with its
// [Updater]: it looks for one as it opens, and compares itself with its server
// when it connects. The footer says what came of it. The default is
// [UpdatesManual].
func WithUpdates(u Updates) Option {
	return func(o *options) { o.updates = u }
}

// WithTheme sets the colors the app is drawn in. The default is todomux's
// own theme, the dark or the light one to suit the terminal's background.
func WithTheme(c theme.Choice) Option {
	return func(o *options) { o.theme = c }
}

// TaskPageSize is how much of the screen the task page takes. Each size
// has a fixed height: a page longer than it scrolls.
type TaskPageSize string

const (
	// TaskPageCentered is a box centeredWidth cells wide, centred, as
	// tall as the canvas less a margin.
	TaskPageCentered TaskPageSize = "centered"
	// TaskPageSide is a panel the canvas's height, docked to its right
	// third.
	TaskPageSide TaskPageSize = "side"
	// TaskPageFull fills the canvas.
	TaskPageFull TaskPageSize = "full"
)

// taskPageSizes are the task page's sizes, in the order `z` cycles them.
var taskPageSizes = []TaskPageSize{TaskPageCentered, TaskPageSide, TaskPageFull}

// BrowserSize is how much of the screen the collection browser takes.
type BrowserSize string

const (
	// BrowserLarge is the canvas less a margin at each side.
	BrowserLarge BrowserSize = "large"
	// BrowserFull fills the canvas.
	BrowserFull BrowserSize = "full"
)

// ScrollbarSize is how thick scrollbar thumbs are drawn.
type ScrollbarSize string

const (
	// ScrollbarThin draws thumbs as heavy lines: ┃ vertically, ━
	// horizontally.
	ScrollbarThin ScrollbarSize = "thin"
	// ScrollbarLarge draws thumbs as half blocks: ▌ vertically, ▀
	// horizontally.
	ScrollbarLarge ScrollbarSize = "large"
)

// thumbGlyphs are the cells a scrollbar's thumb is drawn with.
type thumbGlyphs struct {
	vertical, horizontal string
}

// thumbs returns the size's thumb glyphs; an unknown size is thin.
func (s ScrollbarSize) thumbs() thumbGlyphs {
	if s == ScrollbarLarge {
		return thumbGlyphs{vertical: "▌", horizontal: "▀"}
	}
	return thumbGlyphs{vertical: "┃", horizontal: "━"}
}

// ScrollIndicator is what a list longer than its space shows in its
// frame.
type ScrollIndicator string

const (
	// ScrollBoth shows the scrollbar and the position.
	ScrollBoth ScrollIndicator = "both"
	// ScrollScrollbar shows only the scrollbar.
	ScrollScrollbar ScrollIndicator = "scrollbar"
	// ScrollPosition shows only the position, such as "11–61 of 120".
	ScrollPosition ScrollIndicator = "position"
)

// scrollbar reports whether the indicator includes the scrollbar; an
// unknown one shows both.
func (i ScrollIndicator) scrollbar() bool { return i != ScrollPosition }

// position reports whether the indicator includes the position.
func (i ScrollIndicator) position() bool { return i != ScrollScrollbar }

// WithSettings gives the Settings menu (`,` in the standard keymap)
// the client settings to show and change. Without it the menu doesn't
// open.
func WithSettings(s Settings) Option {
	return func(o *options) { o.settings = s }
}

// Settings is the app's access to the client settings, which live outside
// it (in the config file), where others can change them too. Set and
// Changed are called from commands, off the update loop, and may run at
// the same time: what List and Options return is always the latest.
type Settings interface {
	// List returns the settings the menu shows, in order.
	List() []Setting
	// Options returns the options that apply the settings, those the
	// menu doesn't show included.
	Options() []Option
	// Set saves the setting key as value. The setting must not change if
	// saving fails.
	Set(key, value string) error
	// Changed waits until someone else has changed the settings, and then
	// returns nil, or what is wrong with them that wasn't before. Options
	// has what can be used of them. When ctx is done it returns ctx's
	// error.
	Changed(ctx context.Context) error
	// Problems returns what is ignored of the settings, because it can't
	// be used: the config file's lines first.
	Problems() ConfigProblems
	// RemoveLines removes lines of the config file, each a
	// [ConfigProblem.Line], leaving one that has been put right since. It
	// is called from a command, as Set is.
	RemoveLines(lines []string) error
}

// Setting is one client setting as the Settings menu shows it.
type Setting struct {
	// Key is the setting's name in the config file, e.g. "week_start".
	Key string
	// Label is its name in the menu, e.g. "Week starts on". The menu
	// shows Key when it is empty.
	Label string
	// Themes is set for a setting whose values are the names of color
	// themes: the dark ones, or the light ones. The menu opens a list of
	// them, which shows the app in each.
	Themes ThemeKind
	// Value is the current value.
	Value string
	// Values are the allowed values, in the order the menu cycles them.
	Values []string
	// SetBy names what forces the value from outside the config file, such
	// as an environment variable; the menu shows it and can't change the
	// value. Empty when the menu may change it.
	SetBy string
}

// ThemeKind is which themes a [Setting] chooses from.
type ThemeKind int

const (
	// NoThemes is for a setting that isn't a theme.
	NoThemes ThemeKind = iota
	DarkThemes
	LightThemes
)

// WithConnections lets the app change where its tasks come from. Without it
// the Server connection dialog doesn't open.
func WithConnections(c Connections) Option {
	return func(o *options) { o.connections = c }
}

// WithAssistant gives the app how to connect an AI assistant to the tasks
// it shows now, or why that can't be told. Without it, the app says that
// there is none.
func WithAssistant(setup func() (AssistantSetup, error)) Option {
	return func(o *options) { o.assistant = setup }
}

// WithLinkOpener gives the app a way to open a web address in the browser of
// this machine. open is called from a command, apart from the update loop. It
// returns why the address couldn't be opened, without waiting for the browser,
// and prints nothing. Without it, or with nil, the app copies the address
// instead.
func WithLinkOpener(open func(ctx context.Context, address string) error) Option {
	return func(o *options) { o.openLink = open }
}

// WithProblem says why the configured server can't be used, when the app is
// given no service: it then opens on the Server connection dialog with that
// reason, over an empty screen. If the user quits there, Run returns err.
func WithProblem(err error) Option {
	return func(o *options) { o.problem = err }
}

// Connections is the app's access to where the tasks come from: the local
// database or a server. It owns the services, and what is saved about them;
// the app only says when it has finished with one. But for Current and
// Read, its methods are called from commands, off the update loop.
//
// No error of these holds any of a connection code but the server's name
// and addresses. One may be an [Explained].
type Connections interface {
	// Current says where the tasks come from now.
	Current() Source
	// Read reads a pasted connection code, returning the server's
	// addresses. It fails unless the code is whole.
	Read(code string) (address string, err error)
	// Connect changes to the server that a connection code is for, at
	// address, as the user may have edited it: one or more, separated by
	// commas. An empty code is the one saved. It returns nil only once
	// the server has been checked and the code saved, and Current is then
	// about it. Otherwise nothing has changed.
	Connect(ctx context.Context, code, address string) error
	// Retry connects to the server as it is saved.
	Retry(ctx context.Context) error
	// Disconnect changes to the local database, as Connect does to a
	// server, and forgets the connection code.
	Disconnect(ctx context.Context) error
	// Release closes every service but Current's.
	Release() error
}

// Source is where the tasks come from.
type Source struct {
	// Service is nil while the server can't be used.
	Service todo.Service
	// Server is what to call the server whose code is saved, and Address
	// its addresses, separated by ", ". Both are empty when there is
	// none.
	Server, Address string
	// SetBy names what chooses the source from outside the config file,
	// such as "--db". The app can't change it then.
	SetBy string
}

// Explained is an error from [Connections] with more to say than fits in a
// line.
type Explained interface {
	error
	// Problem is what went wrong, and Advice what to do about it or "",
	// in whole sentences.
	Problem() string
	Advice() string
	// AtAddress reports whether the address is the thing to change.
	AtAddress() bool
}

// Run runs the app over svc until the user quits or ctx is cancelled.
func Run(ctx context.Context, svc todo.Service, opts ...Option) error {
	m := New(ctx, svc, opts...)
	if _, err := tea.NewProgram(m, tea.WithContext(ctx)).Run(); err != nil {
		// Bubble Tea has no error value for this one.
		if strings.HasPrefix(err.Error(), "bubbletea: error opening TTY") {
			return errors.New("todomux needs a terminal to open in: without one, `todomux add` adds a task and `todomux show` prints a view")
		}
		return errors.Join(err, m.Err())
	}
	return m.Err()
}

func defaultOptions() options {
	return options{
		keymap:      keymap.Standard(),
		query:       todo.QueryOptions{WeekStart: time.Monday},
		numberStyle: todo.NumberSolid,
		mouse:       true,
		vimModes:    true,
		scrollbar:   ScrollbarThin,
		indicator:   ScrollBoth,
		markers:     true,
		dividers:    widget.DividersFull,
		lines:       widget.LinesFitted,
		doneLinger:  2 * time.Second,
		pageSize:    TaskPageCentered,
		browserSize: BrowserLarge,
	}
}
