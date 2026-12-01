package novelai

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestDecodeFinalImage(t *testing.T) {
	t.Run("SSE final event", func(t *testing.T) {
		image, err := decodeFinalImage(strings.NewReader(sseFinalEvent(t, []byte("png"))))
		if err != nil {
			t.Fatalf("decodeFinalImage() error: %v", err)
		}

		if string(image) != "png" {
			t.Errorf("image = %q, want png", image)
		}
	})

	t.Run("SSE skips intermediate events", func(t *testing.T) {
		stream := fmt.Sprintf(`event: intermediate
data: {"event_type":"intermediate","image":"c3RlcA=="}

%s`, sseFinalEvent(t, []byte("final")))

		image, err := decodeFinalImage(strings.NewReader(stream))
		if err != nil {
			t.Fatalf("decodeFinalImage() error: %v", err)
		}

		if string(image) != "final" {
			t.Errorf("image = %q, want final", image)
		}
	})

	t.Run("SSE multiline data", func(t *testing.T) {
		stream := fmt.Sprintf(`data: {"event_type":"final",
data: "image":"%s"}

`, base64.StdEncoding.EncodeToString([]byte("png")))

		image, err := decodeFinalImage(strings.NewReader(stream))
		if err != nil {
			t.Fatalf("decodeFinalImage() error: %v", err)
		}

		if string(image) != "png" {
			t.Errorf("image = %q, want png", image)
		}
	})

	t.Run("SSE without trailing blank line", func(t *testing.T) {
		stream := strings.TrimRight(sseFinalEvent(t, []byte("png")), "\n")

		image, err := decodeFinalImage(strings.NewReader(stream))
		if err != nil {
			t.Fatalf("decodeFinalImage() error: %v", err)
		}

		if string(image) != "png" {
			t.Errorf("image = %q, want png", image)
		}
	})

	t.Run("SSE without final event", func(t *testing.T) {
		stream := `event: intermediate
data: {"event_type":"intermediate","image":"c3RlcA=="}

`

		if _, err := decodeFinalImage(strings.NewReader(stream)); !errors.Is(err, errNoFinalImage) {
			t.Fatalf("error = %v, want errNoFinalImage", err)
		}
	})

	t.Run("SSE error event", func(t *testing.T) {
		stream := `event: error
data: {"event_type":"error","message":"bad init image"}

`

		_, err := decodeFinalImage(strings.NewReader(stream))
		if err == nil {
			t.Fatal("decodeFinalImage() error = nil, want an error")
		}

		if !strings.Contains(err.Error(), "bad init image") {
			t.Errorf("error = %q, want the server message", err.Error())
		}
	})

	t.Run("reads a binary frame", func(t *testing.T) {
		stream := bytes.NewReader(encodeFrame(
			t,
			map[string]any{
				"event_type": "final",
				"image":      []byte("png"),
			},
		))

		image, err := decodeFinalImage(stream)
		if err != nil {
			t.Fatalf("decodeFinalImage() error: %v", err)
		}

		if string(image) != "png" {
			t.Errorf("image = %q, want png", image)
		}
	})

	t.Run("reads a base64 frame", func(t *testing.T) {
		stream := bytes.NewReader(encodeFrame(
			t,
			map[string]any{
				"event_type": "final",
				"image":      base64.StdEncoding.EncodeToString([]byte("png")),
			},
		))

		image, err := decodeFinalImage(stream)
		if err != nil {
			t.Fatalf("decodeFinalImage() error: %v", err)
		}

		if string(image) != "png" {
			t.Errorf("image = %q, want png", image)
		}
	})

	t.Run("skips intermediate frames", func(t *testing.T) {
		stream := bytes.NewReader(bytes.Join(
			[][]byte{
				encodeFrame(t, map[string]any{"event_type": "intermediate", "image": []byte("step")}),
				encodeFrame(t, map[string]any{"event_type": "final", "image": []byte("final")}),
			},
			nil,
		))

		image, err := decodeFinalImage(stream)
		if err != nil {
			t.Fatalf("decodeFinalImage() error: %v", err)
		}

		if string(image) != "final" {
			t.Errorf("image = %q, want final", image)
		}
	})

	t.Run("returns first final frame", func(t *testing.T) {
		stream := bytes.NewReader(bytes.Join(
			[][]byte{
				encodeFrame(t, map[string]any{"event_type": "final", "image": []byte("first")}),
				encodeFrame(t, map[string]any{"event_type": "final", "image": []byte("second")}),
			},
			nil,
		))

		image, err := decodeFinalImage(stream)
		if err != nil {
			t.Fatalf("decodeFinalImage() error: %v", err)
		}

		if string(image) != "first" {
			t.Errorf("image = %q, want first", image)
		}
	})

	t.Run("truncated frame", func(t *testing.T) {
		frame := encodeFrame(t, map[string]any{"event_type": "final", "image": []byte("png")})

		if _, err := decodeFinalImage(bytes.NewReader(frame[:len(frame)-1])); err == nil {
			t.Fatal("decodeFinalImage() error = nil, want an error")
		}
	})

	t.Run("empty stream", func(t *testing.T) {
		_, err := decodeFinalImage(bytes.NewReader(nil))

		if !errors.Is(err, errNoFinalImage) {
			t.Fatalf("error = %v, want errNoFinalImage", err)
		}

		if err.Error() != "novelai stream ended without producing an image" {
			t.Errorf("error = %q", err.Error())
		}
	})

	t.Run("without final frame", func(t *testing.T) {
		stream := bytes.NewReader(encodeFrame(
			t,
			map[string]any{
				"event_type": "intermediate",
				"image":      []byte("step"),
			},
		))

		if _, err := decodeFinalImage(stream); !errors.Is(err, errNoFinalImage) {
			t.Fatalf("error = %v, want errNoFinalImage", err)
		}
	})

	t.Run("rejects oversized frame", func(t *testing.T) {
		header := make([]byte, 4)
		binary.BigEndian.PutUint32(header, maxFrameBytes+1)

		_, err := decodeFinalImage(bytes.NewReader(header))
		if err == nil {
			t.Fatal("decodeFinalImage() error = nil, want an error")
		}

		if !strings.Contains(err.Error(), "cap") {
			t.Errorf("error = %q, want it to mention the cap", err.Error())
		}
	})
}
