# Configuration

`genwish` reads a YAML config file. Credentials come from `genwish auth login`.

## Config file

The default path is `~/.config/genwish/config.yaml`. Any command creates an empty file there if it is
missing. Pass `--config-file <path>` to read a different file; that file must exist. A complete
example lives in [example/config.yaml](../example/config.yaml).

- The empty file is valid; omitted keys keep their built-in defaults.
- A missing `--config-file` path is an error.
- Malformed YAML and unknown keys are errors.

Command flags override the file, which overrides the built-in defaults.

```yaml
proxy: "" # optional HTTP proxy URL

output:
  format: webp # png, jpeg, jxl, or webp
  path: ~/.config/genwish/out

neo:
  url: http://127.0.0.1:7860
  models_file: ~/.config/genwish/models.yaml

booru:
  rate_limit:
    rps: 1.0
    burst: 1
    timeout: 20 # seconds
```

- `proxy` (string, default empty): HTTP proxy URL for NanoGPT, NovelAI, and Danbooru API requests.
  When set, `genwish auth login` is disabled, stored credentials are not read, and provider clients
  send requests through this proxy. Transport failures name the proxy and its error. Proxy
  authentication is passed in the URL (`http://user:password@host:port`); percent-encode reserved
  characters in the username or password, and the password is redacted from errors. HTTPS proxies
  that need to add headers must terminate TLS and be trusted by the system certificate store or
  `SSL_CERT_FILE`.
- `output.format` (string, default `webp`): `png`, `jpeg`, `jxl`, or `webp`.
- `output.path` (string, default `~/.config/genwish/out`): base directory for generated and edited media.
- `neo.url` (string, default `http://127.0.0.1:7860`): Forge Neo API base URL.
- `neo.models_file` (string, default `~/.config/genwish/models.yaml`): YAML model registry for
  `models list neo` and `models get neo`. The format is described in [neo.md](neo.md).
- `booru.rate_limit.rps` (float, default `1`): Danbooru requests per second.
- `booru.rate_limit.burst` (integer, default `1`): Danbooru burst size.
- `booru.rate_limit.timeout` (integer, default `20`): Danbooru request timeout in seconds.

A leading `~` in `output.path` or `neo.models_file` is expanded.

Every image is converted to `output.format` when the provider returns a different type.

The tag page limit is fixed at 100 and the largest tag offset at 1000.

## Output layout

Every image and video is written under the configured base directory:

```text
<output.path>/images/<YYYY-MM-DD>/<YYYY-MM-DDTHH-MM-SS>-<provider>-<model>-<random>.<ext>
<output.path>/videos/<YYYY-MM-DD>/<YYYY-MM-DDTHH-MM-SS>-<provider>-<model>-<random>.<ext>
```

`--out <path>` replaces `output.path` for that command. Generated media uses the provider and
model; edits use `edit` and the command name. The timestamp comes first, the model uses its registry
id when it has one (otherwise the checkpoint or model string), and both are kebab-cased with any
checkpoint extension removed. The date and timestamp use the OS local timezone, and the random suffix
is five lowercase letters or digits. Commands print each written path.

## Credentials

```sh
genwish auth login nano
genwish auth login novel
genwish auth login danbooru
```

- `nano` and `novel` prompt for one API key.
- `danbooru` prompts for the login first, then the API key.
- `genwish auth logout <provider>` deletes the stored credential.
- `genwish auth status` lists each provider, whether it has a stored credential, and the Danbooru
  login when there is one. With `proxy` configured, it reports `proxy` for each provider without
  reading stored credentials.
- Logging in when a credential is already stored warns first, then replaces it.
- Danbooru also answers anonymous requests.

Credentials are stored in the OS keyring when it is available, otherwise in `pass` when it is
installed and its store exists, and otherwise in a user-only file. `genwish auth login` warns
before prompting when the file fallback will be used.

- Keyring service: `genwish`.
- Keyring users: `nanogpt-api-key`, `novelai-api-key`, `danbooru`.
- `pass` entries: `genwish/nanogpt-api-key`, `genwish/novelai-api-key`, and `genwish/danbooru`,
  under `PASSWORD_STORE_DIR` or `~/.password-store`.
- File fallback, under `os.UserConfigDir()/genwish/`:
  `nanogpt_api_key`, `novelai_api_key`, `danbooru`.

The Danbooru entry stores the login and API key together. Login writes to the first backend that
accepts the credential and removes lower-priority copies; logout clears every backend.

The Danbooru user agent is fixed at `genwish/0.1.0`.
