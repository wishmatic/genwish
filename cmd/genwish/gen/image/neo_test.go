package genimage

import (
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/wishmatic/genwish/internal/cli"
	"github.com/wishmatic/genwish/internal/forge"
)

func TestNewNeoCommand(t *testing.T) {
	t.Run("applies model defaults", func(t *testing.T) {
		t.Run("applies the configured model defaults", func(t *testing.T) {
			deps, requests := neoDepsWithModels(t)

			payload := runNeoRequest(t, deps, requests, "--model", "krea").JSONBody(t)

			checks := map[string]any{
				"sampler_name": "Euler",
				"scheduler":    "Karras",
				"steps":        float64(30),
				"cfg_scale":    float64(5),
				"enable_hr":    true,
			}

			for key, want := range checks {
				if payload[key] != want {
					t.Errorf("%s = %v, want %v", key, payload[key], want)
				}
			}

			override, ok := payload["override_settings"].(map[string]any)
			if !ok {
				t.Fatalf("override_settings = %v, want the model override", payload["override_settings"])
			}

			if override["sd_model_checkpoint"] != "hyphoria_v002.safetensors" ||
				override["forge_preset"] != "krea" {
				t.Errorf("override_settings = %v, want the checkpoint and preset", override)
			}

			modules, _ := override["forge_additional_modules"].([]any)
			if !slices.Equal(
				modules,
				[]any{"qwen_3_06b_base.safetensors", "qwen_3_4b_base.safetensors"},
			) {
				t.Errorf("forge_additional_modules = %v, want both encoders", override)
			}
		})

		t.Run("lets flags override the configured defaults", func(t *testing.T) {
			deps, requests := neoDepsWithModels(t)

			payload := runNeoRequest(t, deps, requests, "--model", "krea", "--sampler-name", "DPM++ 2M").
				JSONBody(t)

			if payload["sampler_name"] != "DPM++ 2M" {
				t.Errorf("sampler_name = %v, want the flag value", payload["sampler_name"])
			}

			if payload["scheduler"] != "Karras" {
				t.Errorf("scheduler = %v, want the configured default kept", payload["scheduler"])
			}
		})

		t.Run("matches a checkpoint filename", func(t *testing.T) {
			deps, requests := neoDepsWithModels(t)

			payload := runNeoRequest(t, deps, requests, "--model", "hyphoria_v002.safetensors").
				JSONBody(t)

			if payload["steps"] != float64(30) {
				t.Errorf("steps = %v, want the configured default", payload["steps"])
			}
		})

		t.Run("falls back to the checkpoint name", func(t *testing.T) {
			server, requests := neoForgeServer(t)
			deps := cli.Deps{Forge: forge.New(server.URL, io.Discard)}

			payload := runNeoRequest(
				t,
				deps,
				requests,
				"--model",
				"custom_v1.safetensors",
				"--forge-preset",
				"krea",
			).JSONBody(t)

			override, ok := payload["override_settings"].(map[string]any)
			if !ok {
				t.Fatalf("override_settings = %v, want the checkpoint override", payload["override_settings"])
			}

			if override["sd_model_checkpoint"] != "custom_v1.safetensors" {
				t.Errorf("sd_model_checkpoint = %v, want the given checkpoint", override["sd_model_checkpoint"])
			}
		})
	})

	t.Run("generates through the Forge", func(t *testing.T) {
		t.Run("requires a model", func(t *testing.T) {
			_, _, err := runNeo(t, cli.Deps{}, "a cat")
			if err == nil || !strings.Contains(err.Error(), "--model is required") {
				t.Errorf("Execute() error = %v, want the missing-model rejection", err)
			}
		})

		t.Run("requires a forge preset", func(t *testing.T) {
			_, _, err := runNeo(t, cli.Deps{}, "a cat", "--model", "x")
			if err == nil || !strings.Contains(err.Error(), "--forge-preset is required") {
				t.Errorf("Execute() error = %v, want the missing-preset rejection", err)
			}
		})
	})
}

func TestResolveNeoFlags(t *testing.T) {
	t.Run("uses the registry ID for the title", func(t *testing.T) {
		deps, _ := neoDepsWithModels(t)
		cmd := &cobra.Command{}

		tests := map[string]string{
			"krea":                      "krea",
			"hyphoria_v002.safetensors": "krea",
			"custom_v1.safetensors":     "custom_v1.safetensors",
		}

		for model, want := range tests {
			_, title, err := resolveNeoFlags(cmd, deps, forgeFlags{model: model})
			if err != nil {
				t.Fatalf("resolveNeoFlags(%q) error: %v", model, err)
			}

			if title != want {
				t.Errorf("resolveNeoFlags(%q) title = %q, want %q", model, title, want)
			}
		}
	})
}
