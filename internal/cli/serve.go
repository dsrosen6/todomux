package cli

import (
	"fmt"
	"io"
	"log/slog"
	"net"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/daemon"
	"github.com/dsrosen6/todomux/internal/httpserver"
	"github.com/dsrosen6/todomux/internal/sqlite"
	"github.com/dsrosen6/todomux/internal/todo"
	"github.com/dsrosen6/todomux/internal/wire"
)

func newServeCmd(env Environment) *cobra.Command {
	var listen string
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Serve the database to todomux on your other machines",
		Long: `Serve the database to todomux on your other machines, until interrupted.

It needs a token, a long random string that every client must give. Set one
first, as "token" in the config file or in ` + envName("token") + `.

The server listens only on this machine until --listen says otherwise:
` + privateListen + ` is every private network this machine is on, whichever
those are at the time. It refuses connections from anywhere else. An address
that means every network, such as :` + defaultPort + ` or 0.0.0.0:` + defaultPort + `, is refused. Keep the
server off the internet.

To connect your other machines, run 'todomux serve code' with the same --listen
and give them what it prints: one code that holds the server's addresses, its
token, and what they know it by. Everything between them is encrypted.

It always serves the local database, whatever "server" is set to.

'todomux serve install' makes a token, starts the server and keeps it running as
a service: on Linux without a login, and on macOS while you are logged in.`,
		Example: `  todomux serve --listen ` + privateListen + `
  todomux serve --listen 192.168.1.5:8636`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			env.LookupEnv = daemon.WithoutSession(env.LookupEnv)
			l, err := loadAndWarn(env, cmd)
			if err != nil {
				return err
			}
			if l.cfg.Token == "" {
				return fmt.Errorf(`the server needs a token: set "token" in %s, or %s, to a long random string`, l.paths.Config, envName("token"))
			}
			// Before the certificate is made.
			if err := sqlite.CheckPath(l.cfg.DB); err != nil {
				return err
			}
			// Listening comes first, so that a second server stops here
			// before it touches the database.
			ln, err := listenOn(cmd.Context(), listen)
			if err != nil {
				return err
			}
			defer ln.Close() // for an early return; serving closes it too
			cert, err := httpserver.EnsureCertificate(l.paths.Certificate)
			if err != nil {
				return err
			}
			return withDatabase(cmd, l, func(svc todo.Service) error {
				log := slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), nil))
				h, err := httpserver.New(svc, httpserver.Options{
					Token:   string(l.cfg.Token),
					Version: appVersion(),
					Log:     log,

					Certificate: cert,
				})
				if err != nil {
					return err
				}
				// The listener knows the port when any would do.
				at := ln.Addr().String()
				if host, _, _ := net.SplitHostPort(listen); host == privateHost {
					_, port, _ := net.SplitHostPort(at)
					at = showListen(net.JoinHostPort(privateHost, port))
				}
				started := fmt.Sprintf("todomux %s serving %s on %s (API version %d)\n", appVersion(), l.cfg.DB, at, wire.APIVersion)
				if note := publicNote(listen); note != "" {
					started += fmt.Sprintf("%s is %s.\n", listen, note)
				}
				if !onlyHere(listen) {
					started += quoted("The code that connects other machines: `todomux serve code --listen "+listen+"`") + "\n"
				}
				if _, err := io.WriteString(cmd.OutOrStdout(), started); err != nil {
					return err
				}
				if err := daemon.Ready(env.LookupEnv); err != nil {
					log.Warn("telling systemd that the server is ready", "err", err)
				}
				return h.Serve(cmd.Context(), ln)
			})
		},
	}
	cmd.Flags().StringVar(&listen, "listen", defaultListen, listenUsage)
	cmd.AddCommand(newInstallCmd(env), newCodeCmd(env), newStatusCmd(env), newRestartCmd(env), newUninstallCmd(env))
	return cmd
}
