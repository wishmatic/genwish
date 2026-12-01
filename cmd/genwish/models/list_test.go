package models

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wishmatic/genwish/internal/cli"
	"github.com/wishmatic/genwish/internal/testutil"
)

func TestNewListCommand(t *testing.T) {
	t.Run("defaults to both kinds", func(t *testing.T) {
		imageBody := `{"data": [{"id": "nano-banana", "name": "Nano Banana", "owned_by": "google"}]}`
		videoBody := `{"data": [{"id": "veo2-video", "name": "Veo 2", "owned_by": "google"}]}`

		server, requests := testutil.CaptureServerFunc(t, func(r *http.Request) (int, string) {
			if strings.HasPrefix(r.URL.Path, "/api/v1/image-models") {
				return http.StatusOK, imageBody
			}

			return http.StatusOK, videoBody
		})

		out, err := runList(t, cli.Deps{Nano: testutil.NewNanoClient(t, server.URL)}, "nano")
		if err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		imageRequest := testutil.NextRequest(t, requests)
		if imageRequest.Path != "/api/v1/image-models" || imageRequest.Query != "detailed=true" {
			t.Errorf(
				"image request = %s?%s, want the detailed image list",
				imageRequest.Path,
				imageRequest.Query,
			)
		}
		if imageRequest.Method != http.MethodGet {
			t.Errorf("image method = %s, want GET", imageRequest.Method)
		}
		if auth := imageRequest.Header.Get("Authorization"); auth != "Bearer test-key" {
			t.Errorf("image Authorization = %q, want Bearer test-key", auth)
		}

		videoRequest := testutil.NextRequest(t, requests)
		if videoRequest.Path != "/api/v1/video-models" || videoRequest.Query != "detailed=true" {
			t.Errorf(
				"video request = %s?%s, want the detailed video list",
				videoRequest.Path,
				videoRequest.Query,
			)
		}

		for _, want := range []string{"IMAGE MODELS", "nano-banana", "VIDEO MODELS", "veo2-video"} {
			if !strings.Contains(out, want) {
				t.Errorf("stdout does not contain %q:\n%s", want, out)
			}
		}
	})

	t.Run("filters and limits", func(t *testing.T) {
		t.Run("query matches tags case-insensitively", func(t *testing.T) {
			out := runImageList(t, "--query", "ANIME")

			for _, want := range []string{"hidream", "1 of 3 models shown (1 matched)"} {
				if !strings.Contains(out, want) {
					t.Errorf("stdout does not contain %q:\n%s", want, out)
				}
			}

			for _, unwanted := range []string{"nano-banana", "p-image"} {
				if strings.Contains(out, unwanted) {
					t.Errorf("stdout contains filtered model %q:\n%s", unwanted, out)
				}
			}
		})

		t.Run("limit caps the shown models", func(t *testing.T) {
			out := runImageList(t, "--limit", "2")

			for _, want := range []string{"nano-banana", "hidream", "2 of 3 models shown (3 matched)"} {
				if !strings.Contains(out, want) {
					t.Errorf("stdout does not contain %q:\n%s", want, out)
				}
			}

			if strings.Contains(out, "p-image") {
				t.Errorf("stdout contains a model past the limit:\n%s", out)
			}
		})

		t.Run("zero uses the default limit", func(t *testing.T) {
			out := runImageList(t, "--limit", "0")

			for _, want := range []string{"nano-banana", "hidream", "p-image", "3 of 3 models shown"} {
				if !strings.Contains(out, want) {
					t.Errorf("stdout does not contain %q:\n%s", want, out)
				}
			}
		})
	})

	t.Run("rejects an invalid kind", func(t *testing.T) {
		_, err := runList(t, cli.Deps{}, "nano", "audio")
		if err == nil || !strings.Contains(err.Error(), "not one of") {
			t.Errorf("Execute() error = %v, want an invalid-kind rejection", err)
		}
	})

	t.Run("rejects a limit outside the cap", func(t *testing.T) {
		for _, limit := range []string{"-1", "101"} {
			_, err := runList(t, cli.Deps{}, "nano", "image", "--limit", limit)
			if err == nil || !strings.Contains(err.Error(), "1 to 100") {
				t.Errorf("Execute() error for limit %s = %v, want the accepted range", limit, err)
			}
		}
	})

	t.Run("reports an upstream failure", func(t *testing.T) {
		server, _ := testutil.CaptureServer(t, http.StatusUnauthorized, `{"error":"bad key"}`)

		_, err := runList(t, cli.Deps{Nano: testutil.NewNanoClient(t, server.URL)}, "nano", "image")
		if err == nil ||
			!strings.Contains(err.Error(), "models list image") ||
			!strings.Contains(err.Error(), "401") {
			t.Errorf("Execute() error = %v, want the upstream failure", err)
		}
	})

	t.Run("lists Forge models", func(t *testing.T) {
		t.Run("lists the configured models", func(t *testing.T) {
			path := writeModelsFile(t, `
neo:
  sd:
    checkpoint: sd.safetensors
    preset: default
  xl:
    checkpoint: xl.safetensors
`)

			out, err := runList(t, neoDeps(path), "neo")
			if err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			for _, want := range []string{
				"NEO MODELS", "ID", "PRESET",
				"sd", "default",
				"xl", "2 of 2 models shown",
			} {
				if !strings.Contains(out, want) {
					t.Errorf("stdout does not contain %q:\n%s", want, out)
				}
			}

			if strings.Contains(out, "CHECKPOINT") || strings.Contains(out, "sd.safetensors") {
				t.Errorf("stdout contains the checkpoint column:\n%s", out)
			}
		})

		t.Run("filters by id, checkpoint, and preset", func(t *testing.T) {
			path := writeModelsFile(t, `
neo:
  sd:
    checkpoint: sd.safetensors
    preset: default
  xl:
    checkpoint: xl.safetensors
    preset: krea
`)

			tests := map[string]string{
				"id":         "xl",
				"checkpoint": "sd.safet",
				"preset":     "krea",
			}

			for name, query := range tests {
				out, err := runList(t, neoDeps(path), "neo", "--query", query)
				if err != nil {
					t.Fatalf("Execute() error: %v", err)
				}

				if !strings.Contains(out, "1 of 2 models shown") {
					t.Errorf("%s query stdout = %q, want one match", name, out)
				}
			}
		})

		t.Run("shows every model without pagination", func(t *testing.T) {
			var body strings.Builder
			body.WriteString("neo:\n")

			for i := 0; i < 30; i++ {
				fmt.Fprintf(&body, "  model-%02d:\n    preset: xl\n", i)
			}

			out, err := runList(t, neoDeps(writeModelsFile(t, body.String())), "neo", "--limit", "2")
			if err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			for _, want := range []string{"model-00", "model-29", "30 of 30 models shown"} {
				if !strings.Contains(out, want) {
					t.Errorf("stdout does not contain %q:\n%s", want, out)
				}
			}
		})

		t.Run("defaults to empty when the default file is missing", func(t *testing.T) {
			out, err := runList(t, cli.Deps{}, "neo")
			if err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			if !strings.Contains(out, "0 of 0 models shown") {
				t.Errorf("stdout = %q, want an empty list", out)
			}
		})

		t.Run("reports a missing configured file", func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "missing.yaml")

			_, err := runList(t, neoDeps(path), "neo")
			if err == nil || !strings.Contains(err.Error(), "neo.models_file") {
				t.Errorf("Execute() error = %v, want the missing file reported", err)
			}
		})

		t.Run("reports an invalid models file", func(t *testing.T) {
			path := writeModelsFile(t, `
neo:
  broken:
    sizes:
      - wide
`)

			_, err := runList(t, neoDeps(path), "neo")
			if err == nil || !strings.Contains(err.Error(), `size "wide" is not WxH`) {
				t.Errorf("Execute() error = %v, want the invalid size reported", err)
			}
		})

		t.Run("rejects video", func(t *testing.T) {
			_, err := runList(t, cli.Deps{}, "neo", "video")
			if err == nil || !strings.Contains(err.Error(), "does not serve video") {
				t.Errorf("Execute() error = %v, want a video rejection", err)
			}
		})
	})

	t.Run("lists NovelAI models", func(t *testing.T) {
		t.Run("lists the static models", func(t *testing.T) {
			out, err := runList(t, cli.Deps{}, "novel")
			if err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			for _, want := range []string{"NOVEL MODELS", "nai-diffusion-5-full", "17 of 17 models shown"} {
				if !strings.Contains(out, want) {
					t.Errorf("stdout does not contain %q:\n%s", want, out)
				}
			}
		})

		t.Run("filters and limits", func(t *testing.T) {
			out, err := runList(t, cli.Deps{}, "novel", "--query", "4-5", "--limit", "2")
			if err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			if !strings.Contains(out, "nai-diffusion-4-5-full") ||
				!strings.Contains(out, "2 of 17 models shown (4 matched)") {
				t.Errorf("stdout = %q, want the filtered window", out)
			}
		})

		t.Run("rejects video", func(t *testing.T) {
			_, err := runList(t, cli.Deps{}, "novel", "video")
			if err == nil || !strings.Contains(err.Error(), "does not serve video") {
				t.Errorf("Execute() error = %v, want a video rejection", err)
			}
		})
	})
}
