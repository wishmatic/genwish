package novelai

import "fmt"

const (
	DefaultSampler = "k_euler_ancestral"

	dimensionMultiple = 64
	minPixels         = dimensionMultiple * dimensionMultiple
	maxPixels         = 3047424
)

const defaultNegativePrompt = "lowres, artistic error, film grain, scan artifacts, " +
	"worst quality, bad quality, jpeg artifacts, very displeasing, chromatic aberration, " +
	"dithering, halftone, screentone, multiple views, logo, too many watermarks, " +
	"negative space, blank page, multiple views, character sheet, reference sheet, " +
	"turnaround, front and back, back view, from behind, multiple angles, split screen, " +
	"dual view, text"

type paramsInput struct {
	Prompt         string
	NegativePrompt string
	Sampler        string
	Steps          int
	Width          int
	Height         int
	Scale          float64
	Seed           uint32
	Characters     []CharacterPrompt
}

func baseParams(in paramsInput) map[string]any {
	sampler := in.Sampler
	if sampler == "" {
		sampler = DefaultSampler
	}

	negativePrompt := in.NegativePrompt
	if negativePrompt == "" {
		negativePrompt = defaultNegativePrompt
	}

	characterPrompts, characterCaptions, characterNegativeCaptions := characterParams(in.Characters)

	return map[string]any{
		"params_version":                        3,
		"sampler":                               sampler,
		"seed":                                  in.Seed,
		"n_samples":                             1,
		"noise_schedule":                        "karras",
		"image_format":                          "png",
		"ucPreset":                              0,
		"qualityToggle":                         true,
		"autoSmea":                              false,
		"dynamic_thresholding":                  false,
		"controlnet_strength":                   1,
		"legacy":                                false,
		"add_original_image":                    true,
		"cfg_rescale":                           0,
		"legacy_v3_extend":                      false,
		"skip_cfg_above_sigma":                  nil,
		"use_coords":                            false,
		"legacy_uc":                             false,
		"normalize_reference_strength_multiple": true,
		"inpaintImg2ImgStrength":                1,
		"deliberate_euler_ancestral_bug":        false,
		"prefer_brownian":                       true,
		"characterPrompts":                      characterPrompts,
		"width":                                 in.Width,
		"height":                                in.Height,
		"scale":                                 in.Scale,
		"steps":                                 in.Steps,
		"negative_prompt":                       negativePrompt,
		"v4_prompt": map[string]any{
			"caption": map[string]any{
				"base_caption":  in.Prompt,
				"char_captions": characterCaptions,
			},
			"use_coords": false,
			"use_order":  true,
		},
		"v4_negative_prompt": map[string]any{
			"caption": map[string]any{
				"base_caption":  negativePrompt,
				"char_captions": characterNegativeCaptions,
			},
			"legacy_uc": false,
		},
	}
}

// characterParams turns the character prompts into the three arrays NovelAI reads: the editable
// character prompts and the character captions of the positive and negative prompts. NovelAI picks
// the positions on its own, so every character sits at the center with coordinates off.
func characterParams(characters []CharacterPrompt) ([]any, []any, []any) {
	prompts := make([]any, 0, len(characters))
	captions := make([]any, 0, len(characters))
	negativeCaptions := make([]any, 0, len(characters))

	for _, character := range characters {
		center := map[string]any{"x": 0.5, "y": 0.5}

		prompts = append(prompts, map[string]any{
			"prompt":  character.Prompt,
			"uc":      character.NegativePrompt,
			"center":  center,
			"enabled": true,
		})
		captions = append(captions, map[string]any{
			"char_caption": character.Prompt,
			"centers":      []any{center},
		})
		negativeCaptions = append(negativeCaptions, map[string]any{
			"char_caption": character.NegativePrompt,
			"centers":      []any{center},
		})
	}

	return prompts, captions, negativeCaptions
}

func normalizeDimensions(width, height int) (int, int, error) {
	width = roundUpToMultiple(width)
	height = roundUpToMultiple(height)

	total := width * height
	if total < minPixels || total > maxPixels {
		return 0, 0, fmt.Errorf(
			"novelai: dimensions %dx%d (%d px) are outside the allowed %d to %d px range",
			width,
			height,
			total,
			minPixels,
			maxPixels,
		)
	}

	return width, height, nil
}

func roundUpToMultiple(value int) int {
	if value <= 0 {
		return 0
	}

	return ((value + dimensionMultiple - 1) / dimensionMultiple) * dimensionMultiple
}
