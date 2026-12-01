package credential

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/wishmatic/genwish/internal/provider"
)

func TestOpen(t *testing.T) {
	t.Run("rejects neo", func(t *testing.T) {
		if _, err := Open(provider.Neo); err == nil {
			t.Error("Open(neo) error = nil, want an error")
		}
	})

	t.Run("returns the auto store", func(t *testing.T) {
		store, err := Open(provider.Nano)
		if err != nil {
			t.Fatalf("Open(nano) error: %v", err)
		}

		if _, ok := store.(*autoStore); !ok {
			t.Errorf("Open(nano) = %T, want *autoStore", store)
		}
	})
}

func TestStorageWarning(t *testing.T) {
	tests := []struct {
		name       string
		keyringErr error
		path       string
		want       string
	}{
		{name: "silent on a healthy keyring", keyringErr: nil, path: "/tmp/key", want: ""},
		{
			name:       "silent when no key is stored",
			keyringErr: keyring.ErrNotFound,
			path:       "/tmp/key",
			want:       "",
		},
		{
			name:       "names the fallback path",
			keyringErr: errors.New("dbus unavailable"),
			path:       "/tmp/key",
			want:       "/tmp/key",
		},
		{
			name:       "falls back to a generic message",
			keyringErr: errors.New("dbus unavailable"),
			want:       "user-only file",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := storageWarning(tt.keyringErr, tt.path)

			if tt.want == "" {
				if got != "" {
					t.Errorf("storageWarning() = %q, want silence", got)
				}

				return
			}

			if !strings.Contains(got, tt.want) {
				t.Errorf("storageWarning() = %q, want it to contain %q", got, tt.want)
			}
		})
	}
}

func TestFileStore(t *testing.T) {
	t.Run("round trips a key", func(t *testing.T) {
		store := NewFileStoreAt(filepath.Join(t.TempDir(), "api_key"))

		if err := store.Delete(); err != nil {
			t.Fatalf("Delete() before Save error: %v", err)
		}

		if _, err := store.Load(); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Load() before Save error = %v, want ErrNotFound", err)
		}

		if err := store.Save("  file-key  "); err != nil {
			t.Fatalf("Save() error: %v", err)
		}

		key, err := store.Load()
		if err != nil {
			t.Fatalf("Load() error: %v", err)
		}

		if key != "file-key" {
			t.Errorf("Load() = %q, want file-key", key)
		}

		if err := store.Delete(); err != nil {
			t.Fatalf("Delete() error: %v", err)
		}

		if _, err := store.Load(); !errors.Is(err, ErrNotFound) {
			t.Errorf("Load() after Delete error = %v, want ErrNotFound", err)
		}
	})

	t.Run("rejects an empty key", func(t *testing.T) {
		if err := NewFileStoreAt(filepath.Join(t.TempDir(), "api_key")).Save(" "); !errors.Is(
			err,
			ErrEmptyKey,
		) {
			t.Errorf("Save() error = %v, want ErrEmptyKey", err)
		}
	})

	t.Run("keeps providers apart", func(t *testing.T) {
		paths := make(map[string]string)

		for _, name := range []provider.Name{provider.Nano, provider.Novel, provider.Danbooru} {
			store, err := NewFileStore(name)
			if err != nil {
				t.Fatalf("NewFileStore(%s) error: %v", name, err)
			}

			if other, ok := paths[store.path]; ok {
				t.Errorf("%s and %s share the path %q", other, name, store.path)
			}

			paths[store.path] = name.String()
		}
	})

	t.Run("rejects neo", func(t *testing.T) {
		if _, err := NewFileStore(provider.Neo); err == nil {
			t.Error("NewFileStore(neo) error = nil, want an error")
		}
	})
}

func TestAutoStore(t *testing.T) {
	t.Run("loads", func(t *testing.T) {
		t.Run("prefers the first store with a key", func(t *testing.T) {
			store := newAutoStore(
				&stubStore{key: "first"},
				&stubStore{key: "second"},
			)

			key, err := store.Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}

			if key != "first" {
				t.Errorf("Load() = %q, want first", key)
			}
		})

		t.Run("falls through not found and errors", func(t *testing.T) {
			store := newAutoStore(
				&stubStore{loadErr: errors.New("unavailable")},
				&stubStore{},
				&stubStore{key: "file-key"},
			)

			key, err := store.Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}

			if key != "file-key" {
				t.Errorf("Load() = %q, want file-key", key)
			}
		})

		t.Run("reports not found when every store is empty", func(t *testing.T) {
			store := newAutoStore(&stubStore{}, &stubStore{})

			if _, err := store.Load(); !errors.Is(err, ErrNotFound) {
				t.Errorf("Load() error = %v, want ErrNotFound", err)
			}
		})

		t.Run("keeps the underlying error", func(t *testing.T) {
			store := newAutoStore(&stubStore{loadErr: errors.New("unavailable")})

			_, err := store.Load()
			if !errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), "unavailable") {
				t.Errorf("Load() error = %v, want ErrNotFound with the cause", err)
			}
		})
	})

	t.Run("saves", func(t *testing.T) {
		t.Run("uses the first writable store and clears later copies", func(t *testing.T) {
			fallback := &stubStore{key: "old"}
			store := newAutoStore(
				&stubStore{saveErr: errors.New("unavailable")},
				&stubStore{key: "old-pass"},
				fallback,
			)

			if err := store.Save("new-key"); err != nil {
				t.Fatalf("Save() error: %v", err)
			}

			if store.stores[1].(*stubStore).key != "new-key" {
				t.Error("Save() did not write to the first writable store")
			}

			if !fallback.deleted {
				t.Error("Save() left the lower-priority copy behind")
			}
		})

		t.Run("reports the last failure", func(t *testing.T) {
			store := newAutoStore(
				&stubStore{saveErr: errors.New("keyring down")},
				&stubStore{saveErr: errors.New("pass down")},
			)

			err := store.Save("key")
			if err == nil || !strings.Contains(err.Error(), "pass down") {
				t.Errorf("Save() error = %v, want the last failure", err)
			}
		})
	})

	t.Run("deletes", func(t *testing.T) {
		t.Run("clears every reachable store", func(t *testing.T) {
			first := &stubStore{key: "key"}
			second := &stubStore{key: "key"}
			store := newAutoStore(first, second)

			if err := store.Delete(); err != nil {
				t.Fatalf("Delete() error: %v", err)
			}

			if !first.deleted || !second.deleted {
				t.Error("Delete() left a store untouched")
			}
		})

		t.Run("tolerates an unreachable store", func(t *testing.T) {
			unreachable := &stubStore{
				loadErr:   errors.New("unavailable"),
				deleteErr: errors.New("unavailable"),
			}
			reachable := &stubStore{key: "key"}
			store := newAutoStore(unreachable, reachable)

			if err := store.Delete(); err != nil {
				t.Errorf("Delete() error = %v, want the unreachable store tolerated", err)
			}

			if !reachable.deleted {
				t.Error("Delete() left the reachable store untouched")
			}
		})

		t.Run("reports a surviving credential", func(t *testing.T) {
			store := newAutoStore(&stubStore{key: "key", deleteErr: errors.New("locked")})

			err := store.Delete()
			if err == nil || !strings.Contains(err.Error(), "locked") {
				t.Errorf("Delete() error = %v, want the surviving credential reported", err)
			}
		})
	})
}
