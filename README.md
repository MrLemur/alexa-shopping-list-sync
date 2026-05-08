# Alexa Shopping List Sync

Keeps your Alexa shopping list and Home Assistant in sync. Add something on Alexa, it shows up in HA. Tick it off in HA, it disappears from Alexa. No API keys; it piggybacks on your existing browser session.

- [Features](#features)
- [Requirements](#requirements)
- [Install](#install)
  - [Home Assistant addon](#home-assistant-addon)
  - [Standalone (Docker)](#standalone-docker)
  - [Standalone (Docker Compose)](#standalone-docker-compose)
  - [Build from source](#build-from-source)
- [How it works](#how-it-works)
- [Configuration](#configuration)
- [When cookies expire](#when-cookies-expire)
- [Documentation](#documentation)

## Features

- Bidirectional sync between an Alexa shopping list and any Home Assistant `todo.*` entity.
- No Amazon API key and no Login With Amazon flow. It uses your existing browser session cookies.
- Two ways to load cookies: extract via Chrome DevTools Protocol (CDP), or paste a "Copy as cURL" command from DevTools. Both capture cookies and matching headers (User-Agent, client hints, language) so requests look like the same browser session.
- Web UI with a live status bar, log viewer, cookie import/refresh controls, and manual sync.
- HA addon build with ingress (no extra port to expose) and automatic Supervisor token pickup.
- Standalone Docker image for users who don't run HA OS / Supervised.
- Sends a persistent HA notification when cookies expire so you know to refresh.

## Requirements

- A Home Assistant instance (any installation type for the standalone image; HA OS or Supervised for the addon).
- An Amazon account with an Alexa shopping list, signed in to a browser you control.
- A `todo.*` entity in HA to sync against (e.g. `todo.shopping_list`).

## Install

### Home Assistant addon

Add this repository to your HA addon store:

```
https://github.com/MrLemur/alexa-shopping-list-sync
```

Install **Alexa Shopping List Sync** and start it. The addon picks up your HA URL and Supervisor token automatically, so the Home Assistant connection step is hidden in the web UI. Full setup, including Amazon cookie import, is in [docs/ha-addon.md](docs/ha-addon.md).

### Standalone (Docker)

```bash
docker run -d \
  --name alexa-shopping-list-sync \
  --restart unless-stopped \
  -p 8080:8080 \
  -v $(pwd)/data:/data \
  ghcr.io/mrlemur/alexa-shopping-list-sync
```

Open `http://localhost:8080`. See [docs/standalone.md](docs/standalone.md) for the full setup, including how to point it at HA and how to load Amazon cookies.

### Standalone (Docker Compose)

```yaml
services:
  alexa-shopping-list-sync:
    image: ghcr.io/mrlemur/alexa-shopping-list-sync
    container_name: alexa-shopping-list-sync
    ports:
      - "8080:8080"
    volumes:
      - ./data:/data
    environment:
      LOG_LEVEL: info
    restart: unless-stopped
```

### Build from source

Requires Go 1.21+. The web UI is embedded in the binary, so the resulting executable is self-contained.

```bash
mkdir -p bin
go build -o bin/alexa-shopping-list-sync .
./bin/alexa-shopping-list-sync --port 8080
```

## How it works

The service polls Amazon's shopping list API using session cookies from your browser, then diffs both lists against what it saw last time:

- Item added to Alexa → added to HA
- Item removed from Alexa → marked complete in HA
- Item added to HA → added to Alexa
- Item completed in HA → deleted from Alexa

Polling keeps the cookies alive for a long time. When they do eventually expire, the status bar in the web UI turns red and HA fires a persistent notification so you can re-import them.

## Configuration

The web UI is the primary config surface. Setup is split into four steps:

- Amazon region, defaulting to `https://www.amazon.co.uk`, with common regions in a dropdown and a custom URL option.
- Amazon cookies, imported either via CDP or by pasting a browser "Copy as cURL" command. Both paths also save matching request headers.
- Home Assistant URL and long-lived access token for standalone installs. This step is hidden inside the addon because Supervisor supplies the connection.
- HA todo entity, selected from an auto-populated `todo.*` dropdown with a refresh button.

The **Advanced settings** section controls the refresh interval, log level, and Amazon request headers. Headers are auto-populated by CDP/cURL import but can be edited manually if Amazon starts rejecting the default request shape.

For the standalone build, the listen address, port, config path, and log level can be set via flags or environment variables. See [docs/standalone.md](docs/standalone.md#configuration).

## When cookies expire

Re-run whichever import method you used the first time (CDP extraction or cURL paste). Both are documented in the setup guides linked below.

## Documentation

- [HA addon setup](docs/ha-addon.md): install via the addon store, ingress UI, cookie import.
- [Standalone setup](docs/standalone.md): Docker / Compose / source build, flags and env vars, cookie import.
