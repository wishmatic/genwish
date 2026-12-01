package models

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wishmatic/genwish/internal/cli"
	"github.com/wishmatic/genwish/internal/config"
)

func writeModelsFile(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "models.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}

	return path
}

func neoDeps(path string) cli.Deps {
	return cli.Deps{Config: config.Config{Neo: config.NeoConfig{ModelsFile: path}}}
}
