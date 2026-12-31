// Package daemon runs `todomux serve` as a background service of the
// operating system: systemd's on Linux (see [Systemd]), and launchd's on
// macOS (see [Launchd]).
//
// Everything it and its callers ask of the machine goes through a [Host],
// so tests never reach the real service manager.
package daemon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/term"
)

// A Spec is what a service runs.
type Spec struct {
	// Binary is the absolute path of todomux.
	Binary string
	// Args are its arguments, starting with "serve". They never hold the
	// token, which any user of the machine could then read.
	Args []string
	// DataHome is the XDG_DATA_HOME it runs with, since the service
	// manager's own may not be the user's shell's.
	DataHome string
}

// A State is what the service manager knows of todomux's service.
type State struct {
	// File is the service's definition, or where it would go.
	File string
	// Installed says that File is there and todomux wrote it.
	Installed bool
	// Foreign is the definition of a service that has todomux's name but
	// that todomux didn't write. Empty when there is none.
	Foreign string
	// Spec is what an installed service runs, unless SpecErr says why
	// that can't be told.
	Spec    Spec
	SpecErr error
	// Running says that the service is up, as process PID.
	Running bool
	PID     int
	// Activity is the manager's word for what the service is doing, such
	// as "failed".
	Activity string
	// AtBoot says that the service starts with the machine, before
	// anyone logs in.
	AtBoot bool
	// AtLogin says that the service starts when its user logs in, where
	// that is all a service can do.
	AtLogin bool
	// TurnedOff says that the user has had the service manager leave the
	// service out at login.
	TurnedOff bool
}

// A BootError means that a service won't start with the machine.
type BootError struct {
	// Fix is the command that would make it.
	Fix string
	// Err is why it couldn't be done here.
	Err error
}

func (e *BootError) Error() string {
	return fmt.Sprintf("the service can't start at boot until you run `%s`: %v", e.Fix, e.Err)
}

func (e *BootError) Unwrap() error { return e.Err }

// ErrUnsupported means that this machine has no service manager that
// todomux knows.
var ErrUnsupported = errors.New("todomux can't run as a service here")

// A Host is the machine, as far as services are concerned.
type Host struct {
	// OS and Arch are its [runtime.GOOS] and [runtime.GOARCH].
	OS, Arch string
	// UID and User are who is running todomux.
	UID  int
	User string
	// Name is the machine's host name, or empty if it can't be told.
	Name string
	// Invoked is how todomux was called (its argument 0), and Executable
	// the file that is running, with symlinks resolved.
	Invoked, Executable string
	// TempDirs are directories whose files don't last.
	TempDirs []string
	// Terminal says that there is someone to answer questions.
	Terminal bool
	// Run runs a command, such as systemctl, and returns its
	// standard output. The real one refuses to run in a test. An error holds
	// what the command said on standard error, and wraps
	// [exec.ErrNotFound] when there is no such command.
	Run func(context.Context, Command) ([]byte, error)
	// Addrs lists the machine's network addresses.
	Addrs func() ([]Addr, error)
	// ExePath is a path to the file that process pid runs. It must work
	// even when that file has since been replaced. macOS has no such path:
	// see [Host.Replaced].
	ExePath func(pid int) string
}

// A Command is a program to run.
type Command struct {
	Name string
	Args []string
	// Interactive gives the program the terminal, to ask for a password.
	Interactive bool
}

// An Addr is one of the machine's addresses.
type Addr struct {
	Interface string
	IP        netip.Addr
}

// ThisMachine is the real Host.
func ThisMachine() *Host {
	h := &Host{
		OS:       runtime.GOOS,
		Arch:     runtime.GOARCH,
		UID:      os.Getuid(),
		Invoked:  os.Args[0],
		TempDirs: []string{os.TempDir(), "/tmp", "/var/tmp", "/dev/shm", "/run", "/private/tmp", "/private/var/tmp"},
		Terminal: term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd()),
		Run:      run,
		Addrs:    addrs,
		ExePath:  func(pid int) string { return fmt.Sprintf("/proc/%d/exe", pid) },
	}
	if u, err := user.Current(); err == nil {
		h.User = u.Username
	}
	h.Name, _ = os.Hostname()
	if exe, err := os.Executable(); err == nil {
		h.Executable = exe
	}
	return h
}

func run(ctx context.Context, c Command) ([]byte, error) {
	if testing.Testing() {
		// systemctl restart and the like would change the real install.
		return nil, fmt.Errorf("a test ran %s on the real machine: give it a Host of its own", c.Name)
	}
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	if c.Interactive {
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		return nil, cmd.Run()
	}
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if said := strings.Join(strings.Fields(stderr.String()), " "); err != nil && said != "" {
		err = &commandError{said, err}
	}
	return out, err
}

// A commandError is a failed command, in its own words.
type commandError struct {
	said string
	err  error
}

func (e *commandError) Error() string { return e.said }
func (e *commandError) Unwrap() error { return e.err }

func addrs() ([]Addr, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var out []Addr
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 {
			continue
		}
		as, err := i.Addrs()
		if err != nil {
			return nil, err
		}
		for _, a := range as {
			if p, err := netip.ParsePrefix(a.String()); err == nil {
				out = append(out, Addr{i.Name, p.Addr()})
			}
		}
	}
	return out, nil
}

