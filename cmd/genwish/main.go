package main

import (
	"cmp"
	"fmt"
	"os"
	"slices"

	"github.com/spf13/cobra"

	"github.com/wishmatic/genwish/cmd/genwish/balance"
	"github.com/wishmatic/genwish/cmd/genwish/config"
	"github.com/wishmatic/genwish/cmd/genwish/edit"
	"github.com/wishmatic/genwish/cmd/genwish/gen"
	"github.com/wishmatic/genwish/cmd/genwish/models"
	"github.com/wishmatic/genwish/cmd/genwish/util"
	"github.com/wishmatic/genwish/cmd/genwish/version"
	"github.com/wishmatic/genwish/internal/cli"
)

var rootOrder = []string{"help", "auth", "edit", "gen", "balance", "models", "util", "version"}

func main() {
	if err := newRoot(cli.DefaultDeps()).Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newRoot(deps cli.Deps) *cobra.Command {
	deps = cli.WithDefaults(deps)

	root := &cobra.Command{
		Use:           "genwish",
		Short:         "Generate images, video, and names from the command line",
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.SetIn(deps.In)
	root.SetOut(deps.Out)
	root.SetErr(deps.Err)

	root.CompletionOptions.DisableDefaultCmd = true
	config.AddConfigFlag(root, deps)

	root.AddCommand(
		config.NewAuthCommand(deps),
		balance.NewCommand(deps),
		edit.NewCommand(deps),
		gen.NewCommand(deps),
		models.NewCommand(deps),
		util.NewCommand(deps),
		version.NewCommand(deps),
	)

	help := root.HelpFunc()

	root.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		if cmd == root {
			orderRootCommands(root)
		}

		help(cmd, args)
	})

	cli.NormalizeFlagDefaults(root)
	cli.WithConfigDefaults(root, deps)

	return root
}

func orderRootCommands(root *cobra.Command) {
	commands := root.Commands()

	slices.SortStableFunc(commands, func(a, b *cobra.Command) int {
		return cmp.Compare(rootRank(a.Name()), rootRank(b.Name()))
	})
}

func rootRank(name string) int {
	if index := slices.Index(rootOrder, name); index != -1 {
		return index
	}

	return len(rootOrder)
}
