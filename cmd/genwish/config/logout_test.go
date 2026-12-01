package config

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/wishmatic/genwish/internal/cli"
	"github.com/wishmatic/genwish/internal/testutil"
)

func TestNewLogoutCommand(t *testing.T) {
	t.Run("shows help without a provider", func(t *testing.T) {
		out := &bytes.Buffer{}
		cmd := NewLogoutCommand(cli.Deps{})
		cmd.SetOut(out)
		cmd.SetErr(&bytes.Buffer{})

		if err := testutil.Run(t, cmd); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		if !strings.Contains(out.String(), "logout <provider>") {
			t.Errorf("stdout = %q, want the logout usage", out)
		}
	})

	t.Run("rejects neo", func(t *testing.T) {
		t.Run("reports the provider does not use a key", func(t *testing.T) {
			_, _, err := runLogout(t, cli.Deps{}, "neo")
			if err == nil || !strings.Contains(err.Error(), "does not use an API key") {
				t.Errorf("Execute() error = %v, want neo rejected", err)
			}
		})
	})

	t.Run("deletes the stored key", func(t *testing.T) {
		store := &memoryStore{key: "secret-key"}

		out, _, err := runLogout(t, cli.Deps{Credentials: store}, "nano")
		if err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		if !store.deleted || store.key != "" {
			t.Errorf("store after logout = %+v, want the key deleted", store)
		}

		if !strings.Contains(out, "logged out") {
			t.Errorf("stdout = %q, want a logout confirmation", out)
		}
	})

	t.Run("succeeds without a stored key", func(t *testing.T) {
		store := &memoryStore{}

		if _, _, err := runLogout(t, cli.Deps{Credentials: store}, "nano"); err != nil {
			t.Errorf("Execute() error: %v", err)
		}
	})

	t.Run("reports a delete failure", func(t *testing.T) {
		store := &memoryStore{deleteErr: errors.New("delete failed")}

		_, _, err := runLogout(t, cli.Deps{Credentials: store}, "nano")
		if err == nil || !strings.Contains(err.Error(), "delete API key") {
			t.Errorf("Execute() error = %v, want a delete failure", err)
		}
	})

	t.Run("deletes the Danbooru credential", func(t *testing.T) {
		store := &memoryStore{key: "user\nkey"}

		out, _, err := runLogout(t, cli.Deps{Credentials: store}, "danbooru")
		if err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		if !store.deleted || store.key != "" {
			t.Errorf("store after logout = %+v, want the credential deleted", store)
		}

		if !strings.Contains(out, "logged out") {
			t.Errorf("stdout = %q, want a logout confirmation", out)
		}
	})
}
