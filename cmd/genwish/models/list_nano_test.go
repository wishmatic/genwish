package models

import (
	"net/http"
	"testing"

	"github.com/wishmatic/genwish/internal/cli"
	"github.com/wishmatic/genwish/internal/testutil"
)

const imageModelsBody = `{
	"data": [
		{
			"id": "nano-banana", "name": "Nano Banana", "owned_by": "google",
			"description": "Fast image editing.", "tags": ["editing"]
		},
		{
			"id": "hidream", "name": "HiDream", "owned_by": "hidream",
			"description": "Illustration and anime.", "tags": ["anime"]
		},
		{
			"id": "p-image", "name": "P-Image", "description": "Cheap drafts.",
			"tags": ["text-to-image"]
		}
	]
}`

func runImageList(t *testing.T, args ...string) string {
	t.Helper()

	server, _ := testutil.CaptureServer(t, http.StatusOK, imageModelsBody)
	commandArgs := append([]string{"nano", "image"}, args...)

	out, err := runList(t, cli.Deps{Nano: testutil.NewNanoClient(t, server.URL)}, commandArgs...)
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	return out
}
