package util

import (
	"io"

	"github.com/spf13/cobra"
)

func NewCompletionCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "completion",
		Short: "Generate the autocompletion script for the specified shell",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(
		shellCompletion("bash", func(cmd *cobra.Command, w io.Writer) error {
			return cmd.Root().GenBashCompletionV2(w, true)
		}),
		shellCompletion("zsh", func(cmd *cobra.Command, w io.Writer) error {
			return cmd.Root().GenZshCompletion(w)
		}),
		shellCompletion("fish", func(cmd *cobra.Command, w io.Writer) error {
			return cmd.Root().GenFishCompletion(w, true)
		}),
		shellCompletion("powershell", func(cmd *cobra.Command, w io.Writer) error {
			return cmd.Root().GenPowerShellCompletionWithDesc(w)
		}),
	)

	return cmd
}

func shellCompletion(name string, generate func(*cobra.Command, io.Writer) error) *cobra.Command {
	return &cobra.Command{
		Use:   name,
		Short: "Generate the completion script for " + name,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return generate(cmd, cmd.OutOrStdout())
		},
	}
}
