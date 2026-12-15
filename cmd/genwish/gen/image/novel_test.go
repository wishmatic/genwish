package genimage

import (
	"encoding/binary"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vmihailenco/msgpack/v5"

	"github.com/wishmatic/genwish/internal/cli"
	"github.com/wishmatic/genwish/internal/config"
	"github.com/wishmatic/genwish/internal/credential"
	"github.com/wishmatic/genwish/internal/novelai"
	"github.com/wishmatic/genwish/internal/testutil"
)

func novelFrame(t *testing.T, image []byte) []byte {
	t.Helper()

	payload, err := msgpack.Marshal(map[string]any{"event_type": "final", "image": image})
	if err != nil {
		t.Fatalf("marshal frame: %v", err)
	}

	frame := make([]byte, 4+len(payload))
	binary.BigEndian.PutUint32(frame, uint32(len(payload)))
	copy(frame[4:], payload)

	return frame
}

func TestNewNovelCommand(t *testing.T) {
	t.Run("generates through NovelAI", func(t *testing.T) {
		t.Run("reports a missing key", func(t *testing.T) {
			deps := cli.Deps{
				Config:      config.Defaults(),
				Credentials: credential.NewFileStoreAt(filepath.Join(t.TempDir(), "key")),
			}

			_, _, err := runNovel(t, deps, "a cat")
			if err == nil || !strings.Contains(err.Error(), "genwish auth login novel") {
				t.Errorf("Execute() error = %v, want a login hint", err)
			}
		})

		t.Run("rejects an empty model", func(t *testing.T) {
			_, _, err := runNovel(t, cli.Deps{}, "a cat", "--model", " ")
			if err == nil || !strings.Contains(err.Error(), "--model must not be empty") {
				t.Errorf("Execute() error = %v, want the empty-model rejection", err)
			}
		})

		t.Run("rejects an empty character prompt", func(t *testing.T) {
			_, _, err := runNovel(t, cli.Deps{}, "a cat", "--character-prompt", " ")
			if err == nil || !strings.Contains(err.Error(), "--character-prompt 1 must not be empty") {
				t.Errorf("Execute() error = %v, want the empty-character rejection", err)
			}
		})

		t.Run("rejects more negative than character prompts", func(t *testing.T) {
			_, _, err := runNovel(t, cli.Deps{}, "a cat", "--character-negative-prompt", "hat")
			if err == nil ||
				!strings.Contains(err.Error(), "1 --character-negative-prompt values for 0") {
				t.Errorf("Execute() error = %v, want the count mismatch", err)
			}
		})

		t.Run("sends character prompts", func(t *testing.T) {
			server, requests := testutil.CaptureServer(
				t,
				http.StatusOK,
				string(novelFrame(t, testutil.ValidPNG(t, 4, 4))),
			)

			dir := t.TempDir()

			_, _, err := runNovel(
				t,
				cli.Deps{Novel: novelai.New(server.URL, "test-key")},
				"2girls",
				"--character-prompt",
				"girl, red hair",
				"--character-prompt",
				"girl, blonde hair",
				"--character-negative-prompt",
				"hat",
				"--format",
				"png",
				"--out",
				dir,
			)
			if err != nil {
				t.Fatalf("Execute() error: %v", err)
			}

			body := testutil.NextRequest(t, requests).JSONBody(t)
			params := body["parameters"].(map[string]any)

			characters := params["characterPrompts"].([]any)
			if len(characters) != 2 {
				t.Fatalf("characterPrompts = %v, want two", characters)
			}

			first := characters[0].(map[string]any)
			if first["prompt"] != "girl, red hair" || first["uc"] != "hat" {
				t.Errorf("first character = %v, want the prompt and its negative", first)
			}

			second := characters[1].(map[string]any)
			if second["prompt"] != "girl, blonde hair" || second["uc"] != "" {
				t.Errorf("second character = %v, want the prompt with no negative", second)
			}

			caption := params["v4_prompt"].(map[string]any)["caption"].(map[string]any)
			captions := caption["char_captions"].([]any)
			if len(captions) != 2 {
				t.Fatalf("char_captions = %v, want two", captions)
			}
		})
	})
}
