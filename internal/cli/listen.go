package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/dsrosen6/todomux/internal/daemon"
	"github.com/dsrosen6/todomux/internal/httpserver"
	"github.com/dsrosen6/todomux/internal/wire"
)

const (
	// privateHost in place of an address to listen on stands for every
	// private network the machine is on, now or later.
	privateHost = "private"

	// defaultListen is where the server listens unless --listen says
	// otherwise: this machine only. The port spells "todo" on a phone's
	// keys.
	defaultPort   = "8636"
	defaultListen = "127.0.0.1:" + defaultPort
	privateListen = privateHost + ":" + defaultPort

	listenUsage = "address to listen on, as host:port, or " + privateListen + " for every private network this machine is on"
)

// listenOn listens on addr, a host and port.
func listenOn(ctx context.Context, addr string) (net.Listener, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("--listen %q: want host:port, such as %s", addr, privateListen)
	}
	ln, err := listen(ctx, addr)
	if errors.Is(err, syscall.EADDRINUSE) {
		return nil, fmt.Errorf("%s is already in use, perhaps by another `todomux serve`: stop that, or choose another address with --listen", addr)
	}
	if err != nil {
		return nil, fmt.Errorf("--listen %s: %w", addr, err)
	}
	if host == privateHost {
		return httpserver.PrivateOnly(ln), nil
	}
	return ln, nil
}

// listen takes addr's port, on every address if it is for private networks.
func listen(ctx context.Context, addr string) (net.Listener, error) {
	var lc net.ListenConfig
	if port, ok := strings.CutPrefix(addr, privateHost+":"); ok {
		return lc.Listen(ctx, "tcp4", ":"+port)
	}
	return lc.Listen(ctx, "tcp", addr)
}

// showListen words an address to listen on for the user.
func showListen(addr string) string {
	if port, ok := strings.CutPrefix(addr, privateHost+":"); ok {
		return "every private network, port " + port
	}
	return addr
}

// checkListen says what is wrong with an address to listen on, if
// anything. It is stricter than todomux serve: other machines must be told
// the port, so it has to be a fixed number.
func checkListen(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("%q: want host:port, such as %s", addr, privateListen)
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return fmt.Errorf("%q: want a port from 1 to 65535 after the colon", addr)
	}
	if host == "" {
		return nil
	}
	if _, err := wire.ParseAddress(addr); err != nil {
		return fmt.Errorf("%q: %w", addr, err)
	}
	return nil
}

// An addrChoice is an address the server could listen on.
type addrChoice struct{ addr, label string }

func (c addrChoice) show() string {
	if strings.HasPrefix(c.addr, privateHost+":") {
		return "every private network"
	}
	return c.addr
}

// privateAddrs are the machine's addresses on private networks, in its own
// order. Those of containers' bridges are left out, as nothing else is on
// them.
func privateAddrs(port string, addrs []daemon.Addr) []addrChoice {
	var out []addrChoice
	for _, a := range addrs {
		virtual := slices.ContainsFunc([]string{"docker", "br-", "veth", "virbr", "podman", "cni", "lxc"}, func(p string) bool {
			return strings.HasPrefix(a.Interface, p)
		})
		if virtual || a.IP.IsLoopback() || !httpserver.IsPrivate(a.IP) {
			continue
		}
		label := "the network on " + a.Interface
		if strings.HasPrefix(a.Interface, "tailscale") {
			label = "Tailscale"
		}
		out = append(out, addrChoice{net.JoinHostPort(a.IP.String(), port), label})
	}
	return out
}

// listenChoices are the addresses worth offering. Public ones are left out,
// as the server must never be on the internet.
func listenChoices(port string, addrs []daemon.Addr) []addrChoice {
	return slices.Concat(
		[]addrChoice{{net.JoinHostPort(privateHost, port), "recommended: those it joins later too"}},
		privateAddrs(port, addrs),
		[]addrChoice{{net.JoinHostPort("127.0.0.1", port), "this machine only"}})
}

// wildcard reports whether a server listening on host does so on more than
// one address.
func wildcard(host string) bool {
	ip, err := netip.ParseAddr(host)
	return host == "" || host == privateHost || err == nil && ip.IsUnspecified()
}

// localAddress is where this machine reaches a server listening on listen.
func localAddress(listen string) string {
	host, port, _ := net.SplitHostPort(listen) // already checked, or the server's own
	if wildcard(host) {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

// onlyHere reports whether nothing but this machine can reach a server
// listening on listen.
func onlyHere(listen string) bool {
	host, _, _ := net.SplitHostPort(listen)
	ip, err := netip.ParseAddr(host)
	return host == "localhost" || err == nil && ip.IsLoopback()
}

// sharedAddresses are where other machines can reach a server listening on
// listen now. There may be none.
func sharedAddresses(listen string, addrs []daemon.Addr) []string {
	if onlyHere(listen) {
		return nil
	}
	host, port, _ := net.SplitHostPort(listen)
	if !wildcard(host) {
		return []string{listen}
	}
	var out []string
	for _, a := range privateAddrs(port, addrs) {
		out = append(out, a.addr)
	}
	return out
}
