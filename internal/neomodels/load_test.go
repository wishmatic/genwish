package neomodels

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeModels(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "models.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}

	return path
}

func TestLoad(t *testing.T) {
	t.Run("returns the not-exist error", func(t *testing.T) {
		_, err := Load(filepath.Join(t.TempDir(), "models.yaml"))
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Load() error = %v, want not exist", err)
		}
	})

	t.Run("reads the file", func(t *testing.T) {
		path := writeModels(t, "neo:\n  krea:\n    checkpoint: krea.safetensors\n")

		registry, err := Load(path)
		if err != nil {
			t.Fatalf("Load() error: %v", err)
		}

		model, ok := registry.Get("krea")
		if !ok || model.Checkpoint != "krea.safetensors" {
			t.Errorf("model = %+v, want the checkpoint", model)
		}
	})

	t.Run("reads the shipped example", func(t *testing.T) {
		registry, err := Load(filepath.Join("..", "..", "example", "models.yaml"))
		if err != nil {
			t.Fatalf("Load(example) error: %v", err)
		}

		if !slices.Equal(registry.IDs(), []string{"illustrious", "krea"}) {
			t.Errorf("IDs() = %v, want both example models", registry.IDs())
		}

		model, ok := registry.Get("krea")
		if !ok || model.Checkpoint != "hyphoria_v002.safetensors" || !model.Hires.Enabled {
			t.Errorf("model = %+v, want the example entry", model)
		}

		if !strings.Contains(model.Instructions.Usage, "\n") {
			t.Errorf("usage = %q, want multi-line instructions", model.Instructions.Usage)
		}
	})
}

func TestParse(t *testing.T) {
	t.Run("decodes every field", func(t *testing.T) {
		registry, err := Parse([]byte(`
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
      usage: Anime work.
      style: Soft shading.
`))
		if err != nil {
			t.Fatalf("Parse() error: %v", err)
		}

		model, ok := registry.Get("krea")
		if !ok {
			t.Fatal("Parse() did not keep the krea model")
		}

		if model.Checkpoint != "hyphoria_v002.safetensors" || model.Preset != "krea" {
			t.Errorf("model = %+v, want the checkpoint and preset", model)
		}

		if !slices.Equal(
			model.Encoders,
			[]string{
				"qwen_3_06b_base.safetensors", "qwen_3_4b_base.safetensors",
			},
		) {
			t.Errorf("encoders = %v, want both encoders", model.Encoders)
		}

		if model.Samplers.Default != "Euler" ||
			!slices.Equal(model.Samplers.Options, []string{"Euler", "Euler a"}) {
			t.Errorf("samplers = %+v, want Euler and its options", model.Samplers)
		}

		if model.Schedulers.Default != "Automatic" ||
			!slices.Equal(model.Schedulers.Options, []string{"Automatic", "Karras"}) {
			t.Errorf("schedulers = %+v, want Automatic and its options", model.Schedulers)
		}

		if model.Steps.Default == nil || *model.Steps.Default != 20 ||
			model.Steps.Min == nil || *model.Steps.Min != 10 ||
			model.Steps.Max == nil || *model.Steps.Max != 40 {
			t.Errorf("steps = %+v, want 20 within 10 and 40", model.Steps)
		}

		if model.CFG.Default == nil || *model.CFG.Default != 5 ||
			model.CFG.Min == nil || *model.CFG.Min != 1 ||
			model.CFG.Max == nil || *model.CFG.Max != 15 {
			t.Errorf("cfg = %+v, want 5 within 1 and 15", model.CFG)
		}

		if !model.Hires.Enabled {
			t.Error("hires = false, want it enabled")
		}

		if !slices.Equal(model.Sizes, []string{"1024x1024", "832x1216"}) {
			t.Errorf("sizes = %v, want both sizes", model.Sizes)
		}

		if model.Instructions.Usage != "Anime work." ||
			model.Instructions.Style != "Soft shading." {
			t.Errorf("instructions = %+v, want both strings", model.Instructions)
		}
	})

	t.Run("accepts an empty file", func(t *testing.T) {
		registry, err := Parse(nil)
		if err != nil {
			t.Fatalf("Parse() error: %v", err)
		}

		if len(registry) != 0 {
			t.Errorf("registry = %v, want nothing", registry)
		}
	})

	t.Run("accepts a model with no fields", func(t *testing.T) {
		registry, err := Parse([]byte("neo:\n  bare: {}\n"))
		if err != nil {
			t.Fatalf("Parse() error: %v", err)
		}

		if _, ok := registry.Get("bare"); !ok {
			t.Error("Parse() dropped the empty model")
		}
	})

	t.Run("rejects an unknown key", func(t *testing.T) {
		_, err := Parse([]byte("neo:\n  krea:\n    checkpont: typo\n"))
		if err == nil || !containsAll(err.Error(), "unknown key", "checkpont") {
			t.Errorf("Parse() error = %v, want the unknown key", err)
		}
	})

	t.Run("rejects malformed YAML", func(t *testing.T) {
		_, err := Parse([]byte("neo: [\n"))
		if err == nil {
			t.Error("Parse() error = nil, want a parse failure")
		}
	})

	t.Run("names the invalid model", func(t *testing.T) {
		_, err := Parse([]byte("neo:\n  broken:\n    sizes:\n      - wide\n"))
		if err == nil || !containsAll(err.Error(), "neo.broken", "WxH") {
			t.Errorf("Parse() error = %v, want the model and size named", err)
		}
	})
}

func containsAll(value string, parts ...string) bool {
	for _, part := range parts {
		if !strings.Contains(value, part) {
			return false
		}
	}

	return true
}

func TestRegistry(t *testing.T) {
	t.Run("lists its IDs", func(t *testing.T) {
		t.Run("sorts the ids", func(t *testing.T) {
			registry, err := Parse([]byte("neo:\n  zeta: {}\n  alpha: {}\n  mid: {}\n"))
			if err != nil {
				t.Fatalf("Parse() error: %v", err)
			}

			if !slices.Equal(registry.IDs(), []string{"alpha", "mid", "zeta"}) {
				t.Errorf("IDs() = %v, want sorted ids", registry.IDs())
			}
		})
	})

	t.Run("matches an ID or checkpoint", func(t *testing.T) {
		registry, err := Parse([]byte(`
neo:
  krea:
    checkpoint: hyphoria_v002.safetensors
  illustrious:
    checkpoint: illustrious_v1.safetensors
`))
		if err != nil {
			t.Fatalf("Parse() error: %v", err)
		}

		tests := map[string]struct {
			value string
			want  string
		}{
			"by id":         {value: "krea", want: "hyphoria_v002.safetensors"},
			"by checkpoint": {value: "illustrious_v1.safetensors", want: "illustrious_v1.safetensors"},
			"absent":        {value: "unknown.safetensors", want: ""},
		}

		for name, tt := range tests {
			t.Run(name, func(t *testing.T) {
				model, ok := registry.Match(tt.value)

				if ok != (tt.want != "") || model.Checkpoint != tt.want {
					t.Errorf("Match(%q) = %+v, %t, want checkpoint %q", tt.value, model, ok, tt.want)
				}
			})
		}
	})
}
