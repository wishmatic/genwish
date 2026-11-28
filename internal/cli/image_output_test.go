package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/wishmatic/genwish/internal/config"
)

func TestOutputDir(t *testing.T) {
	tests := []struct {
		name      string
		path      string
		requested string
		want      string
	}{
		{
			name:      "uses the requested directory",
			path:      "/from/config",
			requested: "/from/flag",
			want:      "/from/flag",
		},
		{
			name: "falls back to the configured path",
			path: "/from/config",
			want: "/from/config",
		},
		{
			name: "falls back to the working directory",
			want: ".",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := config.Config{Output: config.OutputConfig{Path: tt.path}}

			if got := OutputDir(cfg, tt.requested); got != tt.want {
				t.Errorf("OutputDir() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNewOutputTargetUsesTheConfiguredTimezone(t *testing.T) {
	base := t.TempDir()

	target, err := NewOutputTarget(
		config.Config{Output: config.OutputConfig{Timezone: "Australia/Melbourne"}},
		base,
		"images",
		"nano",
		"nano-banana",
	)
	if err != nil {
		t.Fatalf("NewOutputTarget() error: %v", err)
	}

	if got := target.Now.Location().String(); got != "Australia/Melbourne" {
		t.Errorf("location = %q, want Australia/Melbourne", got)
	}

	target, err = NewOutputTarget(config.Config{}, base, "images", "nano", "nano-banana")
	if err != nil {
		t.Fatalf("NewOutputTarget() error: %v", err)
	}

	if target.Now.Location() != time.Local {
		t.Errorf("location = %q, want the OS local zone", target.Now.Location())
	}
}

func TestWriteImage(t *testing.T) {
	base := t.TempDir()
	now := time.Date(2026, 11, 29, 1, 23, 45, 0, time.FixedZone("AEST", 10*60*60))

	target := OutputTarget{
		Dir:      base,
		Kind:     "images",
		Provider: "neo",
		Model:    "hyphoria_v002.safetensors",
		Now:      now,
	}

	path, err := WriteImage(target, []byte("image bytes"), "image/png")
	if err != nil {
		t.Fatalf("WriteImage() error: %v", err)
	}

	if want := filepath.Join(base, "images", "2026-11-29"); filepath.Dir(path) != want {
		t.Errorf("path = %s, want it under %s", path, want)
	}

	if name := filepath.Base(path); !regexp.MustCompile(
		`^neo-hyphoria-v002-2026-11-29T01-23-45-[a-z0-9]{5}\.png$`,
	).MatchString(name) {
		t.Errorf("name = %q, want provider, model, timestamp, and suffix", name)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}

	if string(data) != "image bytes" {
		t.Errorf("data = %q, want the written bytes", data)
	}
}
