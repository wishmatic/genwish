package resolve

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

var (
	pngBytes  = []byte("\x89PNG\r\n\x1a\n and more")
	jpegBytes = []byte("\xff\xd8\xff\xe0 and more")
	webpBytes = []byte("RIFF\x00\x00\x00\x00WEBP and more")
	gifBytes  = []byte("GIF89a and more")
)

func encodeDataURI(mediaType string, data []byte) string {
	return fmt.Sprintf("data:%s;base64,%s", mediaType, base64.StdEncoding.EncodeToString(data))
}

func insertWhitespace(s string) string {
	var b strings.Builder
	for i, ch := range s {
		if i > 0 && i%4 == 0 {
			b.WriteByte('\n')
		}

		b.WriteRune(ch)
	}

	return b.String()
}

func TestResolve(t *testing.T) {
	t.Run("input forms", func(t *testing.T) {
		rawPNG := base64.StdEncoding.EncodeToString(pngBytes)

		tests := []struct {
			name      string
			input     string
			wantMedia string
			wantData  []byte
		}{
			{"png data uri", encodeDataURI(MediaPNG, pngBytes), MediaPNG, pngBytes},
			{"jpeg data uri", encodeDataURI(MediaJPEG, jpegBytes), MediaJPEG, jpegBytes},
			{"webp data uri", encodeDataURI(MediaWebP, webpBytes), MediaWebP, webpBytes},
			{"raw base64 png", rawPNG, MediaPNG, pngBytes},
			{"unpadded base64", base64.RawStdEncoding.EncodeToString(pngBytes), MediaPNG, pngBytes},
			{"url safe base64", base64.RawURLEncoding.EncodeToString(jpegBytes), MediaJPEG, jpegBytes},
			{"base64 with whitespace", insertWhitespace(rawPNG), MediaPNG, pngBytes},
			{"surrounding whitespace", fmt.Sprintf("  %s\n", rawPNG), MediaPNG, pngBytes},
			{"uppercase declared type", encodeDataURI("IMAGE/PNG", pngBytes), MediaPNG, pngBytes},
			{
				"declared type fallback",
				fmt.Sprintf(
					"data:image/png;base64,%s",
					base64.StdEncoding.EncodeToString([]byte("not an image")),
				),
				MediaPNG,
				[]byte("not an image"),
			},
		}

		r := newResolver(t)

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				img, err := r.Resolve(context.Background(), tt.input)
				if err != nil {
					t.Fatalf("Resolve() error: %v", err)
				}

				if img.MediaType != tt.wantMedia {
					t.Errorf("MediaType = %q, want %q", img.MediaType, tt.wantMedia)
				}

				if !bytes.Equal(img.Data, tt.wantData) {
					t.Errorf("Data = %q, want %q", img.Data, tt.wantData)
				}
			})
		}
	})

	t.Run("errors", func(t *testing.T) {
		tests := []struct {
			name       string
			input      string
			wantSubstr string
		}{
			{"empty", "   ", "empty image input"},
			{"data uri missing comma", "data:image/png;base64", "missing comma"},
			{"data uri not base64", "data:image/png,abc", "only base64"},
			{"invalid base64", "%%%not-base64%%%", "invalid base64"},
			{"a gif is not a video model's input", encodeDataURI("image/gif", gifBytes), "image/gif"},
			{"unsupported gif raw", base64.StdEncoding.EncodeToString(gifBytes), "image/gif"},
			{
				"plain text",
				base64.StdEncoding.EncodeToString([]byte("just some words, here")),
				"text/plain",
			},
		}

		r := newResolver(t)

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, err := r.Resolve(context.Background(), tt.input)
				if err == nil {
					t.Fatal("Resolve() expected error, got nil")
				}

				if !strings.Contains(err.Error(), tt.wantSubstr) {
					t.Errorf("error = %q, want substring %q", err.Error(), tt.wantSubstr)
				}

				if !strings.HasPrefix(err.Error(), "resolve:") {
					t.Errorf("error = %q, want resolve prefix", err.Error())
				}
			})
		}
	})

	t.Run("fetches URL", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(pngBytes)
		}))
		defer server.Close()

		img, err := newResolver(t).Resolve(context.Background(), fmt.Sprintf("%s/x.png", server.URL))
		if err != nil {
			t.Fatalf("Resolve() error: %v", err)
		}

		if img.MediaType != MediaPNG {
			t.Errorf("MediaType = %q, want %q", img.MediaType, MediaPNG)
		}

		if !bytes.Equal(img.Data, pngBytes) {
			t.Errorf("Data = %q, want %q", img.Data, pngBytes)
		}
	})

	t.Run("follows multiple redirects", func(t *testing.T) {
		origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(pngBytes)
		}))
		defer origin.Close()

		hop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, fmt.Sprintf("%s/x.png", origin.URL), http.StatusFound)
		}))
		defer hop.Close()

		start := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, hop.URL, http.StatusMovedPermanently)
		}))
		defer start.Close()

		img, err := newResolver(t).Resolve(context.Background(), start.URL)
		if err != nil {
			t.Fatalf("Resolve() error: %v", err)
		}

		if !bytes.Equal(img.Data, pngBytes) {
			t.Errorf("Data = %q, want %q", img.Data, pngBytes)
		}
	})

	t.Run("rejects an image over the limit", func(t *testing.T) {
		r := newResolver(t)
		r.maxBytes = 4

		_, err := r.Resolve(context.Background(), encodeDataURI(MediaPNG, pngBytes))
		if err == nil || !strings.Contains(err.Error(), "byte limit") {
			t.Errorf("Resolve() error = %v, want the limit named", err)
		}
	})
}
