// Package browser opens web addresses in the browser of the machine todomux
// runs on.
package browser

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"
)

// limit is how long an opener has to fail. Some run for as long as the browser
// does, so one still running then has opened the address.
const limit = 5 * time.Second

// Opener returns a function that opens an address in the browser, with
// xdg-open, or open on a Mac (goos is [runtime.GOOS]). It is nil where there is
// no browser to open one with, or where that isn't in front of the user: over
// SSH.
//
// The function returns why the address couldn't be opened, without waiting for
// the browser. The address is the program's one argument, which no shell of
// todomux's reads, and what the program prints goes nowhere.
func Opener(goos string, lookupEnv func(string) (string, bool), lookPath func(string) (string, error)) func(ctx context.Context, address string) error {
	set := func(names ...string) bool {
		for _, name := range names {
			if v, ok := lookupEnv(name); ok && v != "" {
				return true
			}
		}
		return false
	}
	if set("SSH_CONNECTION", "SSH_CLIENT", "SSH_TTY") {
		return nil
	}
	name := "open"
	if goos != "darwin" {
		name = "xdg-open"
		if !set("DISPLAY", "WAYLAND_DISPLAY") {
			return nil // it would look for a browser that runs in the terminal
		}
	}
	path, err := lookPath(name)
	if err != nil {
		return nil
	}
	return func(ctx context.Context, address string) error { return run(ctx, limit, path, address) }
}

// run starts the program at path with address and returns why it failed, if it
// does within limit. It goes on when ctx is done, as the browser may be it.
func run(ctx context.Context, limit time.Duration, path, address string) error {
	cmd := exec.Command(path, address) // no input or output: they are the null device
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	select {
	case err := <-ended:
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
	case <-time.After(limit):
	case <-ctx.Done():
	}
	return nil
}
