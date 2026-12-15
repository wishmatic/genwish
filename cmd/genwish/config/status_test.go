package config

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/wishmatic/genwish/internal/cli"
	"github.com/wishmatic/genwish/internal/config"
	"github.com/wishmatic/genwish/internal/credential"
	"github.com/wishmatic/genwish/internal/provider"
	"github.com/wishmatic/genwish/internal/testutil"
)

func runStatusWith(
	t *testing.T, deps cli.Deps, stores map[provider.Name]credential.Store,
) (string, error) {
	t.Helper()

	out := &bytes.Buffer{}
	deps.Out = out
	if deps.Err == nil {
		deps.Err = &bytes.Buffer{}
	}

	open := func(name provider.Name) (credential.Store, error) {
		if store, ok := stores[name]; ok {
			return store, nil
		}

		return &memoryStore{}, nil
	}

	err := runStatus(deps, open)

	return out.String(), err
}

func TestNewStatusCommand(t *testing.T) {
	t.Run("shows each provider", func(t *testing.T) {
		stores := map[provider.Name]credential.Store{
			provider.Nano:     &memoryStore{key: "nano-key"},
			provider.Novel:    &memoryStore{},
			provider.Danbooru: &memoryStore{key: "someone\nkey"},
		}

		out, err := runStatusWith(t, cli.Deps{}, stores)
		if err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) != 4 {
			t.Fatalf("stdout = %q, want a header and three providers", out)
		}

		if got := strings.Join(strings.Fields(lines[0]), " "); got != "PROVIDER STATUS" {
			t.Errorf("header = %q, want PROVIDER STATUS", got)
		}

		want := map[string]string{
			"nano":     "logged in",
			"novel":    "not logged in",
			"danbooru": "logged in as someone",
		}

		for _, line := range lines[1:] {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				t.Errorf("line = %q, want a provider and a status", line)

				continue
			}

			status := strings.Join(fields[1:], " ")
			if want[fields[0]] != status {
				t.Errorf("status for %s = %q, want %q", fields[0], status, want[fields[0]])
			}
		}
	})

	t.Run("reports a store failure", func(t *testing.T) {
		stores := map[provider.Name]credential.Store{
			provider.Nano: &memoryStore{loadErr: errors.New("keyring exploded")},
		}

		_, err := runStatusWith(t, cli.Deps{}, stores)
		if err == nil || !strings.Contains(err.Error(), "keyring exploded") {
			t.Errorf("Execute() error = %v, want the store failure", err)
		}
	})

	t.Run("reports proxy mode without reading credentials", func(t *testing.T) {
		out := &bytes.Buffer{}
		store := &memoryStore{loadErr: errors.New("credential store should not be read")}

		err := testutil.Run(
			t,
			NewStatusCommand(cli.Deps{
				Out:         out,
				Err:         &bytes.Buffer{},
				Config:      config.Config{Proxy: "http://127.0.0.1:8080"},
				Credentials: store,
			}),
		)
		if err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if len(lines) != 4 {
			t.Fatalf("stdout = %q, want a header and three providers", out)
		}

		for _, line := range lines[1:] {
			fields := strings.Fields(line)
			if len(fields) != 2 || fields[1] != "proxy" {
				t.Errorf("line = %q, want a provider reporting proxy", line)
			}
		}
	})

	t.Run("uses the injected store", func(t *testing.T) {
		out := &bytes.Buffer{}

		err := testutil.Run(
			t,
			NewStatusCommand(cli.Deps{
				Out:         out,
				Err:         &bytes.Buffer{},
				Config:      config.Defaults(),
				Credentials: &memoryStore{key: "stored-key"},
			}),
		)
		if err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		if !strings.Contains(out.String(), "nano") ||
			!strings.Contains(out.String(), "logged in") {
			t.Errorf("stdout = %q, want the stored login listed", out)
		}

		if !strings.Contains(out.String(), "not logged in") {
			t.Errorf("stdout = %q, want the danbooru row without a login", out)
		}
	})
}
