package cli

import (
	"fmt"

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
	return cmd
}
