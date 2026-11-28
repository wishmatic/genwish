package cli

import (
	"crypto/rand"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	titleRandomLength   = 5
	titleRandomAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	titleTimeLayout     = "2006-01-02T15-04-05"
)

var (
	modelExtensionPattern = regexp.MustCompile(`(?i)\.(safetensors|ckpt|pt|pth|bin|gguf)$`)
	lowerUpperPattern     = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	acronymWordPattern    = regexp.MustCompile(`([A-Z])([A-Z][a-z])`)
	nonAlnumPattern       = regexp.MustCompile(`[^A-Za-z0-9]+`)
)

func mediaTitle(provider, model string, now time.Time) (string, error) {
	suffix, err := randomString(titleRandomLength)
	if err != nil {
		return "", err
	}

	parts := make([]string, 0, 4)

	if provider = kebabCase(provider); provider != "" {
		parts = append(parts, provider)
	}

	model = modelExtensionPattern.ReplaceAllString(strings.TrimSpace(model), "")
	if model = kebabCase(model); model != "" {
		parts = append(parts, model)
	}

	parts = append(parts, now.Format(titleTimeLayout), suffix)

	return strings.Join(parts, "-"), nil
}

func kebabCase(value string) string {
	value = nonAlnumPattern.ReplaceAllString(strings.TrimSpace(value), "-")
	value = lowerUpperPattern.ReplaceAllString(value, "$1-$2")
	value = acronymWordPattern.ReplaceAllString(value, "$1-$2")

	return strings.Trim(value, "-")
}

func randomString(length int) (string, error) {
	buf := make([]byte, length)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate file name: %w", err)
	}

	for i := range buf {
		buf[i] = titleRandomAlphabet[int(buf[i])%len(titleRandomAlphabet)]
	}

	return string(buf), nil
}
