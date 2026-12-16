package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}

	return path
}

func setHome(t *testing.T) string {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	return home
}

func configDir(t *testing.T) string {
	t.Helper()

	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("UserConfigDir() error: %v", err)
	}

	return filepath.Join(dir, "genwish")
}

func TestLoad(t *testing.T) {
	t.Run("applies the built-in defaults", func(t *testing.T) {
		setHome(t)
		dir := configDir(t)

		cfg, err := Load("")
		if err != nil {
			t.Fatalf("Load() error: %v", err)
		}

		if cfg.Output.Format != "webp" ||
			cfg.Output.Path != filepath.Join(dir, "out") {
			t.Errorf("Output = %+v, want webp under the config directory", cfg.Output)
		}

		if cfg.Neo.URL != "http://127.0.0.1:7860" ||
			cfg.Neo.ModelsFile != filepath.Join(dir, "models.yaml") {
			t.Errorf("Neo = %+v, want the local Forge URL and models file", cfg.Neo)
		}

		rate := cfg.Booru.RateLimit
		if rate.RPS != 1 || rate.Burst != 1 || rate.Timeout != 20 {
			t.Errorf("RateLimit = %+v, want 1/1/20", rate)
		}

		if cfg.Proxy != "" {
			t.Errorf("Proxy = %q, want empty", cfg.Proxy)
		}
	})

	t.Run("reads a config file", func(t *testing.T) {
		home := setHome(t)

		path := writeConfig(t, `
proxy: http://user:secret@127.0.0.1:8080 # betterleaks:allow

output:
  format: png
  path: ~/art

neo:
  url: http://forge:7860
  models_file: ~/models.txt

booru:
  rate_limit:
    rps: 2.5
    burst: 3
    timeout: 30
`)

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("Load() error: %v", err)
		}

		if cfg.Output.Format != "png" || cfg.Output.Path != filepath.Join(home, "art") {
			t.Errorf("Output = %+v, want a png under the expanded home path", cfg.Output)
		}

		if cfg.Neo.URL != "http://forge:7860" ||
			cfg.Neo.ModelsFile != filepath.Join(home, "models.txt") {
			t.Errorf("Neo = %+v, want the configured URL and model list", cfg.Neo)
		}

		rate := cfg.Booru.RateLimit
		if rate.RPS != 2.5 || rate.Burst != 3 || rate.Timeout != 30 {
			t.Errorf("RateLimit = %+v, want the configured limits", rate)
		}

		if cfg.Proxy != "http://user:secret@127.0.0.1:8080" { // betterleaks:allow
			t.Errorf("Proxy = %q, want the configured proxy with credentials", cfg.Proxy)
		}
	})

	t.Run("keeps defaults for omitted keys", func(t *testing.T) {
		setHome(t)
		dir := configDir(t)

		path := writeConfig(t, `
output:
  format: jpeg
`)

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("Load() error: %v", err)
		}

		if cfg.Output.Format != "jpeg" ||
			cfg.Output.Path != filepath.Join(dir, "out") {
			t.Errorf("Output = %+v, want only the format overridden", cfg.Output)
		}

		if cfg.Neo.URL != "http://127.0.0.1:7860" {
			t.Errorf("Neo.URL = %q, want the default", cfg.Neo.URL)
		}

		if cfg.Booru.RateLimit.Timeout != 20 {
			t.Errorf("Timeout = %d, want the default", cfg.Booru.RateLimit.Timeout)
		}
	})

	t.Run("reads the shipped example", func(t *testing.T) {
		setHome(t)

		cfg, err := Load(filepath.Join("..", "..", "example", "config.yaml"))
		if err != nil {
			t.Fatalf("Load(example) error: %v", err)
		}

		if cfg.Output.Format != "webp" || cfg.Neo.URL != defaultNeoURL || cfg.Proxy != "" {
			t.Errorf("Load(example) = %+v, want the documented defaults", cfg)
		}
	})

	t.Run("rejects a missing explicit file", func(t *testing.T) {
		setHome(t)
		path := filepath.Join(t.TempDir(), "missing.yaml")

		_, err := Load(path)
		if err == nil || !strings.Contains(err.Error(), "config file") ||
			!strings.Contains(err.Error(), path) {
			t.Errorf("Load() error = %v, want the missing path named", err)
		}
	})

	t.Run("rejects an unknown key", func(t *testing.T) {
		setHome(t)
		path := writeConfig(t, `
output:
  formatt: png
`)

		_, err := Load(path)
		if err == nil || !strings.Contains(err.Error(), "unknown key") ||
			!strings.Contains(err.Error(), "output.formatt") {
			t.Errorf("Load() error = %v, want the unknown key named", err)
		}
	})

	t.Run("rejects a top-level key", func(t *testing.T) {
		setHome(t)
		path := writeConfig(t, "log_level: debug\n")

		_, err := Load(path)
		if err == nil || !strings.Contains(err.Error(), "unknown key") {
			t.Errorf("Load() error = %v, want unknown top-level keys rejected", err)
		}
	})

	t.Run("rejects an invalid proxy URL", func(t *testing.T) {
		setHome(t)
		path := writeConfig(t, "proxy: socks5://user:secret@127.0.0.1:1080\n")

		_, err := Load(path)
		if err == nil || !strings.Contains(err.Error(), "proxy URL") ||
			!strings.Contains(err.Error(), "http or https") {
			t.Errorf("Load() error = %v, want the invalid proxy URL named", err)
		}

		if strings.Contains(err.Error(), "secret") {
			t.Errorf("Load() error = %v, leaked the proxy password", err)
		}
	})

	t.Run("rejects malformed YAML", func(t *testing.T) {
		setHome(t)
		path := writeConfig(t, "output: [\n")

		_, err := Load(path)
		if err == nil || !strings.Contains(err.Error(), "config file") {
			t.Errorf("Load() error = %v, want a parse failure naming the file", err)
		}
	})

	t.Run("ignores removed environment variables", func(t *testing.T) {
		setHome(t)
		dir := configDir(t)

		for _, key := range []string{
			"LOG_LEVEL", "ERROR_DETAIL", "CREDENTIAL_BACKEND", "GENWISH_CREDENTIAL_BACKEND",
			"OUTPUT_FORMAT", "SD_URL", "NEO_MODELS_FILE", "RATE_LIMIT_RPS",
			"RATE_LIMIT_BURST", "REQUEST_TIMEOUT_SECONDS", "MAX_LIMIT", "MAX_OFFSET", "BLOCKED_TAGS",
		} {
			t.Setenv(key, "nonsense")
		}

		cfg, err := Load("")
		if err != nil {
			t.Fatalf("Load() error: %v", err)
		}

		if cfg.Output.Format != "webp" ||
			cfg.Output.Path != filepath.Join(dir, "out") {
			t.Errorf("Output = %+v, want the defaults", cfg.Output)
		}

		if cfg.Neo.URL != "http://127.0.0.1:7860" ||
			cfg.Neo.ModelsFile != filepath.Join(dir, "models.yaml") {
			t.Errorf("Neo = %+v, want the defaults", cfg.Neo)
		}

		if cfg.Booru.RateLimit != (RateLimitConfig{RPS: 1, Burst: 1, Timeout: 20}) {
			t.Errorf("RateLimit = %+v, want the defaults", cfg.Booru.RateLimit)
		}
	})
}

