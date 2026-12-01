package genvideo

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wishmatic/genwish/internal/cli"
	"github.com/wishmatic/genwish/internal/testutil"
)

var testVideo = []byte("test video bytes")

func TestNewNanoCommand(t *testing.T) {
	t.Run("writes the downloaded file", func(t *testing.T) {
		var serverURL string
		server, requests := testutil.CaptureServerFunc(t, func(r *http.Request) (int, string) {
			switch r.URL.Path {
			case "/input.png":
				return http.StatusOK, string(testutil.PNG)
			case "/api/generate-video":
				return http.StatusOK, `{"runId":"run-1","status":"queued","model":"veo2-video"}`
			case "/api/video/status":
				return http.StatusOK, fmt.Sprintf(
					`{"status":"completed","videoUrl":%q,"data":{"cost":0.25}}`,
					fmt.Sprintf("%s/video.mp4", serverURL),
				)
			case "/video.mp4":
				return http.StatusOK, string(testVideo)
			default:
				return http.StatusNotFound, ""
			}
		})
		serverURL = server.URL

		dir := t.TempDir()

		out, _, err := runNano(
			t,
			cli.Deps{Nano: testutil.NewNanoClient(t, server.URL)},
			"a wave",
			"--model",
			"veo2-video",
			"--image",
			fmt.Sprintf("%s/input.png", server.URL),
			"--negative-prompt",
			"blur",
			"--duration",
			"5",
			"--aspect-ratio",
			"16:9",
			"--resolution",
			"720p",
			"--seed",
			"7",
			"--generate-audio",
			"--out",
			dir,
		)
		if err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		submit := testutil.NextRequestPath(t, requests, "/api/generate-video")
		if submit.Method != http.MethodPost {
			t.Errorf("submit method = %s, want POST", submit.Method)
		}

		body := submit.JSONBody(t)
		checks := map[string]any{
			"model":           "veo2-video",
			"prompt":          "a wave",
			"negative_prompt": "blur",
			"duration":        "5",
			"aspect_ratio":    "16:9",
			"resolution":      "720p",
			"mode":            "image-to-video",
			"seed":            float64(7),
			"generateAudio":   true,
		}
		for field, want := range checks {
			if body[field] != want {
				t.Errorf("%s = %v, want %v", field, body[field], want)
			}
		}

		image, ok := body["imageDataUrl"].(string)
		if !ok || !strings.HasPrefix(image, "data:image/png;base64,") {
			t.Errorf("imageDataUrl = %v, want the resolved image", body["imageDataUrl"])
		}

		status := testutil.NextRequestPath(t, requests, "/api/video/status")
		if status.Query != "requestId=run-1" {
			t.Errorf("status query = %q, want requestId=run-1", status.Query)
		}

		files, err := filepath.Glob(filepath.Join(dir, "videos", "*", "*.mp4"))
		if err != nil {
			t.Fatalf("Glob() error: %v", err)
		}
		if len(files) != 1 {
			t.Fatalf("files = %v, want one video", files)
		}

		data, err := os.ReadFile(files[0])
		if err != nil {
			t.Fatalf("ReadFile() error: %v", err)
		}
		if string(data) != string(testVideo) {
			t.Errorf("video content = %q, want the downloaded bytes", data)
		}

		if !strings.Contains(out, dir) || !strings.Contains(out, "Cost: $0.25") {
			t.Errorf("stdout does not contain the path and cost:\n%s", out)
		}
	})

	t.Run("leaves no file when the download fails", func(t *testing.T) {
		var serverURL string
		server, _ := testutil.CaptureServerFunc(t, func(r *http.Request) (int, string) {
			switch r.URL.Path {
			case "/api/generate-video":
				return http.StatusOK, `{"runId":"run-1","status":"queued","model":"veo2-video"}`
			case "/api/video/status":
				return http.StatusOK, fmt.Sprintf(
					`{"status":"completed","videoUrl":%q,"data":{"cost":0.25}}`,
					fmt.Sprintf("%s/video.mp4", serverURL),
				)
			case "/video.mp4":
				return http.StatusInternalServerError, "boom"
			default:
				return http.StatusNotFound, ""
			}
		})
		serverURL = server.URL

		dir := t.TempDir()

		_, _, err := runNano(
			t,
			cli.Deps{Nano: testutil.NewNanoClient(t, server.URL)},
			"a wave",
			"--model",
			"veo2-video",
			"--out",
			dir,
		)
		if err == nil || !strings.Contains(err.Error(), "gen video") {
			t.Fatalf("Execute() error = %v, want a download failure", err)
		}

		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("ReadDir() error: %v", err)
		}
		if len(entries) != 0 {
			t.Errorf("output directory contains %d files, want none", len(entries))
		}
	})

	t.Run("defaults the model", func(t *testing.T) {
		var serverURL string
		server, requests := testutil.CaptureServerFunc(t, func(r *http.Request) (int, string) {
			switch r.URL.Path {
			case "/api/generate-video":
				return http.StatusOK, `{"runId":"run-1","status":"queued"}`
			case "/api/video/status":
				return http.StatusOK, fmt.Sprintf(
					`{"status":"completed","videoUrl":%q,"data":{"cost":0}}`,
					fmt.Sprintf("%s/video.mp4", serverURL),
				)
			case "/video.mp4":
				return http.StatusOK, string(testVideo)
			default:
				return http.StatusNotFound, ""
			}
		})
		serverURL = server.URL

		_, _, err := runNano(
			t,
			cli.Deps{Nano: testutil.NewNanoClient(t, server.URL)},
			"a wave",
			"--out",
			t.TempDir(),
		)
		if err != nil {
			t.Fatalf("Execute() error: %v", err)
		}

		submit := testutil.NextRequestPath(t, requests, "/api/generate-video")
		body := submit.JSONBody(t)

		if got := body["model"]; got != defaultVideoModel {
			t.Errorf("model = %v, want %v", got, defaultVideoModel)
		}

		if got := body["duration"]; got != "10" {
			t.Errorf("duration = %v, want 10", got)
		}

		if got := body["resolution"]; got != "480p" {
			t.Errorf("resolution = %v, want 480p", got)
		}
	})
}
