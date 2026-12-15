package config

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/wishmatic/genwish/internal/cli"
	"github.com/wishmatic/genwish/internal/config"
	"github.com/wishmatic/genwish/internal/credential"
	"github.com/wishmatic/genwish/internal/testutil"
)

func TestNewLoginCommand(t *testing.T) {
	t.Run("handles its arguments", func(t *testing.T) {
		t.Run("shows help without a provider", func(t *testing.T) {
			out := &bytes.Buffer{}
			cmd := NewLoginCommand(cli.Deps{})
			cmd.SetOut(out)
			cmd.SetErr(&bytes.Buffer{})

			if err := testutil.Run(t, cmd); err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			for _, want := range []string{
				"login <provider>", "Stores a credential",
			} {
				if !strings.Contains(out.String(), want) {
					t.Errorf("stdout does not contain %q:\n%s", want, out)
				}
			}
		})

		t.Run("rejects more than one provider", func(t *testing.T) {
			_, _, err := runLogin(t, cli.Deps{}, "nano", "novel")
			if err == nil || !strings.Contains(err.Error(), "accepts at most 1") {
				t.Errorf("Execute() error = %v, want the extra argument rejected", err)
			}
		})
	})

	t.Run("rejects neo", func(t *testing.T) {
		t.Run("reports the provider does not use a key", func(t *testing.T) {
			_, _, err := runLogin(t, cli.Deps{}, "neo")
			if err == nil || !strings.Contains(err.Error(), "does not use an API key") {
				t.Errorf("Execute() error = %v, want neo rejected", err)
			}
		})
	})

	t.Run("rejects login when a proxy is configured", func(t *testing.T) {
		store := &memoryStore{
			loadErr: errors.New("credential store should not be read"),
			saveErr: errors.New("credential store should not be written"),
		}

		for _, name := range []string{"nano", "novel", "danbooru"} {
			t.Run(name, func(t *testing.T) {
				_, _, err := runLogin(
					t,
					cli.Deps{
						Config:      config.Config{Proxy: "http://127.0.0.1:8080"},
						Credentials: store,
					},
					name,
				)
				if err == nil || !strings.Contains(err.Error(), "login is disabled") ||
					!strings.Contains(err.Error(), "proxy") {
					t.Errorf("Execute() error = %v, want login disabled by proxy", err)
				}

				if store.key != "" || store.deleted || store.saved {
					t.Errorf("store was touched: %+v", store)
				}
			})
		}
	})

	t.Run("stores trimmed stdin", func(t *testing.T) {
		store := &memoryStore{}

		out, errOut, err := runLogin(
			t,
			cli.Deps{
				In:          strings.NewReader("  secret-key\n"),
				Credentials: store,
			},
			"nano",
		)
		if err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		if store.key != "secret-key" {
			t.Errorf("stored key = %q, want secret-key", store.key)
		}

		if !strings.Contains(out, "logged in") {
			t.Errorf("stdout = %q, want a login confirmation", out)
		}

		if strings.Contains(out+errOut, "secret-key") {
			t.Errorf("output leaked the API key: stdout %q, stderr %q", out, errOut)
		}

		if strings.Contains(errOut, "already logged in") {
			t.Errorf("stderr = %q, want no replacement warning", errOut)
		}
	})

	t.Run("warns when already logged in", func(t *testing.T) {
		store := &memoryStore{key: "old-key"}

		out, errOut, err := runLogin(
			t,
			cli.Deps{
				In:          strings.NewReader("new-key\n"),
				Credentials: store,
			},
			"nano",
		)
		if err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		if !strings.Contains(errOut, "nano is already logged in") {
			t.Errorf("stderr = %q, want the replacement warning", errOut)
		}

		if store.key != "new-key" {
			t.Errorf("stored key = %q, want the replacement", store.key)
		}

		if !strings.Contains(out, "logged in") {
			t.Errorf("stdout = %q, want a login confirmation", out)
		}
	})

	t.Run("rejects multiple lines of piped input", func(t *testing.T) {
		store := &memoryStore{}

		_, _, err := runLogin(
			t,
			cli.Deps{
				In:          strings.NewReader("key-from-pipe\nignored\n"),
				Credentials: store,
			},
			"nano",
		)
		if err == nil || !strings.Contains(err.Error(), "single line") {
			t.Fatalf("Execute() error = %v, want a single-line rejection", err)
		}

		if store.key != "" {
			t.Errorf("stored key = %q, want nothing", store.key)
		}

		if _, _, err := runLogin(
			t,
			cli.Deps{
				In:          strings.NewReader("  one-line-key  \n"),
				Credentials: store,
			},
			"nano",
		); err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		if store.key != "one-line-key" {
			t.Errorf("stored key = %q, want one-line-key", store.key)
		}
	})

	t.Run("rejects an empty key", func(t *testing.T) {
		store := &memoryStore{}

		_, _, err := runLogin(
			t,
			cli.Deps{
				In:          strings.NewReader(" \n\t "),
				Credentials: store,
			},
			"nano",
		)
		if !errors.Is(err, credential.ErrEmptyKey) {
			t.Fatalf("Execute() error = %v, want ErrEmptyKey", err)
		}

		if store.key != "" {
			t.Errorf("stored key = %q, want nothing", store.key)
		}
	})

	t.Run("reports a store failure", func(t *testing.T) {
		store := &memoryStore{saveErr: errors.New("keyring exploded")}

		_, _, err := runLogin(
			t,
			cli.Deps{
				In:          strings.NewReader("secret-key\n"),
				Credentials: store,
			},
			"nano",
		)
		if err == nil || !strings.Contains(err.Error(), "store API key") {
			t.Errorf("Execute() error = %v, want a store failure", err)
		}
	})

	t.Run("logs in a Danbooru account", func(t *testing.T) {
		t.Run("stores the login and key", func(t *testing.T) {
			store := &memoryStore{}

			out, errOut, err := runLogin(
				t,
				cli.Deps{
					In:          strings.NewReader("user\nkey\n"),
					Credentials: store,
				},
				"danbooru",
			)
			if err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			if store.key != "user\nkey" {
				t.Errorf("stored credentials = %q, want the login then the key", store.key)
			}

			if !strings.Contains(out, "logged in") {
				t.Errorf("stdout = %q, want a login confirmation", out)
			}

			if strings.Contains(out+errOut, "key\n") {
				t.Errorf("output leaked the API key: stdout %q, stderr %q", out, errOut)
			}
		})

		t.Run("requires both lines", func(t *testing.T) {
			store := &memoryStore{}

			_, _, err := runLogin(
				t,
				cli.Deps{
					In:          strings.NewReader("user\n"),
					Credentials: store,
				},
				"danbooru",
			)
			if err == nil || !strings.Contains(err.Error(), "login line then an API key line") {
				t.Errorf("Execute() error = %v, want a two-line rejection", err)
			}

			if store.key != "" {
				t.Errorf("stored credentials = %q, want nothing", store.key)
			}
		})

		t.Run("warns when already logged in", func(t *testing.T) {
			store := &memoryStore{key: "old\nkey"}

			_, errOut, err := runLogin(
				t,
				cli.Deps{
					In:          strings.NewReader("user\nkey\n"),
					Credentials: store,
				},
				"danbooru",
			)
			if err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			if !strings.Contains(errOut, "danbooru is already logged in") {
				t.Errorf("stderr = %q, want the replacement warning", errOut)
			}

			if store.key != "user\nkey" {
				t.Errorf("stored credentials = %q, want the replacement", store.key)
			}
		})
	})
}
