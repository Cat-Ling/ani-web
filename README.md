# ani-web

`ani-web` is a single-binary Go web application for browsing, searching, and streaming anime directly in your browser. It embeds a web UI (`hls.js` video playback with proxied streams and WebVTT subtitles), integrates Miruro and built-in streaming extensions (plus optional plugin providers), syncs watchlists via AniList GraphQL and OAuth2, supports AniSkip v2 intro/outro skip times, tracks airing schedules, and syncs a local `anime-offline-database` index.

## Requirements

- Go 1.25+ (`CGO_ENABLED=0`) to build from source, or use Docker / prebuilt release binaries.

## Build and Run

```sh
cp .env.example .env
make
make test
./ani-web
```

`ani-web` loads `.env` automatically if present and listens on `http://localhost:8089` by default (matching `http://localhost:8089/callback` for AniList OAuth).

## Docker

Prebuilt multi-arch images are published to GitHub Container Registry:

```sh
docker compose up -d
```

To build locally from source instead:

```sh
docker compose -f docker-compose.build.yml up -d --build
```

## Configuration

Run `./ani-web --help` for CLI options:

- `-l, --listen=ADDR`: HTTP listen address (default `localhost:8089`)
- `-m, --mode=MODE`: audio preference (`sub` or `dub`, default `sub`)
- `-Q, --quality=QUAL`: preferred quality (`best`, `worst`, `1080p`, `720p`, default `best`)
- `--frontend-dir=DIR`: serve an external static frontend directory instead of the embedded UI
- `--nsfw`: include adult (`18+`) titles in search, browse, and schedule
- `--open` / `--no-open`: open browser on startup (default `--no-open`)
- `-q, --quiet` / `-v, --verbose`: log verbosity

Common `.env` / environment variables:

- `ANI_WEB_LISTEN`, `ANI_WEB_NSFW`, `ANI_WEB_FRONTEND_DIR`
- `ANILIST_CLIENT_ID`, `ANILIST_CLIENT_SECRET`, `ANILIST_REDIRECT_URI`
- `ANI_WEB_BEHIND_CLOUDFLARE`, `ANI_WEB_TRUSTED_PROXIES`, `ANI_WEB_POW`, `ANI_WEB_POW_DIFFICULTY`
- `ANI_WEB_OFFLINEDB_ENABLED`, `ANI_WEB_OFFLINEDB_PATH`, `ANI_WEB_OFFLINEDB_URL`

## License

GNU General Public License v3.0 or later. See [COPYING](COPYING) and [LICENSE](LICENSE).
