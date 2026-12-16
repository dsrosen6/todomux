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
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "path",
		Short: "Print the config, database and state file paths",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, paths, err := loadConfig(env, cmd)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "config:   %s\ndatabase: %s\nstate:    %s\n",
				paths.Config, paths.DB, paths.State)
			return err
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "show",
		Short: "Print each setting's effective value and where it comes from",
		Long: `Print each setting's effective value and where it comes from: the
default, the config file, an environment variable or a flag. Flags beat
environment variables, which beat the file, which beats the defaults.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			l, err := load(env, cmd)
			if err != nil {
				return err
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			for _, s := range settings {
				fmt.Fprintf(tw, "%s\t%s\t(%s)\n", s.key, s.show(l.v.Get(s.key)), l.origins[s.key])
			}
			return tw.Flush()
		},
	})
	return cmd
}
