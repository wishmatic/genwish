package cli

import (
	"regexp"
	"testing"
	"time"
)

func TestKebabCase(t *testing.T) {
	tests := map[string]string{
		"analogMadnessKrea2Turbo_v20":    "analog-Madness-Krea2-Turbo-v20",
		"JANKUTrainedChenkinNoobai_v777": "JANKU-Trained-Chenkin-Noobai-v777",
		"bytedance/seedream-v5.0-pro":    "bytedance-seedream-v5-0-pro",
		"nai-diffusion-5-full":           "nai-diffusion-5-full",
		"nano-banana":                    "nano-banana",
		"  ":                             "",
	}

	for input, want := range tests {
		name := input
		if name == "  " {
			name = "blank"
		}

		t.Run(name, func(t *testing.T) {
			if got := kebabCase(input); got != want {
				t.Errorf("kebabCase(%q) = %q, want %q", input, got, want)
			}
		})
	}
}

func TestMediaTitle(t *testing.T) {
	t.Run("builds a timestamped title", func(t *testing.T) {
		now := time.Date(2026, 11, 29, 1, 23, 45, 0, time.FixedZone("AEST", 10*60*60))

		title, err := mediaTitle("neo", "hyphoria_v002.safetensors", now)
		if err != nil {
			t.Fatalf("mediaTitle() error: %v", err)
		}

		if !regexp.MustCompile(
			`^2026-11-29T01-23-45-neo-hyphoria-v002-[a-z0-9]{5}$`,
		).MatchString(title) {
			t.Errorf("title = %q, want provider, model, timestamp, and suffix", title)
		}
	})
}