func TestEnsureDefaultFile(t *testing.T) {
	t.Run("creates an empty config", func(t *testing.T) {
		setHome(t)

		if err := EnsureDefaultFile(); err != nil {
			t.Fatalf("EnsureDefaultFile() error: %v", err)
		}

		path := filepath.Join(configDir(t), "config.yaml")

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile() error: %v", err)
		}

		if len(data) != 0 {
			t.Errorf("config = %q, want an empty file", data)
		}
	})

	t.Run("keeps an existing config", func(t *testing.T) {
		setHome(t)
		path := filepath.Join(configDir(t), "config.yaml")

		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatalf("MkdirAll() error: %v", err)
		}

		body := []byte("output:\n  format: png\n")
		if err := os.WriteFile(path, body, 0o600); err != nil {
			t.Fatalf("WriteFile() error: %v", err)
		}

		if err := EnsureDefaultFile(); err != nil {
			t.Fatalf("EnsureDefaultFile() error: %v", err)
		}

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile() error: %v", err)
		}

		if string(data) != string(body) {
			t.Errorf("config = %q, want the existing file untouched", data)
		}
	})
}

func TestDefaults(t *testing.T) {
	t.Run("matches the documented values", func(t *testing.T) {
		setHome(t)
		dir := configDir(t)
		cfg := Defaults()

		if cfg.Output != (OutputConfig{Format: "webp", Path: filepath.Join(dir, "out")}) {
			t.Errorf("Output = %+v, want webp under the config directory", cfg.Output)
		}

		if cfg.Neo != (NeoConfig{
			URL:        "http://127.0.0.1:7860",
			ModelsFile: filepath.Join(dir, "models.yaml"),
		}) {
			t.Errorf("Neo = %+v, want the local Forge URL and models file", cfg.Neo)
		}
	})
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		rate    RateLimitConfig
		wantErr string
	}{
		{
			name:    "accepts the defaults",
			rate:    RateLimitConfig{RPS: 1, Burst: 1, Timeout: 20},
			wantErr: "",
		},
		{
			name:    "rejects a zero rate",
			rate:    RateLimitConfig{RPS: 0, Burst: 1, Timeout: 20},
			wantErr: "booru.rate_limit.rps",
		},
		{
			name:    "rejects a zero burst",
			rate:    RateLimitConfig{RPS: 1, Burst: 0, Timeout: 20},
			wantErr: "booru.rate_limit.burst",
		},
		{
			name:    "rejects a zero timeout",
			rate:    RateLimitConfig{RPS: 1, Burst: 1, Timeout: 0},
			wantErr: "booru.rate_limit.timeout",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := (Config{Booru: BooruConfig{RateLimit: tt.rate}}).Validate()

			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate() error: %v", err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Validate() error = %v, want it to name %s", err, tt.wantErr)
			}
		})
	}
}

