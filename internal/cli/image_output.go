package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wishmatic/genwish/internal/config"
	"github.com/wishmatic/genwish/internal/format"
)

type OutputTarget struct {
	Dir      string
	Kind     string
	Provider string
	Model    string
	Now      time.Time
}

func NewOutputTarget(
	cfg config.Config, requestedDir, kind, provider, model string,
) (OutputTarget, error) {
	location, err := outputLocation(cfg)
	if err != nil {
		return OutputTarget{}, err
	}

	return OutputTarget{
		Dir:      OutputDir(cfg, requestedDir),
		Kind:     kind,
		Provider: provider,
		Model:    model,
		Now:      time.Now().In(location),
	}, nil
}

func outputLocation(cfg config.Config) (*time.Location, error) {
	if cfg.Output.Timezone == "" {
		return time.Local, nil
	}

	location, err := time.LoadLocation(cfg.Output.Timezone)
	if err != nil {
		return nil, fmt.Errorf("output.timezone: %w", err)
	}

	return location, nil
}

func OutputFormat(cfg config.Config, requested string) (format.Format, error) {
	if requested != "" {
		return format.Parse(requested)
	}

	if cfg.Output.Format == "" {
		return format.Default, nil
	}

	return format.Parse(cfg.Output.Format)
}

func OutputDir(cfg config.Config, requested string) string {
	if strings.TrimSpace(requested) != "" {
		return requested
	}

	if cfg.Output.Path != "" {
		return cfg.Output.Path
	}

	return "."
}

func WriteImage(target OutputTarget, data []byte, mediaType string) (string, error) {
	ext, err := imageExtension(mediaType)
	if err != nil {
		return "", err
	}

	return writeMediaFile(target, ext, data)
}

func WriteImages(target OutputTarget, images [][]byte, targetFormat format.Format) ([]string, error) {
	paths := make([]string, 0, len(images))

	for index, data := range images {
		converted, err := format.Convert(data, targetFormat)
		if err != nil {
			return nil, fmt.Errorf("image %d: %w", index+1, err)
		}

		path, err := WriteImage(target, converted, targetFormat.MediaType())
		if err != nil {
			return nil, err
		}

		paths = append(paths, path)
	}

	return paths, nil
}

func PrintPaths(w io.Writer, paths []string) error {
	for _, path := range paths {
		if _, err := fmt.Fprintln(w, path); err != nil {
			return fmt.Errorf("write path: %w", err)
		}
	}

	return nil
}

func writeMediaFile(target OutputTarget, ext string, data []byte) (string, error) {
	title, err := mediaTitle(target.Provider, target.Model, target.Now)
	if err != nil {
		return "", err
	}

	dir := filepath.Join(target.Dir, target.Kind, target.Now.Format("2006-01-02"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create output directory: %w", err)
	}

	tmp, err := os.CreateTemp(dir, fmt.Sprintf(".%s-*.tmp", title))
	if err != nil {
		return "", fmt.Errorf("create output file: %w", err)
	}

	name := tmp.Name()
	defer func() {
		_ = os.Remove(name)
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()

		return "", fmt.Errorf("write output file: %w", err)
	}

	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()

		return "", fmt.Errorf("set output permissions: %w", err)
	}

	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("close output file: %w", err)
	}

	final := filepath.Join(dir, fmt.Sprintf("%s.%s", title, ext))

	if err := os.Rename(name, final); err != nil {
		return "", fmt.Errorf("store output file: %w", err)
	}

	name = ""

	return final, nil
}

func imageExtension(mediaType string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(mediaType))

	for _, candidate := range []format.Format{format.PNG, format.JPEG, format.JXL, format.WebP} {
		if candidate.MediaType() == normalized {
			return candidate.Extension(), nil
		}
	}

	return "", fmt.Errorf("cannot store media type %q", mediaType)
}
