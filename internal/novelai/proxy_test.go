package novelai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewWithProxy(t *testing.T) {
	t.Run("rejects an invalid proxy", func(t *testing.T) {
		if _, err := NewWithProxy("https://image.novelai.net", "key", "socks5://127.0.0.1:1080"); err == nil {
			t.Error("NewWithProxy() error = nil, want the invalid proxy rejected")
		}
	})

	t.Run("sends requests through the proxy without auth headers", func(t *testing.T) {
		type seenRequest struct {
			path          string
			authorization string
		}

		requests := make(chan seenRequest, 4)
		frame := encodeFrame(t, map[string]any{
			"event_type": "final",
			"image":      []byte("image-bytes"),
		})

		proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests <- seenRequest{
				path:          r.URL.Path,
				authorization: r.Header.Get("Authorization"),
			}

			switch r.URL.Path {
			case userDataPath:
				_, _ = w.Write([]byte(`{"subscription":{"trainingStepsLeft":1200}}`))
			case generatePath:
				_, _ = w.Write(frame)
			default:
				http.NotFound(w, r)
			}
		}))
		t.Cleanup(proxy.Close)

		client, err := NewWithProxy("http://novel.invalid", "", proxy.URL)
		if err != nil {
			t.Fatalf("NewWithProxy() error: %v", err)
		}

		if _, err := client.CheckBalance(context.Background()); err != nil {
			t.Fatalf("CheckBalance() error: %v", err)
		}

		balanceRequest := <-requests
		if balanceRequest.path != userDataPath {
			t.Errorf("balance path = %q, want %q", balanceRequest.path, userDataPath)
		}

		if balanceRequest.authorization != "" {
			t.Errorf("balance Authorization = %q, want it omitted", balanceRequest.authorization)
		}

		images, err := client.Generate(context.Background(), GenerateRequest{
			Model:  "nai-diffusion-5-full",
			Prompt: "a cat",
			Steps:  20,
			Width:  512,
			Height: 512,
			Scale:  7,
			Seed:   1,
		})
		if err != nil {
			t.Fatalf("Generate() error: %v", err)
		}

		if len(images) != 1 || string(images[0]) != "image-bytes" {
			t.Errorf("images = %q, want image-bytes", images)
		}

		generateRequest := <-requests
		if generateRequest.path != generatePath {
			t.Errorf("generate path = %q, want %q", generateRequest.path, generatePath)
		}

		if generateRequest.authorization != "" {
			t.Errorf("generate Authorization = %q, want it omitted", generateRequest.authorization)
		}
	})

	t.Run("reports an unreachable proxy", func(t *testing.T) {
		client, err := NewWithProxy("http://novel.invalid", "", "http://127.0.0.1:1")
		if err != nil {
			t.Fatalf("NewWithProxy() error: %v", err)
		}

		_, err = client.CheckBalance(context.Background())
		if err == nil || !strings.Contains(err.Error(), "request via proxy") {
			t.Errorf("CheckBalance() error = %v, want the proxy failure named", err)
		}
	})
}
