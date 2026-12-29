package cli

import (
	"io"

	"github.com/spf13/cobra"
)

// A shell is one that todomux writes a completion script for.
type shell struct {
	name string
	// setup says how to have the script loaded, in help text.
	setup string
	// script writes it, with or without what each thing offered is.
	script func(root *cobra.Command, w io.Writer, describe bool) error
}

var shells = []shell{
	{
		name: "bash",
		setup: `Add this line to ~/.bashrc:

  source <(todomux completion bash)

It needs the bash-completion package, which many systems come with, loaded
before that line.
`,
		script: (*cobra.Command).GenBashCompletionV2,
	},
	{
		name: "zsh",
		setup: `Add this line at the end of ~/.zshrc:

  source <(todomux completion zsh)

If a new shell then says "command not found: compdef", add this line above it:

  autoload -U compinit; compinit
`,
		script: func(root *cobra.Command, w io.Writer, describe bool) error {
			if describe {
				return root.GenZshCompletion(w)
			}
			return root.GenZshCompletionNoDesc(w)
		},
	},
	{
		name: "fish",
		setup: `Run this once:

  mkdir -p ~/.config/fish/completions
  todomux completion fish > ~/.config/fish/completions/todomux.fish
`,
		script: (*cobra.Command).GenFishCompletion,
	},
}

// newCompletionCmd takes the place of Cobra's own completion command, whose
// help is Cobra's. The scripts are the same, and ask todomux itself for what
// to offer, so one that is already set up goes on working.
func newCompletionCmd() *cobra.Command {
	const opens = "\nThen open a new shell."
	long := `Print a script that has your shell complete todomux's commands and flags with
Tab, and the names of your views, collections, canvases, columns and options.
`
	for _, s := range shells {
		long += "\nIn " + s.name + ":\n\n" + s.setup
	}
	cmd := &cobra.Command{
		Use:   "completion",
		Short: "Set up Tab completion in bash, zsh or fish",
		Long:  long + opens,
		Args:  cobra.NoArgs,
		RunE:  showHelp,

		DisableFlagsInUseLine: true,
	}
	for _, s := range shells {
		var plain bool
		sub := &cobra.Command{
			Use:   s.name,
			Short: "Print the completion script for " + s.name,
			Long:  "Print the completion script for " + s.name + ".\n\n" + s.setup + opens,
			Args:  cobra.NoArgs,

			ValidArgsFunction: cobra.NoFileCompletions,
			RunE: func(cmd *cobra.Command, _ []string) error {
				return s.script(cmd.Root(), cmd.OutOrStdout(), !plain)
			},
		}
		sub.Flags().BoolVar(&plain, "no-descriptions", false, "offer names alone, without what each is")
		cmd.AddCommand(sub)
	}
	return cmd
}
