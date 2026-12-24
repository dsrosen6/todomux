package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/httpclient"
	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/sqlite"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
)

// Connections is where the tasks come from, the local database or a
// server: it opens the service the configuration chooses, changes over to
// another one while the app runs, and closes each of them once. It is safe
// for concurrent use.
type Connections struct {
	l *loaded
	// missing is what to do when the local database doesn't exist: create
	// it, unless a command says otherwise.
	missing whenMissing

	// changing is held while the source changes, network and all.
	changing sync.Mutex

	mu sync.Mutex
	// open are the services not closed yet, the one in use last. The
	// others are for [Connections.Release] to close.
	open []opened
	// cancel stops the change under way, and closed is set once there can
	// be no more.
	cancel context.CancelFunc
	closed bool
	// refusing is what the configured server said of itself when it last
	// refused this todomux for its API version, zero once that is no
	// longer so.
	refusing wire.Version
}

// whenMissing is what to do about a local database that doesn't exist.
type whenMissing int

const (
	// createMissing makes it, with its directories.
	createMissing whenMissing = iota
	// refuseMissing makes nothing, and fails with [sqlite.ErrNoDatabase].
	refuseMissing
	// emptyMissing makes nothing, and gives a service with nothing in it,
	// for a command that only reads.
	emptyMissing
)

// opened is a service and how to close it.
type opened struct {
	todo.Service
	close func() error
	// tend keeps a local database's Trash to its 30 days, until its
	// context is done (see [local.Service.TendTrash]). Nil for a server's.
	tend func(context.Context)
}

// SourceInfo says where the tasks come from.
type SourceInfo struct {
	// Service is the one in use, nil while the configured server can't be
	// used.
	Service todo.Service
	// Server is the configured server's name, or an address if it has
	// none, and Address all its addresses, as the user may edit them. Both
	// are empty without a usable connection code.
	Server, Address string
	// SetBy names the flag or environment variable that chooses the
	// source, which can't be changed then. Empty when the config file or
	// the default does.
	SetBy string
}

// A ConnectionError is why the source of tasks couldn't be used or changed.
// It never holds any of a connection code but names and addresses.
type ConnectionError struct {
	err             error
	problem, advice string
	// commandAdvice is the advice where there is no dialog to follow it
	// in. It is empty when err says what to do itself.
	commandAdvice string
	atAddress     bool
}

// Error is the error in one line, without the advice. [Execute] prints the
// advice for the command line below it.
func (e *ConnectionError) Error() string { return e.err.Error() }
func (e *ConnectionError) Unwrap() error { return e.err }

// Problem is what went wrong, and Advice what to do about it, if there is
// something to say. Both are whole sentences.
func (e *ConnectionError) Problem() string { return e.problem }
func (e *ConnectionError) Advice() string  { return e.advice }

// AtAddress reports whether changing the address may help, rather than
// another code.
func (e *ConnectionError) AtAddress() bool { return e.atAddress }

// nothingChanged follows a problem that came after the new source was found
// to be good.
const nothingChanged = "Nothing was changed."

// Current says where the tasks come from now.
func (c *Connections) Current() SourceInfo {
	info := SourceInfo{Service: c.service()}
	c.l.mu.Lock()
	defer c.l.mu.Unlock()
	info.SetBy = c.setBy()
	if code, err := c.l.cfg.ServerCode(); err == nil {
		info.Server = cmp.Or(code.Name, code.Addresses[0])
		info.Address = strings.Join(code.Addresses, ", ")
	}
	return info
}

// service is the service in use, or nil.
func (c *Connections) service() todo.Service {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.open) == 0 {
		return nil
	}
	return c.open[len(c.open)-1].Service
}

