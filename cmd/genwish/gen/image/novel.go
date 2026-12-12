package genimage

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wishmatic/genwish/internal/cli"
	"github.com/wishmatic/genwish/internal/novelai"
)

const (
	defaultModel             = "nai-diffusion-5-full"
	defaultSteps             = 20
	defaultSeed              = -1
	defaultCFGScale          = 7.0
	defaultDenoisingStrength = 0.75
)

func NewNovelCommand(deps cli.Deps) *cobra.Command {
	var (
		model             string
		negativePrompt    string
		samplerName       string
		steps             int
		width             int
		height            int
		cfgScale          float64
		seed              int
		initImage         string
		denoisingStrength float64
		noise             float64
		characterPrompts  []string
		characterNegative []string
		outputFormat      string
		out               string
	)

	cmd := &cobra.Command{
		Use:   "novel <prompt...>",
		Short: "Generate an image through NovelAI",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}

			prompt, err := cli.PromptFromArgs(args)
			if err != nil {
				return err
			}

			if strings.TrimSpace(model) == "" {
				return errors.New("novelai: --model must not be empty")
			}

			characters, err := novelCharacters(characterPrompts, characterNegative)
			if err != nil {
				return err
			}

			cfg, err := cli.ResolveConfig(deps)
			if err != nil {
				return err
			}

			client, err := cli.NovelClient(deps)
			if err != nil {
				return err
			}

			imageFormat, err := cli.OutputFormat(cfg, outputFormat)
			if err != nil {
				return err
			}

			initImageData, err := readNovelInitImage(cmd, deps, initImage)
			if err != nil {
				return err
			}

			images, err := client.Generate(
				cmd.Context(),
				novelai.GenerateRequest{
					InitImage: initImageData,

					Model:          model,
					Prompt:         prompt,
					NegativePrompt: negativePrompt,
					Sampler:        samplerName,
					Steps:          steps,

					Width:  width,
					Height: height,
					Scale:  cfgScale,

					Strength: denoisingStrength,
					Noise:    noise,

					Characters: characters,

					Seed: seed,
				},
			)
			if err != nil {
				return fmt.Errorf("novelai: %w", err)
			}

			mediaTarget := cli.NewOutputTarget(cfg, out, "images", "novel", model)

			paths, err := cli.WriteImages(mediaTarget, images, imageFormat)
			if err != nil {
				return fmt.Errorf("novelai: %w", err)
			}

			return cli.PrintPaths(deps.Out, paths)
		},
	}

	cmd.Flags().StringVar(
		&model,
		"model",
		defaultModel,
		"NovelAI model id to generate with",
	)
	cmd.Flags().StringVar(
		&negativePrompt,
		"negative-prompt",
		"",
		"things to avoid in the generated image",
	)
	cmd.Flags().StringVar(&samplerName, "sampler-name", novelai.DefaultSampler, "NovelAI sampler")
	cmd.Flags().IntVar(&steps, "steps", defaultSteps, "number of sampling steps")
	cmd.Flags().IntVar(
		&width,
		"width",
		0,
		"output width (default: 512 or the init image's width)",
	)
	cmd.Flags().IntVar(
		&height,
		"height",
		0,
		"output height (default: 512 or the init image's height)",
	)
	cmd.Flags().Float64Var(&cfgScale, "cfg-scale", defaultCFGScale, "classifier-free guidance scale")
	cmd.Flags().IntVar(&seed, "seed", defaultSeed, "random seed")
	cmd.Flags().StringVar(
		&initImage,
		"init-image",
		"",
		"image to transform instead of generating from scratch: a local path, http(s) URL, or data URI",
	)
	cmd.Flags().Float64Var(
		&denoisingStrength,
		"denoising-strength",
		defaultDenoisingStrength,
		"how much of the init image to change",
	)
	cmd.Flags().Float64Var(&noise, "noise", 0, "extra image noise; only used with an init image")
	cmd.Flags().StringArrayVar(
		&characterPrompts,
		"character-prompt",
		nil,
		"tags for one character, separate from the prompt; repeatable",
	)
	cmd.Flags().StringArrayVar(
		&characterNegative,
		"character-negative-prompt",
		nil,
		"undesired tags for the character at the same position as --character-prompt; repeatable",
	)
	cmd.Flags().StringVar(
		&outputFormat,
		"format",
		"",
		"output format: png, jpeg, jxl, or webp",
	)
	cli.SetConfigDefault(cmd, "format", "output.format")
	cmd.Flags().StringVar(
		&out,
		"out",
		"",
		"base directory for generated images",
	)
	cli.SetConfigDefault(cmd, "out", "output.path")

	return cmd
}

// novelCharacters pairs each character prompt with the negative prompt at the same position.
// Negative prompts may be omitted, but not outnumber the character prompts.
func novelCharacters(prompts, negativePrompts []string) ([]novelai.CharacterPrompt, error) {
	if len(negativePrompts) > len(prompts) {
		return nil, fmt.Errorf(
			"novelai: %d --character-negative-prompt values for %d --character-prompt values",
			len(negativePrompts),
			len(prompts),
		)
	}

	characters := make([]novelai.CharacterPrompt, 0, len(prompts))

	for index, prompt := range prompts {
		if strings.TrimSpace(prompt) == "" {
			return nil, fmt.Errorf("novelai: --character-prompt %d must not be empty", index+1)
		}

		character := novelai.CharacterPrompt{Prompt: prompt}
		if index < len(negativePrompts) {
			character.NegativePrompt = negativePrompts[index]
		}

		characters = append(characters, character)
	}

	return characters, nil
}

func readNovelInitImage(cmd *cobra.Command, deps cli.Deps, address string) ([]byte, error) {
	if address == "" {
		return nil, nil
	}

	data, err := cli.ReadImage(cmd.Context(), cli.ImageResolver(deps), address)
	if err != nil {
		return nil, fmt.Errorf("novelai: read init image: %w", err)
	}

	return data, nil
}