func TestNovelAIDefaultsAndValidation(t *testing.T) {
	cfg := Defaults()
	if cfg.NovelAI.RateLimit.RPS != 0.33 || cfg.NovelAI.RateLimit.Burst != 1 ||
		cfg.NovelAI.RateLimit.Timeout != 180 {
		t.Errorf("NovelAI rate limit = %+v", cfg.NovelAI.RateLimit)
	}
	if !cfg.NovelAI.Backoff.Enabled || cfg.NovelAI.Backoff.Initial != 2 || cfg.NovelAI.Backoff.Max != 120 ||
		cfg.NovelAI.Backoff.Multiplier != 2 || cfg.NovelAI.Backoff.MaxRetries != 8 ||
		cfg.NovelAI.Backoff.Jitter != 0.2 {
		t.Errorf("NovelAI backoff = %+v", cfg.NovelAI.Backoff)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
}

func TestNovelAIValidateRejectsBadValues(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Config)
		wantErr string
	}{
		{"rate", func(c *Config) { c.NovelAI.RateLimit.RPS = 0 }, "novelai.rate_limit.rps"},
		{"burst", func(c *Config) { c.NovelAI.RateLimit.Burst = 0 }, "novelai.rate_limit.burst"},
		{"timeout", func(c *Config) { c.NovelAI.RateLimit.Timeout = 0 }, "novelai.rate_limit.timeout"},
		{"initial", func(c *Config) { c.NovelAI.Backoff.Initial = 0 }, "novelai.backoff.initial"},
		{"max", func(c *Config) { c.NovelAI.Backoff.Max = 1 }, "novelai.backoff.max"},
		{"multiplier", func(c *Config) { c.NovelAI.Backoff.Multiplier = 0.5 }, "novelai.backoff.multiplier"},
		{"retries", func(c *Config) { c.NovelAI.Backoff.MaxRetries = -1 }, "novelai.backoff.max_retries"},
		{"jitter", func(c *Config) { c.NovelAI.Backoff.Jitter = 2 }, "novelai.backoff.jitter"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Defaults()
			tt.mutate(&cfg)
			if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Validate() error = %v, want %s", err, tt.wantErr)
			}
		})
	}
}