// server is what the server in use says of itself, or the configured one that
// refuses this todomux for its API version. It is zero when there is none, or
// it can't be told now.
func (c *Connections) server() wire.Version {
	if client, ok := c.service().(*httpclient.Client); ok {
		return client.Speaks()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.refusing
}

// client reports whether a server is configured, even if --db has a local
// database open instead, or the connection code is no good.
func (c *Connections) client() bool {
	c.l.mu.Lock()
	defer c.l.mu.Unlock()
	from := c.l.origins["server"].kind // no flag but --db sets it
	return c.l.cfg.Server != "" || from == fromFlag || c.l.badServer != nil && from == fromFile
}

// setBy names what chooses the source from outside the config file, if
// anything. Hold l.mu.
func (c *Connections) setBy() string {
	for _, key := range []string{"db", "server"} {
		// A database chosen by TODOMUX_DB gives way to a server.
		if o := c.l.origins[key]; o.kind == fromFlag || (key == "server" && o.overridden()) {
			return o.name
		}
	}
	return ""
}

// start opens what the configuration chooses. If that is a server that
// can't be used, the error is a [*ConnectionError].
func (c *Connections) start(ctx context.Context) error {
	if c.l.badServer != nil {
		return &ConnectionError{
			err:     c.l.badServer,
			problem: "The \"server\" in the config file isn't a whole connection code.",
			advice:  "Get one on the server with `todomux serve code`. If that isn't a command there yet, update todomux on it, and then run `todomux serve restart`.",
		}
	}
	if c.l.cfg.Server != "" {
		return c.Retry(ctx)
	}
	o, err := openDatabase(ctx, c.l.database(), c.missing)
	if err != nil {
		return err
	}
	c.use(o)
	return nil
}

// use makes o the service in use.
func (c *Connections) use(o opened) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.open = append(c.open, o)
	c.refusing = wire.Version{}
}

// Read reads a pasted connection code, returning its addresses for the user
// to check and edit.
func (c *Connections) Read(code string) (address string, err error) {
	parsed, err := readCode(code)
	return strings.Join(parsed.Addresses, ", "), err
}

func readCode(s string) (wire.ConnectionCode, error) {
	code, err := wire.ParseConnectionCode(s)
	switch {
	case errors.Is(err, wire.ErrNewerCode):
		return code, &ConnectionError{err: err, problem: "That code is from a newer todomux.", advice: "Update todomux on this machine."}
	case err != nil:
		return code, &ConnectionError{err: err, problem: "That isn't a whole connection code.", advice: "Copy all of it, from todomux_ to the end."}
	}
	return code, nil
}

// Connect changes over to the server that a connection code is for, or the
// one configured if code is empty, at address: one or more, separated by
// commas. It checks the server first and then saves the code in the config
// file, and if either fails nothing changes. Once the app has finished with
// the source before, it calls [Connections.Release].
func (c *Connections) Connect(ctx context.Context, code, address string) error {
	ctx, end := c.begin(ctx)
	defer end()
	if err := c.forced(); err != nil {
		return err
	}
	if code == "" {
		c.l.mu.Lock()
		code = string(c.l.cfg.Server)
		c.l.mu.Unlock()
	}
	parsed, err := readCode(code)
	if err != nil {
		return err
	}
	if parsed.Addresses, err = parseAddresses(address); err != nil {
		return err
	}
	o, err := openServer(ctx, parsed)
	if err != nil {
		return err
	}
	if err := c.save(ctx, parsed.Encode()); err != nil {
		o.close()
		return err
	}
	c.use(o)
	return nil
}

// Retry connects to the configured server again.
func (c *Connections) Retry(ctx context.Context) error {
	ctx, end := c.begin(ctx)
	defer end()
	c.l.mu.Lock()
	code, err := c.l.cfg.ServerCode()
	from := describe(c.l.origins["server"], c.l.paths.Config)
	c.l.mu.Unlock()
	if err != nil {
		return err
	}
	o, err := openServer(ctx, code)
	var refusing wire.Version
	if e, ok := errors.AsType[*httpclient.VersionError](err); ok {
		refusing = e.Version
	}
	c.mu.Lock()
	c.refusing = refusing
	c.mu.Unlock()
	if e, ok := errors.AsType[*ConnectionError](err); ok && errors.Is(err, wire.ErrUnauthorized) {
		e.err = fmt.Errorf("%w in the connection code from %s", e.err, from)
	}
	if err != nil {
		return err
	}
	c.use(o)
	return nil
}

