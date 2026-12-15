# ani-web

`ani-web` is a single-binary Go web application for browsing, searching, and streaming anime, with an embedded UI, Miruro catalog/playback, built-in streaming extensions, AniList GraphQL + OAuth2 sync, AniSkip v2 skip times, and offline anime-offline-database lookup.

## Requirements

- Go 1.25+ (`CGO_ENABLED=0`)
- Optional: `mpv` or `vlc` in `PATH` for external player handoff

## Build and Run

```sh
cp .env.example .env
make
make test
./ani-web
```

`ani-web` reads `.env` automatically and listens on `http://localhost:8089` by default (matching `http://localhost:8089/callback` for AniList OAuth).

## Docker

Prebuilt multi-arch images are published to GitHub Container Registry:

```sh
docker compose up -d
```

To build locally from source instead:

```sh
docker compose -f docker-compose.build.yml up -d --build
```

## License

GNU General Public License v3.0 or later. See [COPYING](COPYING) and [LICENSE](LICENSE).
