package config

import (
	"github.com/spf13/cobra"

	"github.com/wishmatic/genwish/internal/cli"
)

func NewAuthCommand(deps cli.Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Store, delete, and inspect provider credentials",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(
		NewLoginCommand(deps),
		NewLogoutCommand(deps),
		NewStatusCommand(deps),
	)

	return cmd
}
