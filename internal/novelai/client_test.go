package novelai

import "testing"

func TestResolveSeed(t *testing.T) {
	client := New("http://example.com", "k")
	client.randomSeed = func() uint32 { return 7 }

	t.Run("uses a random seed when unset", func(t *testing.T) {
		if got := client.resolveSeed(-1); got != 7 {
			t.Errorf("resolveSeed(-1) = %d, want the stubbed 7", got)
		}
	})

	t.Run("keeps a requested seed", func(t *testing.T) {
		if got := client.resolveSeed(42); got != 42 {
			t.Errorf("resolveSeed(42) = %d, want 42", got)
		}
	})
}

func TestNew(t *testing.T) {
	t.Run("trims base URL", func(t *testing.T) {
		client := New("https://image.novelai.net/", "sk-x")

		if client.baseURL != "https://image.novelai.net" {
			t.Errorf("baseURL = %q, want https://image.novelai.net", client.baseURL)
		}

		if client.apiKey != "sk-x" {
			t.Errorf("apiKey = %q, want sk-x", client.apiKey)
		}
	})

	t.Run("accepts empty key", func(t *testing.T) {
		if client := New("http://example.com", ""); client.apiKey != "" {
			t.Errorf("apiKey = %q, want empty", client.apiKey)
		}
	})
}
