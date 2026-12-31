package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/daemon"
	"github.com/dsrosen6/todomux/internal/httpserver"
	"github.com/dsrosen6/todomux/internal/wire"
)

// errNoAddress means that there is no address to put in a connection code.
var errNoAddress = errors.New("this machine is on no private network now, so there is no address to reach its server at: connect it to one, or have the server listen on one address with --listen")

// connectionCode is the code for a server on h that listens on listen, with
// the certificate in certFile and the given token.
func connectionCode(h *daemon.Host, listen, certFile, token string) (wire.ConnectionCode, error) {
	none := wire.ConnectionCode{}
	addrs, err := h.Addrs()
	if err != nil {
		return none, fmt.Errorf("listing this machine's addresses: %w", err)
	}
	shared := sharedAddresses(listen, addrs)
	if shared == nil {
		return none, errNoAddress
	}
	fingerprint, err := fingerprint(certFile)
	if err != nil {
		return none, err
	}
	for i, addr := range shared {
		if shared[i], err = wire.ParseAddress(addr); err != nil {
			return none, fmt.Errorf("the server's address %q: %w", addr, err)
		}
	}
	name := strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, h.Name)
	return wire.ConnectionCode{Name: name, Addresses: shared, Fingerprint: fingerprint, Token: token}, nil
}

// fingerprint is what clients know the certificate in a file by.
func fingerprint(certFile string) (wire.Fingerprint, error) {
	cert, err := httpserver.LoadCertificate(certFile)
	if err != nil {
		return wire.Fingerprint{}, err
	}
	return wire.FingerprintOf(cert.Leaf), nil
}

func newCodeCmd(env Environment) *cobra.Command {
	var listen string
	cmd := &cobra.Command{
		Use:   "code",
		Short: "Print the connection code for your other machines",
		Long: `Print the code that connects another machine to this one's server. It holds
the addresses the server can be reached at now, its token, and what clients
know it by. Whoever has it can read and change all your tasks.

On the other machine, open todomux, press : for the command palette, choose
"Connect to a server" and paste it. Or put it in the config file there, as
"server".

It is for the service that 'todomux serve install' set up. With --listen, or
where there is no service, it is for a 'todomux serve' started by hand with the
same --listen and config file.`,
		Example: `  todomux serve code
  todomux serve code --listen ` + privateListen,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed("db") {
				return errors.New("`todomux serve code` takes no --db: the code is the same whatever the server's database")
			}
			if env.Host == nil {
				return errors.New("can't tell this machine's addresses")
			}
			return printCode(cmd, env, listen)
		},
	}
	cmd.Flags().StringVar(&listen, "listen", "", "what a 'todomux serve' started by hand was given as --listen")
	return cmd
}

func printCode(cmd *cobra.Command, env Environment, listen string) error {
	var l *loaded // the installed service's, if it is about that
	note := ""
	if listen != "" {
		if err := checkListen(listen); err != nil {
			return fmt.Errorf("--listen %w", err)
		}
	} else {
		var err error
		if l, listen, err = installedConfig(cmd.Context(), cmd, env); err != nil {
			return err
		}
		if l != nil && cmd.Flags().Changed("config") {
			return errors.New("the installed service has a config file of its own: for a `todomux serve` started by hand, give its --listen too")
		}
	}
	if l == nil {
		var err error
		if l, err = load(env, cmd); err != nil {
			return err
		}
	}
	if err := refuseEverywhere(listen); err != nil {
		return serviceAddressError(err)
	}
	l.warn(cmd.ErrOrStderr())
	if listen == "" {
		listen = privateListen
		note = fmt.Sprintf("There is no todomux service here, so this is for a server started with\n`todomux serve --listen %s`. For another address, give this command the\nsame --listen.\n", listen)
	}

	if l.cfg.Token == "" {
		return fmt.Errorf("the server has no token yet: `todomux serve install` makes one, or set \"token\" in %s to a long random string", l.paths.Config)
	}
	if onlyHere(listen) {
		return fmt.Errorf("only this machine can reach the server, at %s: run `todomux serve install` again and choose another address, or give `todomux serve` one with --listen", listen)
	}
	code, err := connectionCode(env.Host, listen, l.paths.Certificate, string(l.cfg.Token))
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("the server has made no certificate yet, which it does when it starts: run `todomux serve restart` if it is installed as a service, and otherwise `todomux serve`")
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "%sFor %s. Whoever has this code can read and change all your tasks.\n", quoted(note), code)
	_, err = fmt.Fprintln(cmd.OutOrStdout(), code.Encode())
	return err
}

// installedConfig is the installed service's configuration and the address
// it listens on, or nil if there is no service, or can't be one here.
func installedConfig(ctx context.Context, cmd *cobra.Command, env Environment) (*loaded, string, error) {
	s, err := newService(cmd, env)
	if errors.Is(err, daemon.ErrNoLogin) {
		// There may be one all the same, which can't be asked about.
		if m, e := userServices(env); e == nil && m.Defined() {
			return nil, "", fmt.Errorf("%w, or give this command the server's --listen", err)
		}
	}
	if err != nil {
		return nil, "", nil
	}
	st, err := s.State(ctx)
	if err != nil {
		return nil, "", err
	}
	if !st.Installed {
		return nil, "", nil
	}
	return s.config(st)
}
