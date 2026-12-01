package models

import (
	"net/http"
	"strings"
	"testing"

	"github.com/wishmatic/genwish/internal/cli"
	"github.com/wishmatic/genwish/internal/testutil"
)

const nanoDetailBody = `{"data": [{
	"id": "nano-banana",
	"name": "Nano Banana",
	"owned_by": "google",
	"description": "Fast image editing.",
	"tags": ["editing"],
	"capabilities": {"chat": true},
	"supported_parameters": {"size": true},
	"pricing": {"image": 0.02}
}]}`

const videoDetailBody = `{"data": [{
	"id": "veo2-video",
	"name": "Veo 2",
	"owned_by": "google",
	"capabilities": {"audio": true}
}]}`

func nanoDetailServer(t *testing.T) cli.Deps {
	t.Helper()

	server, _ := testutil.CaptureServerFunc(t, func(r *http.Request) (int, string) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/image-models") {
			return http.StatusOK, nanoDetailBody
		}

		return http.StatusOK, videoDetailBody
	})

	return cli.Deps{Nano: testutil.NewNanoClient(t, server.URL)}
}
