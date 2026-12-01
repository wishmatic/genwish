package genimage

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"

	"github.com/wishmatic/genwish/internal/cli"
	"github.com/wishmatic/genwish/internal/config"
	"github.com/wishmatic/genwish/internal/forge"
	"github.com/wishmatic/genwish/internal/testutil"
)

const neoModelsFixture = `
neo:
  krea:
    checkpoint: hyphoria_v002.safetensors
    encoders:
      - qwen_3_06b_base.safetensors
      - qwen_3_4b_base.safetensors
    preset: krea
    samplers:
      default: Euler
      options:
        - Euler
        - Euler a
    schedulers:
      default: Karras
      options:
        - Automatic
        - Karras
    steps:
      default: 30
      min: 10
      max: 40
    cfg:
      default: 5.0
    hires:
      enabled: true
`

func runImage(
	t *testing.T, newCommand func(cli.Deps) *cobra.Command, deps cli.Deps, args ...string,
) (string, string, error) {
	t.Helper()

	testutil.SetHome(t)

	out := &bytes.Buffer{}
	errOut := &bytes.Buffer{}
	deps.Out = out
	deps.Err = errOut

	err := testutil.Run(t, newCommand(deps), args...)

	return out.String(), errOut.String(), err
}

func runNano(t *testing.T, deps cli.Deps, args ...string) (string, string, error) {
	t.Helper()

	return runImage(t, NewNanoCommand, deps, args...)
}

func runNeo(t *testing.T, deps cli.Deps, args ...string) (string, string, error) {
	t.Helper()

	return runImage(t, NewNeoCommand, deps, args...)
}

func runNovel(t *testing.T, deps cli.Deps, args ...string) (string, string, error) {
	t.Helper()

	return runImage(t, NewNovelCommand, deps, args...)
}

func neoDepsWithModels(t *testing.T) (cli.Deps, <-chan testutil.Request) {
	t.Helper()

	modelsFile := filepath.Join(t.TempDir(), "models.yaml")
	if err := os.WriteFile(modelsFile, []byte(neoModelsFixture), 0o600); err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}

	server, requests := neoForgeServer(t)

	return cli.Deps{
		Forge:  forge.New(server.URL, io.Discard),
		Config: config.Config{Neo: config.NeoConfig{ModelsFile: modelsFile}},
	}, requests
}

func neoForgeServer(t *testing.T) (*httptest.Server, <-chan testutil.Request) {
	t.Helper()

	png := base64.StdEncoding.EncodeToString(testutil.ValidPNG(t, 4, 4))

	return testutil.CaptureServer(t, http.StatusOK, fmt.Sprintf(`{"images":[%q]}`, png))
}

func runNeoRequest(
	t *testing.T, deps cli.Deps, requests <-chan testutil.Request, args ...string,
) testutil.Request {
	t.Helper()

	full := append([]string{"a cat", "--format", "png", "--out", t.TempDir()}, args...)

	if _, _, err := runNeo(t, deps, full...); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	return testutil.NextRequest(t, requests)
}
