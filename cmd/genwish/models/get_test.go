package models

import (
	"net/http"
	"strings"
	"testing"

	"github.com/wishmatic/genwish/internal/cli"
	"github.com/wishmatic/genwish/internal/testutil"
)

func TestNewGetCommand(t *testing.T) {
	t.Run("gets a NanoGPT model", func(t *testing.T) {
		t.Run("finds a model in either kind", func(t *testing.T) {
			out, err := runGet(t, nanoDetailServer(t), "nano", "nano-banana")
			if err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			for _, want := range []string{
				"id: nano-banana",
				"name: Nano Banana",
				"owner: google",
				"description: Fast image editing.",
				"tags: editing",
				`capabilities: {"chat":true}`,
				`supported_parameters: {"size":true}`,
				`pricing: {"image":0.02}`,
			} {
				if !strings.Contains(out, want) {
					t.Errorf("stdout does not contain %q:\n%s", want, out)
				}
			}
		})

		t.Run("uses the requested kind", func(t *testing.T) {
			out, err := runGet(t, nanoDetailServer(t), "nano", "veo2-video", "video")
			if err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			if !strings.Contains(out, "id: veo2-video") || !strings.Contains(out, `"audio":true`) {
				t.Errorf("stdout = %q, want the video model", out)
			}
		})

		t.Run("reports an unserved model", func(t *testing.T) {
			_, err := runGet(t, nanoDetailServer(t), "nano", "absent")
			if err == nil || !strings.Contains(err.Error(), "is not served by nano") {
				t.Errorf("Execute() error = %v, want the unserved model", err)
			}
		})

		t.Run("rejects an invalid kind", func(t *testing.T) {
			_, err := runGet(t, nanoDetailServer(t), "nano", "nano-banana", "audio")
			if err == nil || !strings.Contains(err.Error(), "not one of") {
				t.Errorf("Execute() error = %v, want the invalid kind", err)
			}
		})

		t.Run("reports an upstream failure", func(t *testing.T) {
			server, _ := testutil.CaptureServer(t, http.StatusUnauthorized, `{"error":"bad key"}`)

			_, err := runGet(
				t,
				cli.Deps{Nano: testutil.NewNanoClient(t, server.URL)},
				"nano",
				"nano-banana",
				"image",
			)
			if err == nil || !strings.Contains(err.Error(), "models get image") {
				t.Errorf("Execute() error = %v, want the upstream failure", err)
			}
		})
	})

	t.Run("gets a Forge model", func(t *testing.T) {
		t.Run("prints the full entry", func(t *testing.T) {
			path := writeModelsFile(t, `
neo:
  krea:
    checkpoint: hyphoria_v002.safetensors
    encoders:
      - qwen_3_06b_base.safetensors
      - qwen_3_4b_base.safetensors
    preset: krea
    sizes:
      - 1024x1024
      - 832x1216
    samplers:
      default: Euler
      options:
        - Euler
        - Euler a
    schedulers:
      default: Automatic
      options:
        - Automatic
        - Karras
    steps:
      default: 20
      min: 10
      max: 40
    cfg:
      default: 5.0
      min: 1.0
      max: 15.0
    hires:
      enabled: true
    instructions:
      usage: Anime and illustration work.
      style: Soft shading with crisp line art.
`)

			out, err := runGet(t, neoDeps(path), "neo", "krea")
			if err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			for _, want := range []string{
				"id: krea",
				"checkpoint: hyphoria_v002.safetensors",
				"encoders: qwen_3_06b_base.safetensors, qwen_3_4b_base.safetensors",
				"preset: krea",
				"samplers:\n  default: Euler\n  options: Euler, Euler a",
				"schedulers:\n  default: Automatic\n  options: Automatic, Karras",
				"steps:\n  default: 20\n  min: 10\n  max: 40",
				"cfg:\n  default: 5\n  min: 1\n  max: 15",
				"hires:\n  enabled: true",
				"sizes: 1024x1024, 832x1216",
				"instructions:\n  usage: Anime and illustration work.\n  style: Soft shading",
			} {
				if !strings.Contains(out, want) {
					t.Errorf("stdout does not contain %q:\n%s", want, out)
				}
			}
		})

		t.Run("renders multi-line instructions", func(t *testing.T) {
			path := writeModelsFile(t, `
neo:
  notes:
    instructions:
      usage: |
        First line.
        Second line.
      style: |
        Anime: foo
        Chibi: bar
`)

			out, err := runGet(t, neoDeps(path), "neo", "notes")
			if err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			want := "instructions:\n" +
				"  usage: |\n    First line.\n    Second line.\n" +
				"  style: |\n    Anime: foo\n    Chibi: bar\n"

			if !strings.Contains(out, want) {
				t.Errorf("stdout does not contain the multi-line instructions:\n%s", out)
			}
		})

		t.Run("prints only the configured fields", func(t *testing.T) {
			path := writeModelsFile(t, "neo:\n  bare: {}\n")

			out, err := runGet(t, neoDeps(path), "neo", "bare")
			if err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			if out != "id: bare\n" {
				t.Errorf("stdout = %q, want just the id", out)
			}
		})

		t.Run("reports an unconfigured model", func(t *testing.T) {
			out, err := runGet(t, neoDeps(writeModelsFile(t, "")), "neo", "absent")
			if err == nil || !strings.Contains(err.Error(), "is not configured for neo") {
				t.Errorf("Execute() error = %v, want the unconfigured model", err)
			}

			if out != "" {
				t.Errorf("stdout = %q, want nothing printed", out)
			}
		})

		t.Run("rejects video", func(t *testing.T) {
			_, err := runGet(t, neoDeps(writeModelsFile(t, "")), "neo", "krea", "video")
			if err == nil || !strings.Contains(err.Error(), "does not serve video") {
				t.Errorf("Execute() error = %v, want a video rejection", err)
			}
		})

		t.Run("reports an invalid models file", func(t *testing.T) {
			path := writeModelsFile(t, `
neo:
  broken:
    samplers:
      options:
        - Euler
`)

			_, err := runGet(t, neoDeps(path), "neo", "broken")
			if err == nil || !strings.Contains(err.Error(), "samplers.default is required") {
				t.Errorf("Execute() error = %v, want the invalid sampler reported", err)
			}
		})
	})

	t.Run("gets a NovelAI model", func(t *testing.T) {
		t.Run("prints the static model", func(t *testing.T) {
			out, err := runGet(t, cli.Deps{}, "novel", "nai-diffusion-5-full")
			if err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			if out != "id: nai-diffusion-5-full\nkind: image\n" {
				t.Errorf("stdout = %q, want the image model", out)
			}
		})

		t.Run("reports an unserved model", func(t *testing.T) {
			_, err := runGet(t, cli.Deps{}, "novel", "absent")
			if err == nil || !strings.Contains(err.Error(), "is not served by novel") {
				t.Errorf("Execute() error = %v, want the unserved model", err)
			}
		})

		t.Run("rejects video", func(t *testing.T) {
			_, err := runGet(t, cli.Deps{}, "novel", "nai-diffusion-5-full", "video")
			if err == nil || !strings.Contains(err.Error(), "does not serve video") {
				t.Errorf("Execute() error = %v, want a video rejection", err)
			}
		})
	})
}
