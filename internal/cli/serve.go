package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/daemon"
	"github.com/dsrosen6/todomux/internal/httpserver"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
)

// defaultListen is where the server listens unless --listen says otherwise:
// this machine only. The port spells "todo" on a phone's keys.
const defaultListen = "127.0.0.1:8636"

var errNoServerFlag = errors.New("todomux serve serves a local database, so it takes no --server: choose the database with --db")

func newServeCmd(env Environment) *cobra.Command {
	var listen string
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Serve the database to todomux on your other machines",
		Long: `Serve the database to todomux on your other machines, until interrupted.

Every request must carry the server's token. Set one first, a long random
string, as "token" in the config file or in ` + envName("token") + `. Whoever has it can
read and change everything.

The server listens only on this machine until --listen gives an address
others can reach. It speaks plain HTTP: the token and your tasks travel
unencrypted, so use it only over Tailscale, WireGuard or a network you
trust, and never on the internet.

It always serves the local database, whatever "server" is set to. On your
other machines, set "server" to this one's URL and "token" to its token.

On Linux, todomux serve install makes a token, starts the server and keeps it
running as a service, without a login.`,
		Example: `  todomux serve
  todomux serve --listen 100.101.102.103:8636`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed("server") {
				return errNoServerFlag
			}
			l, err := load(env, cmd)
			if err != nil {
				return err
			}
			if l.cfg.Token == "" {
				return fmt.Errorf(`the server needs a token: set "token" in %s, or %s, to a long random string`, l.paths.Config, envName("token"))
			}
			// Listening comes first, so that a second server stops here
			// before it touches the database.
			ln, err := listenOn(cmd.Context(), listen)
			if err != nil {
				return err
			}
			defer ln.Close() // for an early return; serving closes it too
			return withDatabase(cmd, l, func(svc todo.Service) error {
				log := slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), nil))
				h, err := httpserver.New(svc, httpserver.Options{
					Token:   string(l.cfg.Token),
					Version: version,
					Log:     log,
				})
				if err != nil {
					return err
				}
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "todomux %s serving %s on http://%s (API version %d)\n",
					version, l.cfg.DB, ln.Addr(), wire.APIVersion); err != nil {
					return err
				}
				if err := daemon.Ready(env.LookupEnv); err != nil {
					log.Warn("telling systemd that the server is ready", "err", err)
				}
				return h.Serve(cmd.Context(), ln)
			})
		},
	}
	cmd.Flags().StringVar(&listen, "listen", defaultListen, "address to listen on, as host:port")
	cmd.AddCommand(newInstallCmd(env), newStatusCmd(env), newRestartCmd(env), newUninstallCmd(env))
	return cmd
}

// listenOn listens on addr, a host and port.
func listenOn(ctx context.Context, addr string) (net.Listener, error) {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return nil, fmt.Errorf("--listen %q: want host:port, such as %s", addr, defaultListen)
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if errors.Is(err, syscall.EADDRINUSE) {
		return nil, fmt.Errorf("%s is already in use, perhaps by another todomux serve: stop that, or choose another address with --listen", addr)
	}
	if err != nil {
		return nil, fmt.Errorf("--listen %s: %w", addr, err)
	}
	return ln, nil
}