// goCache matches the directories that `go run` keeps its binaries in: a
// temporary one, or since Go 1.24 the build cache.
var goCache = regexp.MustCompile(`/go-build[0-9]*/|/[0-9a-f]{64}-d/`)

// Binary is the path another program should run todomux by. It prefers the
// path todomux was called by to the file that leads to: package managers
// point a lasting symlink at a file that goes with the next update. When it
// was called by such a file itself, the todomux of the PATH may be that
// symlink. A binary that won't last is an error.
func (h *Host) Binary() (string, error) {
	if h.Executable == "" {
		return "", errors.New("can't tell where the todomux binary is")
	}
	exe, err := os.Stat(h.Executable)
	if err != nil {
		return "", fmt.Errorf("the running todomux binary is gone: %w", err)
	}
	if h.temporary(h.Executable) {
		return "", fmt.Errorf("this todomux is %s, a temporary file: install todomux somewhere lasting first, such as with `go install`, and run that", h.Executable)
	}
	for _, name := range []string{h.Invoked, "todomux"} {
		p, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		if p, err = filepath.Abs(p); err != nil {
			continue
		}
		if info, err := os.Stat(p); err != nil || !os.SameFile(info, exe) || h.temporary(p) {
			continue
		}
		if !strings.Contains(p, "/Cellar/") { // Homebrew's, named by version
			return p, nil
		}
	}
	return h.Executable, nil
}

func (h *Host) temporary(path string) bool {
	return goCache.MatchString(filepath.ToSlash(path)) || slices.ContainsFunc(h.TempDirs, func(dir string) bool {
		rel, err := filepath.Rel(dir, path)
		return err == nil && filepath.IsLocal(rel)
	})
}

// Replaced reports whether process pid runs another build than the one at
// path. Version strings can't tell, as every untagged build says "dev", so it
// compares the files themselves: the system keeps a running process's file
// readable even once another has taken its place. macOS doesn't: see
// [Host.replacedOnMac].
func (h *Host) Replaced(ctx context.Context, pid int, path string) (bool, error) {
	if h.OS == "darwin" {
		return h.replacedOnMac(ctx, pid, path)
	}
	running, installed := h.ExePath(pid), path
	a, err := os.Stat(running)
	if err != nil {
		return false, err
	}
	b, err := os.Stat(installed)
	if err != nil {
		return false, err
	}
	if os.SameFile(a, b) {
		return false, nil
	}
	if a.Size() != b.Size() {
		return true, nil
	}
	// The same build may have been copied there again.
	x, err := os.ReadFile(running)
	if err != nil {
		return false, err
	}
	y, err := os.ReadFile(installed)
	if err != nil {
		return false, err
	}
	return !bytes.Equal(x, y), nil
}

// replacedOnMac is [Host.Replaced] by the inode of the file that the process
// runs, which macOS still knows once another file has taken its place. What
// was in it is gone by then, so the same build copied there again counts as
// another. A file that was written over keeps its inode, and tells by when
// that was.
func (h *Host) replacedOnMac(ctx context.Context, pid int, path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	out, err := h.Run(ctx, Command{Name: "/usr/bin/stat", Args: []string{"-L", "-f", "%i", path}})
	if err != nil {
		return false, err
	}
	installed := strings.TrimSpace(string(out))
	// The program and the libraries it has loaded.
	id := strconv.Itoa(pid)
	out, err = h.Run(ctx, Command{Name: lsof, Args: []string{"-w", "-a", "-p", id, "-d", "txt", "-Fi"}})
	var inodes []string
	for line := range strings.Lines(string(out)) {
		if i, ok := strings.CutPrefix(strings.TrimSpace(line), "i"); ok {
			inodes = append(inodes, i)
		}
	}
	switch {
	case len(inodes) == 0 && err != nil:
		return false, err
	case len(inodes) == 0 || installed == "":
		return false, errors.New("macOS doesn't say which file it runs")
	case !slices.Contains(inodes, installed):
		return true, nil
	}
	out, err = h.Run(ctx, Command{Name: "ps", Args: []string{"-o", "etime=", "-p", id}})
	if err != nil {
		return false, err
	}
	up, err := parseElapsed(strings.TrimSpace(string(out)))
	if err != nil {
		return false, err
	}
	return info.ModTime().After(time.Now().Add(-up)), nil
}

// parseElapsed reads how long ps says a process has run, as
// [[days-]hours:]minutes:seconds.
func parseElapsed(s string) (time.Duration, error) {
	days, clock, ok := strings.Cut(s, "-")
	if !ok {
		days, clock = "0", s
	}
	n, err := strconv.Atoi(days)
	total := time.Duration(n) * 24 * time.Hour
	parts := strings.Split(clock, ":")
	if err != nil || len(parts) < 2 || len(parts) > 3 {
		return 0, fmt.Errorf("can't read how long it has run: %q", s)
	}
	unit := time.Second
	for _, p := range slices.Backward(parts) {
		n, err := strconv.Atoi(p)
		if err != nil {
			return 0, fmt.Errorf("can't read how long it has run: %q", s)
		}
		total += time.Duration(n) * unit
		unit *= 60
	}
	return total, nil
}