// Disconnect changes over to the local database, and removes the connection
// code from the config file. If either fails nothing changes.
func (c *Connections) Disconnect(ctx context.Context) error {
	ctx, end := c.begin(ctx)
	defer end()
	if err := c.forced(); err != nil {
		return err
	}
	c.l.mu.Lock()
	db := c.l.database()
	c.l.mu.Unlock()
	o, err := openDatabase(ctx, db, createMissing)
	if err != nil {
		return &ConnectionError{err: err, problem: "The tasks on this machine can't be opened: " + err.Error() + ".", advice: nothingChanged}
	}
	if err := c.save(ctx, ""); err != nil {
		o.close()
		return err
	}
	c.use(o)
	return nil
}

// begin starts a change of the source, waiting for any other to end. The
// change ends with the function returned, and is cancelled when the app
// closes first.
func (c *Connections) begin(ctx context.Context) (context.Context, func()) {
	c.changing.Lock()
	ctx, cancel := context.WithCancel(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cancel = cancel
	if c.closed {
		cancel()
	}
	return ctx, func() {
		cancel()
		c.changing.Unlock()
	}
}

// forced is an error if the source can't be changed.
func (c *Connections) forced() error {
	c.l.mu.Lock()
	defer c.l.mu.Unlock()
	if by := c.setBy(); by != "" {
		return fmt.Errorf("%s decides where the tasks come from", by)
	}
	return nil
}

// save sets the config file's connection code, or removes it if code is
// empty. Cancelling ctx no longer helps after that.
func (c *Connections) save(ctx context.Context, code string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.l.mu.Lock()
	defer c.l.mu.Unlock()
	var err error
	from := origin{kind: fromFile}
	if code != "" {
		err = setConfigKey(c.l.paths.Config, "server", code)
	} else {
		err = removeConfigKey(c.l.paths.Config, "server")
		from = origin{kind: fromDefault}
	}
	if err != nil {
		return &ConnectionError{err: err, problem: "The change can't be saved: " + err.Error() + ".", advice: nothingChanged}
	}
	c.l.v.Set("server", code)
	c.l.cfg.Server = Secret(code)
	c.l.origins["server"] = from
	return nil
}

// Release closes every service but the one in use. Call it once nothing
// uses them any more.
func (c *Connections) Release() error {
	c.mu.Lock()
	n := max(0, len(c.open)-1)
	old := slices.Clone(c.open[:n])
	c.open = c.open[n:]
	c.mu.Unlock()
	return closeAll(old)
}

// close closes every service, for good. A change under way is cancelled, and
// changes nothing unless it was already saved.
func (c *Connections) close() error {
	c.mu.Lock()
	c.closed = true
	if c.cancel != nil {
		c.cancel()
	}
	c.mu.Unlock()
	c.changing.Lock()
	defer c.changing.Unlock()
	c.mu.Lock()
	old := c.open
	c.open = nil
	c.mu.Unlock()
	return closeAll(old)
}

func closeAll(services []opened) error {
	var errs []error
	for _, o := range services {
		errs = append(errs, o.close())
	}
	return errors.Join(errs...)
}

// A database is the local one that the configuration names.
type database struct {
	path string
	// atDefault says that it is where todomux keeps one unless told
	// otherwise, rather than at a path the user chose.
	atDefault bool
}

// database is the local database of l. Hold l.mu if the app is running.
func (l *loaded) database() database {
	return database{l.cfg.DB, l.origins["db"].kind == fromDefault}
}

// openDatabase opens the local database db, doing as missing says if there
// is none.
//
// One at the default path is made its owner's alone, as an older todomux let
// others read it. One at a chosen path may be shared on purpose.
func openDatabase(ctx context.Context, db database, missing whenMissing) (opened, error) {
	if db.atDefault {
		// Failing at it, as on a file system without permissions, is no
		// reason to keep the user from the tasks.
		_ = sqlite.MakePrivate(db.path)
	}
	open := sqlite.OpenExisting
	if missing == createMissing {
		open = sqlite.Open
	}
	store, err := open(ctx, db.path)
	if missing == emptyMissing && errors.Is(err, sqlite.ErrNoDatabase) {
		store, err = sqlite.OpenEmpty(ctx)
	}
	if err != nil {
		return opened{}, err
	}
	svc := local.New(store)
	return opened{Service: svc, tend: svc.TendTrash, close: func() error {
		svc.Close() // before the store closes
		if err := store.Close(); err != nil {
			return fmt.Errorf("closing database: %w", err)
		}
		return nil
	}}, nil
}

// withDatabase calls fn with a service over the local database, made if
// there is none, closing it afterwards. Until fn returns, however long that is, it keeps the Trash
// to its 30 days.
func withDatabase(cmd *cobra.Command, l *loaded, fn func(todo.Service) error) (err error) {
	o, err := openDatabase(cmd.Context(), l.database(), createMissing)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := o.close(); err == nil {
			err = cerr
		}
	}()
	ctx, stop := context.WithCancel(cmd.Context())
	var tending sync.WaitGroup
	tending.Go(func() { o.tend(ctx) })
	defer tending.Wait()
	defer stop()
	return fn(o)
}

