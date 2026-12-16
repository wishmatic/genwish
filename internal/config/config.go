package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/wishmatic/genwish/internal/utils"
	"github.com/wishmatic/genwish/internal/yamlutil"
)

const (
	defaultConfigDir     = "genwish"
	defaultConfigFile    = "config.yaml"
	defaultOutputSubdir  = "out"
	defaultNeoURL        = "http://127.0.0.1:7860"
	defaultNeoModelsFile = "models.yaml"
)

type Config struct {
	Output  OutputConfig
	Neo     NeoConfig
	Booru   BooruConfig
	NovelAI NovelAIConfig `yaml:"novelai"`
	Proxy   string        `yaml:"proxy"`
}

type NovelAIConfig struct {
	RateLimit RateLimitConfig `yaml:"rate_limit"`
	Backoff   BackoffConfig   `yaml:"backoff"`
}

type BackoffConfig struct {
	Enabled    bool    `yaml:"enabled"`
	Initial    int     `yaml:"initial"`
	Max        int     `yaml:"max"`
	Multiplier float64 `yaml:"multiplier"`
	MaxRetries int     `yaml:"max_retries"`
	Jitter     float64 `yaml:"jitter"`
}

type OutputConfig struct {
	Format string `yaml:"format"`
	Path   string `yaml:"path"`
}

type NeoConfig struct {
	URL        string `yaml:"url"`
	ModelsFile string `yaml:"models_file"`
}

type BooruConfig struct {
	RateLimit RateLimitConfig `yaml:"rate_limit"`
}

type RateLimitConfig struct {
	RPS     float64 `yaml:"rps"`
	Burst   int     `yaml:"burst"`
	Timeout int     `yaml:"timeout"`
}

func Defaults() Config {
	return Config{
		Output: OutputConfig{
			Format: "webp",
			Path:   defaultOutputPath(),
		},
		Neo: NeoConfig{
			URL:        defaultNeoURL,
			ModelsFile: DefaultNeoModelsFile(),
		},
		Booru: BooruConfig{
			RateLimit: RateLimitConfig{RPS: 1, Burst: 1, Timeout: 20},
		},
		NovelAI: NovelAIConfig{
			RateLimit: RateLimitConfig{RPS: 0.33, Burst: 1, Timeout: 180},
			Backoff: BackoffConfig{
				Enabled:    true,
				Initial:    2,
				Max:        120,
				Multiplier: 2,
				MaxRetries: 8,
				Jitter:     0.2,
			},
		},
	}
}

func defaultDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}

	return filepath.Join(dir, defaultConfigDir)
}

func defaultOutputPath() string {
	dir := defaultDir()
	if dir == "" {
		return ""
	}

	return filepath.Join(dir, defaultOutputSubdir)
}

func DefaultPath() string {
	dir := defaultDir()
	if dir == "" {
		return ""
	}

	return filepath.Join(dir, defaultConfigFile)
}

func EnsureDefaultFile() error {
	path := DefaultPath()
	if path == "" {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("create config file %s: %w", path, err)
	}

	return file.Close()
}

func DefaultNeoModelsFile() string {
	dir := defaultDir()
	if dir == "" {
		return ""
	}

	return filepath.Join(dir, defaultNeoModelsFile)
}

func Load(path string) (Config, error) {
	cfg := Defaults()

	file := strings.TrimSpace(path)
	explicit := file != ""

	if !explicit {
		file = DefaultPath()
		if file == "" {
			return cfg.finish()
		}
	}

	data, err := os.ReadFile(file)
	if err != nil {
		if !explicit && errors.Is(err, os.ErrNotExist) {
			return cfg.finish()
		}

		return Config{}, fmt.Errorf("config file %s: %w", file, err)
	}

	if err := yamlutil.Decode(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("config file %s: %w", file, err)
	}

	return cfg.finish()
}

