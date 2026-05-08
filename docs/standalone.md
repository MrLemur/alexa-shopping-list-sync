# Standalone Setup

- [Prerequisites](#prerequisites)
- [Docker](#docker)
- [Docker Compose](#docker-compose)
- [Build from source](#build-from-source)
- [Configuration](#configuration)
- [Set Amazon region](#set-amazon-region)
- [Connect to Home Assistant](#connect-to-home-assistant)
- [Get your Amazon cookies](#get-your-amazon-cookies)
  - [Which method?](#which-method)
  - [Method A: CDP extraction](#method-a-cdp-extraction)
  - [Method B: Paste cURL](#method-b-paste-curl)
- [Select your todo list](#select-your-todo-list)
- [Advanced settings](#advanced-settings)
- [Start syncing](#start-syncing)
- [When cookies expire](#when-cookies-expire)

## Prerequisites

- Docker, or Go 1.21+ to build from source
- A Home Assistant instance with a long-lived access token
- An Amazon account with an Alexa shopping list

## Docker

```bash
docker run -d \
  --name alexa-shopping-list-sync \
  --restart unless-stopped \
  -p 8080:8080 \
  -v $(pwd)/data:/data \
  ghcr.io/mrlemur/alexa-shopping-list-sync
```

Open `http://localhost:8080`.

## Docker Compose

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

## Build from source

The web UI is embedded in the binary, so the resulting executable is self-contained.

```bash
mkdir -p bin
go build -o bin/alexa-shopping-list-sync .
./bin/alexa-shopping-list-sync --port 8080
```

## Configuration

Process-level options (set via flag or environment variable):

| Flag | Env var | Default | Description |
|------|---------|---------|-------------|
| `--host` | `HOST` | `0.0.0.0` | Listen address |
| `--port` | `PORT` | `8080` | Listen port |
| `--config` | `CONFIG` | `config.json` | Config file path |
| `--log-level` | `LOG_LEVEL` | `info` | Log level (`debug`, `info`, `warn`, `error`) |

Everything else is set in the web UI and persisted to `config.json`: Amazon region, cookies, Amazon request headers, HA URL, HA token, todo entity, refresh interval, and log level.

## Set Amazon region

In **Amazon region**, pick the Amazon site your Alexa account uses, then click **Save region**. Common regions are listed in the dropdown. Choose **Other (enter manually)** if your region is not listed.

The cURL import link updates to match the saved region.

## Connect to Home Assistant

In the web UI, set:

- **HA URL**: e.g. `http://homeassistant.local:8123`, or whatever address your HA is reachable at from the container.
- **HA Token**: a long-lived access token. Generate one from your HA profile page (bottom of the **Security** tab).

Click **Save connection**. You can do this before or after importing cookies; sync only starts once the setup steps are complete.

## Get your Amazon cookies

The service talks to Amazon using your browser session cookies. Two ways to get them into the app:

### Which method?

**Use Method A (CDP)** if the service is running on the same machine as your browser, and you use a Chromium-based browser. Captures cookies *and* matching browser headers automatically.

**Use Method B (Paste cURL)** if the service is on a server or NAS, or if you use Firefox. One paste gets cookies and headers together.

### Method A: CDP extraction

Works with any Chromium-based browser: Chrome, Edge, Brave, Chromium, Arc, Opera, Vivaldi. Not Firefox.

Launch your browser from the command line with remote debugging enabled. The flag is ignored if an instance of that browser is already running.

The examples below add `--user-data-dir` so the debug session uses a separate profile and doesn't collide with your normal browsing window. You'll need to log in to Amazon again inside this profile the first time. Drop that flag if you'd rather use your main profile (close all other windows of that browser first).

Keep `--remote-debugging-port` bound to `localhost`. Anything listening on `0.0.0.0:9222` exposes a full remote-control channel for the browser to your network. Don't do that.

**macOS**

```bash
# Chrome
/Applications/Google\ Chrome.app/Contents/MacOS/Google\ Chrome \
  --remote-debugging-port=9222 --user-data-dir=/tmp/cdp-chrome

# Brave
/Applications/Brave\ Browser.app/Contents/MacOS/Brave\ Browser \
  --remote-debugging-port=9222 --user-data-dir=/tmp/cdp-brave

# Edge
/Applications/Microsoft\ Edge.app/Contents/MacOS/Microsoft\ Edge \
  --remote-debugging-port=9222 --user-data-dir=/tmp/cdp-edge
```

**Windows** (Command Prompt or PowerShell)

```
# Chrome
"C:\Program Files\Google\Chrome\Application\chrome.exe" --remote-debugging-port=9222 --user-data-dir=%TEMP%\cdp-chrome

# Brave
"C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe" --remote-debugging-port=9222 --user-data-dir=%TEMP%\cdp-brave

# Edge
"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe" --remote-debugging-port=9222 --user-data-dir=%TEMP%\cdp-edge
```

**Linux**

```bash
# Chrome
google-chrome --remote-debugging-port=9222 --user-data-dir=/tmp/cdp-chrome

# Brave
brave-browser --remote-debugging-port=9222 --user-data-dir=/tmp/cdp-brave

# Chromium
chromium-browser --remote-debugging-port=9222 --user-data-dir=/tmp/cdp-chromium

# Edge (binary is `microsoft-edge-stable` on Debian/Ubuntu)
microsoft-edge-stable --remote-debugging-port=9222 --user-data-dir=/tmp/cdp-edge
```

Log in to Amazon in that browser window, then open the web UI. In **Amazon cookies → A: CDP (auto)**, enter `http://localhost:9222` in the **CDP URL** field and click **Extract**. The service also pulls the browser's `User-Agent` and `Sec-Ch-Ua-*` client hints over CDP and saves them as Amazon header overrides, so requests go out looking exactly like that browser.

### Method B: Paste cURL

Use this when the service can't reach the browser via CDP (Pi, NAS, VM separate from your desktop), or when you use Firefox. One paste gets cookies *and* matching headers in a single step.

1. Log in to Amazon in any browser, on any machine.
2. Open the Alexa shopping list page from the **B: Paste cURL** tab. Open **DevTools → Network** and refresh.
3. Right-click any request to the Amazon domain → **Copy → Copy as cURL** (Chromium) or **Copy → Copy as cURL (POSIX)** (Firefox).
4. In the web UI, open **Amazon cookies → B: Paste cURL**, paste the command, and click **Import from cURL**.

The service parses cookies and request headers (User-Agent, Accept-Language, Sec-Ch-Ua, etc.) and applies the headers as Amazon overrides. This matters: if the cookies came from Chrome on macOS but the request goes out claiming to be Firefox on Linux, Amazon may flag the session and you'll get 401s.

## Select your todo list

In **Pick HA todo list**, choose the entity to sync with, such as `todo.shopping_list`, then click **Save**. The dropdown is auto-populated when the UI can reach Home Assistant. Use the refresh button (`↻`) if you add a new todo entity while the page is open.

## Advanced settings

Open **Advanced settings** to change:

- **Refresh interval**: how often the service polls Amazon.
- **Log level**: `debug`, `info`, `warn`, or `error`.
- **Amazon request headers**: headers sent with Amazon requests. CDP and cURL import fill these automatically; edit them only when diagnosing Amazon 401 or request-shape issues.

## Start syncing

When all setup steps are complete, the **Sync** and **Shopping list** sections appear. Click **Sync now** for an immediate sync. The service also repeats syncs on the configured refresh interval.

## When cookies expire

Cookies stay alive as long as the service keeps polling. When they do eventually expire, the status bar turns red and HA fires a persistent notification. Re-run whichever extraction method you used the first time and you're sorted.
