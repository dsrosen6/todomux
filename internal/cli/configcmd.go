package cli

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func newConfigCmd(env Environment) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Inspect configuration",
		Args:  cobra.NoArgs,
		RunE:  showHelp,

		DisableFlagsInUseLine: true,
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "path",
		Short: "Print the config, database and state file paths",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			l, err := load(env, cmd)
			if err != nil {
				return err
			}
			l.warn(cmd.ErrOrStderr())
			paths := l.paths
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "config:   %s\ndatabase: %s\nstate:    %s\n",
				paths.Config, paths.DB, paths.State)
			if err == nil && l.cfg.Server != "" {
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "server:   %s, used instead of the database\n", serverDisplay(string(l.cfg.Server)))
			}
			return err
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "show",
		Short: "Print each setting's effective value and where it comes from",
		Long: `Print each setting's effective value and where it comes from: the
default, the config file, an environment variable or a flag. Flags beat
environment variables, which beat the file, which beats the defaults. What is
wrong in the file or a variable is marked "ignored", with the reason.

A server is used instead of the local database, unless --db is given.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			l, err := load(env, cmd)
			if err != nil {
				return err
			}
			printWarnings(cmd.ErrOrStderr(), l.paths.Config, l.warnings()) // what is ignored is marked below
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			for _, s := range settings {
				from := l.origins[s.key].String()
				if s.key == "db" && l.cfg.Server != "" {
					from += "; not used, as server is set"
				}
				for _, p := range l.ignored {
					if p.key == s.key && p.entry == "" {
						from += "; ignored in " + p.where() + ": " + quoted(p.reason())
					}
				}
				fmt.Fprintf(tw, "%s\t%s\t(%s)\n", s.key, s.show(l.v.Get(s.key)), from)
			}
			for _, p := range l.ignored {
				if p.key == "" || p.entry != "" {
					fmt.Fprintf(tw, "%s\tignored\t(%s: %s)\n", p.Name, p.where(), quoted(p.reason()))
				}
			}
			return tw.Flush()
		},
	})
	return cmd
}
