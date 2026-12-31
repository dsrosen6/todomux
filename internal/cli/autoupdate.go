package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/dsrosen6/todomux/internal/daemon"
)

// This file is what the app does about new releases by itself, with the
// setting updates at notify or auto. There are two occasions, and no command
// has either: the app opens (Look), and it connects to its server or is
// refused by it (Follow). With auto each may install something:
//
//   - on a client, a machine with a server configured, only the version its
//     server runs, so that the two go on working together;
//   - without one, the latest release;
//   - over the file that this machine's own service runs, nothing: a server
//     is never updated unasked.
//
// Whatever isn't installed is told of instead, as with notify.

// UpdateNews is what the app has done or found by itself, to tell the user.
// It is zero when there is nothing to say.
type UpdateNews struct {
	// Installed is the version put in place of this todomux.
	Installed string
	// Breaking says that it, or a release skipped on the way to it, has
	// breaking changes. Notes is where the release notes are, set when it
	// does or when that can't be told.
	Breaking bool
	Notes    string
	// Failed is why a version couldn't be installed. Nothing was changed.
	Failed error
	// Latest is a release newer than this todomux.
	Latest string
	// Server is the version the server runs: with Latest, when it is older
	// than that, and alone, when it is newer than this todomux.
	Server string
}

// Look looks for a newer release, for the app as it opens. It looks once a
// day at most on this machine, by its calendar, and a look that fails, or
// that the app quits during, was that day's. It never looks for a development
// build. What it finds it installs if auto is set and this machine is
// neither a client nor a server, and otherwise tells of. Why a look failed
// isn't told, as no one asked, only why an install did.
func (u *Updater) Look(ctx context.Context, auto bool) UpdateNews {
	now := time.Now()
	if u.current == "dev" || sameDay(readState(u.state).LastReleaseCheck, now) {
		return UpdateNews{}
	}
	// Written first: where it can't be, every start would look.
	if err := updateState(u.state, func(s *state) { s.LastReleaseCheck = now }); err != nil {
		return UpdateNews{}
	}
	ctx, done := u.during(ctx)
	defer done()
	latest, err := releases(u.env.Releases).latest(ctx)
	if err != nil || compareVersions(latest, u.current) <= 0 {
		return UpdateNews{}
	}
	if auto && !u.client() && !u.serves(ctx) {
		return u.byItself(ctx, latest, func(context.Context) bool { return !u.client() })
	}
	if _, err := u.replaced(); err != nil {
		return UpdateNews{} // it isn't todomux's to update
	}
	server := u.server(ctx).App
	switch {
	case isRelease(server) && behind(u.current, server) && !behind(server, latest):
		return UpdateNews{} // for Follow, whether it installs or tells
	case behind(server, latest):
		return UpdateNews{Latest: latest, Server: server}
	}
	return UpdateNews{Latest: latest}
}

// sameDay reports whether a and b are on one day here.
func sameDay(a, b time.Time) bool {
	return a.Local().Format(time.DateOnly) == b.Local().Format(time.DateOnly)
}

// Follow compares this todomux with its server, for the app when it has
// connected or been refused for its API version. If the server runs a newer
// release, it installs that one if auto is set, and otherwise tells of it,
// once, unless this todomux couldn't be replaced. It does nothing when the
// server's version isn't known, or when either is a development build. After an install has failed it tries no other until
// the next start.
func (u *Updater) Follow(ctx context.Context, auto bool) UpdateNews {
	ctx, done := u.during(ctx)
	defer done()
	version := u.server(ctx).App
	if !isRelease(version) || !behind(u.current, version) {
		return UpdateNews{}
	}
	if auto && !u.serves(ctx) {
		return u.byItself(ctx, version, func(ctx context.Context) bool {
			// The server may have been changed, or lost, since.
			now := u.server(ctx).App
			return u.client() && (now == "" || now == version)
		})
	}
	if _, err := u.replaced(); err != nil {
		return UpdateNews{} // as in Look
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.told == version {
		return UpdateNews{}
	}
	u.told = version
	return UpdateNews{Server: version}
}

// byItself installs version unasked, without touching any service. wanted
// reports whether it is still the one to install once it is downloaded.
func (u *Updater) byItself(ctx context.Context, version string, wanted func(context.Context) bool) UpdateNews {
	u.alone.Lock()
	defer u.alone.Unlock()
	u.mu.Lock()
	gaveUp := u.gaveUp
	u.mu.Unlock()
	if gaveUp || !u.untouched() {
		return UpdateNews{}
	}
	breaking, unknown := releases(u.env.Releases).breaking(ctx, u.current, version)
	_, err := u.put(ctx, version, func(ctx context.Context) bool {
		return wanted(ctx) && u.untouched() && !u.serves(ctx)
	})
	switch {
	// Closing cancels ctx and put's own in no fixed order, so it is asked too.
	case errors.Is(err, errUnwanted), err != nil && (ctx.Err() != nil || u.open.Err() != nil):
		return UpdateNews{}
	case err != nil:
		u.mu.Lock()
		defer u.mu.Unlock()
		u.gaveUp = true
		return UpdateNews{Failed: fmt.Errorf("couldn't update todomux to %s: %w", version, err)}
	}
	news := UpdateNews{Installed: version, Breaking: breaking}
	if breaking || unknown != nil {
		news.Notes = u.env.Releases
	}
	return news
}

// untouched reports whether the file this todomux runs from is still the one
// it started from. Another may have taken its place since, by Update todomux
// or in another todomux, and may be newer than what this one would install.
func (u *Updater) untouched() bool {
	now, err := os.Stat(u.host.Executable)
	return u.started == nil || err != nil || os.SameFile(u.started, now)
}

// serves reports whether this machine's own service runs the file that an
// update replaces, whether or not it is running now. When that can't be told
// it is taken to.
func (u *Updater) serves(ctx context.Context) bool {
	manager, err := userServices(u.env)
	if errors.Is(err, daemon.ErrUnsupported) || u.host.UID == 0 {
		return false // where there is no service: see [findService]
	}
	if err != nil {
		return true
	}
	if err := manager.Check(ctx); errors.Is(err, daemon.ErrUnsupported) {
		// Without systemd, or out of its reach, as after a su, or on a Mac
		// with no login session.
		return manager.Defined()
	}
	st, err := manager.State(ctx)
	switch {
	case err != nil, st.Foreign != "":
		return true
	case !st.Installed:
		return false
	case st.SpecErr != nil:
		return true
	}
	target, err := u.target()
	return err != nil || samePath(st.Spec.Binary, target)
}
