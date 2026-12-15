# NovelAI

`genwish` uses NovelAI for image generation and Anlas balance reporting.

## Authentication

Store a key once:

```sh
genwish auth login novel
```

When `proxy` is configured in the config file, login is disabled and stored credentials are not read.
`genwish auth logout novel` deletes the stored key.

Calls spend Anlas on the account the key belongs to.

## Generate an image

```sh
genwish gen image novel "a cat" --out ./media
genwish gen image novel "a cat" --init-image ./photo.png --out ./media
```

Defaults:

- Model: `nai-diffusion-5-full`.
- Steps: `20`.
- CFG scale: `7`.
- Sampler: `k_euler_ancestral`.
- Seed: `-1` (random).
- Denoising strength: `0.75`.
- Format: `output.format` (`webp`).

Flags:

- `--model` (`nai-diffusion-5-full`): NovelAI model id; must not be empty.
- `--negative-prompt` (provider default): things to avoid.
- `--character-prompt` (empty): tags for one character, separate from the base prompt; repeatable.
- `--character-negative-prompt` (empty): things to avoid for the character at the same position as the
  matching `--character-prompt`; repeatable.
- `--sampler-name` (`k_euler_ancestral`): NovelAI sampler.
- `--steps` (`20`): sampling steps.
- `--width` / `--height` (`0`): output size; 0 uses 512 or the init image's size.
- `--cfg-scale` (`7`): classifier-free guidance scale.
- `--seed` (`-1`): random seed; -1 is random.
- `--init-image` (empty): image to transform; a local path, an http(s) URL, or a data URI.
- `--denoising-strength` (`0.75`): how much of the init image to change.
- `--noise` (`0`): extra image noise; only used with an init image.
- `--format` (`output.format`, default `webp`): `png`, `jpeg`, `jxl`, or `webp`.
- `--out` (`output.path`): base output directory.

Images are written under `<out>/images/<date>/<uuid>.<ext>`.

`--character-prompt` fills NovelAI's multi-character prompting fields. The base prompt describes the
scene, and each character prompt describes one character, for example:

```sh
genwish gen image novel "2girls, indoors, sunset" \
  --character-prompt "girl, red hair, blue dress" \
  --character-prompt "girl, blonde hair, school uniform" \
  --character-negative-prompt "hat" \
  --out ./media
```

Character prompts are placed in the order given. Negative prompts pair with character prompts by
position; leave them out to give a character no undesired tags. V5 accepts up to 22 characters.

## Models

The model list is fixed:

```sh
genwish models list novel
genwish models list novel --query 4-5 --limit 5
genwish models get novel nai-diffusion-5-full
```

The list covers the V5, V4.5, V4, V3, and Furry V3 image families. `--query` filters ids and
`--limit` caps the output. `get` prints the id and kind of one model.

## Balance and Anlas

```sh
genwish balance novel
```

Prints `Anlas: N`, and the tier (`paper`, `tablet`, `scroll`, or `opus`) when NovelAI reports one.

The balance comes from `GET https://image.novelai.net/user/data` with the API key as a Bearer
token. The Anlas total is read from `subscription.trainingStepsLeft`, either as an object with
`fixedTrainingStepsLeft` plus `purchasedTrainingSteps`, or as a plain integer on older responses.
The tier is NovelAI's numeric level: 0 Paper, 1 Tablet, 2 Scroll, 3 Opus.
