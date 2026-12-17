package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/wishmatic/genwish/internal/cli"
)

func runRoot(t *testing.T, deps cli.Deps, args ...string) (string, string, error) {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	out := &bytes.Buffer{}
	errOut := &bytes.Buffer{}
	deps.Out = out
	deps.Err = errOut

	root := newRoot(deps)
	root.SetArgs(args)

	err := root.Execute()

	return out.String(), errOut.String(), err
}

func TestNewRoot(t *testing.T) {
	t.Run("lists the surviving commands", func(t *testing.T) {
		out, _, err := runRoot(t, cli.Deps{}, "help")
		if err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		for _, command := range []string{
			"gen", "edit", "models", "balance", "auth", "util", "version", "help",
		} {
			if !strings.Contains(out, command) {
				t.Errorf("help output does not mention %q:\n%s", command, out)
			}
		}

		for _, removed := range []string{"  serve ", "  web ", "  mcp "} {
			if strings.Contains(out, removed) {
				t.Errorf("help output still mentions removed command %q:\n%s", removed, out)
			}
		}
	})

	t.Run("shows a subcommand usage", func(t *testing.T) {
		out, _, err := runRoot(t, cli.Deps{}, "help", "auth", "login")
		if err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		if !strings.Contains(out, "genwish auth login") {
			t.Errorf("help output = %q, want the login usage", out)
		}
	})

	t.Run("orders the root commands", func(t *testing.T) {
		out, _, err := runRoot(t, cli.Deps{}, "help")
		if err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		positions := map[string]int{
			"help":    strings.Index(out, "\n  help "),
			"auth":    strings.Index(out, "\n  auth "),
			"balance": strings.Index(out, "\n  balance "),
			"models":  strings.Index(out, "\n  models "),
		}

		for name, position := range positions {
			if position < 0 {
				t.Fatalf("help output is missing %q:\n%s", name, out)
			}
		}

		if positions["help"] > positions["auth"] {
			t.Errorf("help is not the first command:\n%s", out)
		}

		if positions["balance"] > positions["models"] {
			t.Errorf("balance is not above models:\n%s", out)
		}

		if strings.Contains(out, "\n  completion ") {
			t.Errorf("completion is a root command:\n%s", out)
		}
	})

	t.Run("does not expose the completion command", func(t *testing.T) {
		out, _, err := runRoot(t, cli.Deps{}, "help", "util")
		if err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		if strings.Contains(out, "completion") {
			t.Errorf("util help output mentions completion:\n%s", out)
		}
	})
}
