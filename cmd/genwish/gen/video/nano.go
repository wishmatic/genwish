package genvideo

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wishmatic/genwish/internal/cli"
	"github.com/wishmatic/genwish/internal/nanogpt"
)

const defaultVideoModel = "alibaba/wan-3.0/text-to-video"

func NewNanoCommand(deps cli.Deps) *cobra.Command {
	var (
		model          string
		image          string
		negativePrompt string
		duration       string
		aspectRatio    string
		resolution     string
		mode           string
		videoURL       string
		out            string
	)

	cmd := &cobra.Command{
		Use:   "nano <prompt...>",
		Short: "Generate a video through NanoGPT",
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
				model = defaultVideoModel
			}

			cfg, err := cli.ResolveConfig(deps)
			if err != nil {
				return err
			}

			req := nanogpt.VideoRequest{
				Model:          model,
				Prompt:         prompt,
				NegativePrompt: negativePrompt,
				Duration:       duration,
				AspectRatio:    aspectRatio,
				Resolution:     resolution,
				Mode:           mode,
				Seed:           cli.OptionalInt(cmd, "seed"),
				GenerateAudio:  cli.OptionalBool(cmd, "generate-audio"),
				VideoURL:       videoURL,
			}

			if image != "" {
				resolver := cli.ImageResolver(deps)

				imageDataURL, err := cli.ImageDataURL(cmd.Context(), resolver, image)
				if err != nil {
					return fmt.Errorf("gen video: %w", err)
				}

				req.ImageDataURL = imageDataURL

				if req.Mode == "" {
					req.Mode = nanogpt.ModeImageToVideo
				}
			}

			client, err := cli.NanoClient(deps)
			if err != nil {
				return err
			}

			video, err := client.GenerateVideo(cmd.Context(), req)
			if err != nil {
				return fmt.Errorf("gen video: %w", err)
			}

			data, mediaType, err := cli.DownloadAsset(cmd.Context(), video.URL, "video/mp4")
			if err != nil {
				return fmt.Errorf("gen video: %w", err)
			}

			mediaTarget, err := cli.NewOutputTarget(cfg, out, "videos", "nano", model)
			if err != nil {
				return fmt.Errorf("gen video: %w", err)
			}

			path, err := cli.WriteAsset(mediaTarget, data, mediaType)
			if err != nil {
				return fmt.Errorf("gen video: %w", err)
			}

			fmt.Fprintln(deps.Out, path)
			fmt.Fprintf(deps.Out, "Cost: %s\n", cli.FormatUSD(video.CostUSD))

			return nil
		},
	}

	cmd.Flags().StringVar(&model, "model", defaultVideoModel, "video model id")
	cmd.Flags().StringVar(
		&image,
		"image",
		"",
		"image to animate: a local path, http(s) URL, or data URI",
	)
	cmd.Flags().StringVar(&negativePrompt, "negative-prompt", "", "content to suppress")
	cmd.Flags().StringVar(&duration, "duration", "10", "length in seconds")
	cmd.Flags().StringVar(&aspectRatio, "aspect-ratio", "", "16:9, 9:16, 1:1, 4:3, or 3:4")
	cmd.Flags().StringVar(&resolution, "resolution", "480p", "480p, 720p, 1080p, 2k, or 4k")
	cmd.Flags().StringVar(
		&mode,
		"mode",
		"",
		"text-to-video, image-to-video, reference-to-video, or video-edit",
	)
	cmd.Flags().Int("seed", 0, "seed for the providers that honour one")
	cmd.Flags().Bool("generate-audio", false, "add AI audio on the models that support it")
	cmd.Flags().StringVar(&videoURL, "video-url", "", "source video to extend, edit, or upscale")
	cmd.Flags().StringVar(
		&out,
		"out",
		"",
		"base directory for the generated video",
	)
	cli.SetConfigDefault(cmd, "out", "output.path")

	return cmd
}