func (c Config) finish() (Config, error) {
	if err := c.normalize(); err != nil {
		return Config{}, err
	}

	if err := c.Validate(); err != nil {
		return Config{}, err
	}

	return c, nil
}

func (c *Config) normalize() error {
	if strings.TrimSpace(c.Output.Format) == "" {
		c.Output.Format = "webp"
	}

	if strings.TrimSpace(c.Output.Path) == "" {
		c.Output.Path = defaultOutputPath()
	}

	outputPath, err := expandHome(c.Output.Path)
	if err != nil {
		return err
	}
	c.Output.Path = outputPath

	if strings.TrimSpace(c.Neo.URL) == "" {
		c.Neo.URL = defaultNeoURL
	}

	c.Proxy = strings.TrimSpace(c.Proxy)

	if strings.TrimSpace(c.Neo.ModelsFile) != "" {
		modelsFile, err := expandHome(c.Neo.ModelsFile)
		if err != nil {
			return err
		}
		c.Neo.ModelsFile = modelsFile
	}

	return nil
}

func (c Config) Validate() error {
	if c.Proxy != "" {
		if _, err := utils.ParseProxyURL(c.Proxy); err != nil {
			return err
		}
	}

	if c.Booru.RateLimit.RPS <= 0 {
		return fmt.Errorf(
			"booru.rate_limit.rps must be greater than 0, got %v",
			c.Booru.RateLimit.RPS,
		)
	}

	if c.Booru.RateLimit.Burst < 1 {
		return fmt.Errorf(
			"booru.rate_limit.burst must be at least 1, got %d",
			c.Booru.RateLimit.Burst,
		)
	}

	if c.Booru.RateLimit.Timeout < 1 {
		return fmt.Errorf(
			"booru.rate_limit.timeout must be at least 1, got %d",
			c.Booru.RateLimit.Timeout,
		)
	}

	if c.NovelAI != (NovelAIConfig{}) {
		if err := validateNovelAI(c.NovelAI); err != nil {
			return err
		}
	}

	return nil
}

func validateNovelAI(n NovelAIConfig) error {
	if n.RateLimit.RPS <= 0 {
		return fmt.Errorf(
			"novelai.rate_limit.rps must be greater than 0, got %v",
			n.RateLimit.RPS,
		)
	}

	if n.RateLimit.Burst < 1 {
		return fmt.Errorf(
			"novelai.rate_limit.burst must be at least 1, got %d",
			n.RateLimit.Burst,
		)
	}

	if n.RateLimit.Timeout < 1 {
		return fmt.Errorf(
			"novelai.rate_limit.timeout must be at least 1, got %d",
			n.RateLimit.Timeout,
		)
	}

	return validateBackoff(n.Backoff)
}

func validateBackoff(b BackoffConfig) error {
	if !b.Enabled {
		return nil
	}

	if b.Initial < 1 {
		return fmt.Errorf("novelai.backoff.initial must be at least 1, got %d", b.Initial)
	}

	if b.Max < b.Initial {
		return fmt.Errorf(
			"novelai.backoff.max must be at least initial (%d), got %d",
			b.Initial,
			b.Max,
		)
	}

	if b.Multiplier < 1 {
		return fmt.Errorf(
			"novelai.backoff.multiplier must be at least 1, got %v",
			b.Multiplier,
		)
	}

	if b.MaxRetries < 0 {
		return fmt.Errorf(
			"novelai.backoff.max_retries must not be negative, got %d",
			b.MaxRetries,
		)
	}

	if b.Jitter < 0 || b.Jitter > 1 {
		return fmt.Errorf(
			"novelai.backoff.jitter must be between 0 and 1, got %v",
			b.Jitter,
		)
	}

	return nil
}

func expandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") &&
		!strings.HasPrefix(path, fmt.Sprintf("~%s", string(os.PathSeparator))) {
		return path, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("expand %q: %w", path, err)
	}

	return filepath.Join(home, path[1:]), nil
}
