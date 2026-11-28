# Documentation

`genwish` is a CLI for image, video, and name generation, with three providers and a Danbooru
tag utility.

## Command tree

```text
genwish
  auth
    login <provider>
    logout <provider>
    status
  edit
    trim <image>
    square <image>
    circle <image>
    convert <image>
    bgkill <image>
  gen | generate
    image
      nano <prompt...>
      neo <prompt...>
      novel <prompt...>
    name
    video
      nano <prompt...>
  balance <provider>
  models
    list <provider> [image|video]
    get <provider> <id> [image|video]
  util
    booru <search...>
    completion <shell>
  version
```

Provider names are case-insensitive. `nano` also accepts `nano-gpt`, `nanogpt`, and `nano gpt`.
`novel` also accepts `novel-ai`, `novel ai`, and `novelai`.

## Version

`genwish version` prints the version that `go install module@version` embedded. A source build
embeds the latest tag with:

```sh
go build -ldflags \
  "-X github.com/wishmatic/genwish/internal/version.Version=$(git describe --tags --abbrev=0)" \
  ./cmd/genwish
```

## Where to look

- [configuration.md](configuration.md): the YAML config file.
- [nano.md](nano.md): NanoGPT image and video generation.
- [neo.md](neo.md): Forge Neo generation, editing, and model listing.
- [novel.md](novel.md): NovelAI generation, balance, and Anlas.
- [booru.md](booru.md): tag search semantics.
- [name.md](name.md): local name generation.