// openServer connects to the server that code is for.
func openServer(ctx context.Context, code wire.ConnectionCode) (opened, error) {
	client, err := httpclient.Connect(ctx, code, httpclient.Options{Version: appVersion()})
	if err == nil {
		return opened{Service: client, close: func() error { client.Close(); return nil }}, nil
	}
	e := &ConnectionError{err: err}
	dial, _ := errors.AsType[*httpclient.DialError](err)
	switch {
	case errors.Is(err, wire.ErrUnauthorized):
		e.problem = fmt.Sprintf("%s refused the token in the code.", cmp.Or(code.Name, code.Addresses[0]))
		e.advice = "It has changed there since. Get a new code with `todomux serve code`."
		e.commandAdvice = e.advice
	case dial != nil:
		e.problem, e.atAddress = sentence(dial), true
		switch {
		case errors.Is(err, httpclient.ErrDifferentServer):
			e.advice = "If yours was set up again, get a new code from it. Otherwise, check the address."
			e.commandAdvice = e.advice
		case dial.Answered(): // by what doesn't encrypt: the problem says what to do
		case dial.Refused():
			// The problem has "connection refused" beside the addresses
			// that this is about.
			e.advice = "Connection refused means that a machine answered there, but no todomux server is running on it. Check with `todomux serve status` on the server."
			e.commandAdvice = e.advice
		default:
			const network = "Is this machine on the same network or VPN as the server? If the server's address changed, "
			e.advice = network + "change it here."
			e.commandAdvice = network + "get a new code with `todomux serve code` on the server."
		}
	default:
		e.problem = sentence(err)
		e.atAddress = !errors.Is(err, todo.ErrRefused)
	}
	return opened{}, e
}

// sentence is err's text as a sentence.
func sentence(err error) string {
	s := err.Error()
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

// parseAddresses reads a server's addresses as typed, separated by commas.
// One without a port gets the usual one.
func parseAddresses(s string) ([]string, error) {
	var addrs []string
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		whole := part
		bare := strings.TrimSuffix(strings.TrimPrefix(part, "["), "]")
		if _, err := netip.ParseAddr(bare); err == nil || !strings.Contains(part, ":") {
			whole = net.JoinHostPort(bare, defaultPort)
		}
		addr, err := wire.ParseAddress(whole)
		if err != nil {
			return nil, badAddress(fmt.Errorf("%q isn't an address: %w", part, err))
		}
		if !slices.Contains(addrs, addr) {
			addrs = append(addrs, addr)
		}
	}
	if addrs == nil {
		return nil, badAddress(errors.New("an address is missing: give the server's host and port, such as 192.168.1.5:" + defaultPort))
	}
	return addrs, nil
}

func badAddress(err error) error {
	return &ConnectionError{err: err, problem: sentence(err), atAddress: true}
}
