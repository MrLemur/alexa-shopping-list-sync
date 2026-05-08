# HA Addon Setup

- [Prerequisites](#prerequisites)
- [Install](#install)
- [Open the web UI](#open-the-web-ui)
- [Set Amazon region](#set-amazon-region)
- [Get your Amazon cookies](#get-your-amazon-cookies)
  - [Which method?](#which-method)
  - [Method A: CDP extraction](#method-a-cdp-extraction)
  - [Method B: Paste cURL](#method-b-paste-curl)
- [Select your todo list](#select-your-todo-list)
- [Advanced settings](#advanced-settings)
- [Start syncing](#start-syncing)
- [When cookies expire](#when-cookies-expire)

## Prerequisites

- Home Assistant OS or Supervised
- An Amazon account with an Alexa shopping list
- A Home Assistant todo entity to sync with

## Install

1. Go to **Settings → Addons → Addon Store**
2. Click the menu (⋮) → **Repositories**
3. Add `https://github.com/MrLemur/alexa-shopping-list-sync`
4. Find **Alexa Shopping List Sync**, click **Install**, then **Start**

## Open the web UI

Click **Open Web UI** on the addon page, or use the HA sidebar shortcut.

## Set Amazon region

In **Amazon region**, pick the Amazon site your Alexa account uses, then click **Save region**. Common regions are listed in the dropdown. Choose **Other (enter manually)** if your region is not listed.

The cURL import link updates to match the saved region.

## Get your Amazon cookies

The addon talks to Amazon using the session cookies your browser already holds when you're logged in. You just need to get them out of the browser and into the addon.

### Which method?

**Use Method A (CDP)** if Home Assistant is running on the same machine as your browser, and you use Chrome, Edge, Brave, or another Chromium-based browser. The addon captures cookies *and* matching browser headers automatically.

**Use Method B (Paste cURL)** if HA is on a different machine (Raspberry Pi, NAS, VM), or if you use Firefox. One paste gets cookies and headers together.

### Method A: CDP extraction

Works with any Chromium-based browser: Chrome, Edge, Brave, Chromium, Arc, Opera, Vivaldi. Not Firefox.

You need to launch your browser from the command line with remote debugging enabled. Just opening it normally won't work; the flag is ignored if an instance of that browser is already running.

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

Log in to Amazon in that browser window if you aren't already. Then in the addon web UI, open **Amazon cookies → A: CDP (auto)**, enter `http://localhost:9222` in the **CDP URL** field, and click **Extract**. The addon also pulls the browser's `User-Agent` and `Sec-Ch-Ua-*` client hints over CDP and saves them as Amazon header overrides, so requests go out looking exactly like that browser.

### Method B: Paste cURL

Use this if the addon can't reach the browser via CDP (HA on a Pi, NAS, or VM separate from your desktop). One paste gets cookies *and* matching headers in a single step.

1. Log in to Amazon in any browser, on any machine.
2. Open the Alexa shopping list page from the **B: Paste cURL** tab. Open **DevTools → Network** and refresh the page.
3. Right-click any request to the Amazon domain → **Copy → Copy as cURL** (Chromium browsers) or **Copy → Copy as cURL (POSIX)** (Firefox).
4. In the addon UI, open **Amazon cookies → B: Paste cURL**, paste the command, and click **Import from cURL**.

The addon parses the cookies and the request headers (User-Agent, Accept-Language, Sec-Ch-Ua, etc.) and applies them as Amazon header overrides. This matters: if the cookies came from Chrome on macOS but the request goes out claiming to be Firefox on Linux, Amazon may flag the session and you'll get 401s.

## Select your todo list

The addon hides the **Home Assistant connection** step because Supervisor supplies the HA URL and token.

In **Pick HA todo list**, choose the entity to sync with, such as `todo.shopping_list`, then click **Save**. The dropdown is auto-populated when the UI can reach Home Assistant. Use the refresh button (`↻`) if you add a new todo entity while the page is open.

## Advanced settings

Open **Advanced settings** to change:

- **Refresh interval**: how often the service polls Amazon.
- **Log level**: `debug`, `info`, `warn`, or `error`. The addon Configuration tab also exposes this setting.
- **Amazon request headers**: headers sent with Amazon requests. CDP and cURL import fill these automatically; edit them only when diagnosing Amazon 401 or request-shape issues.

## Start syncing

When the visible setup steps are complete, the **Sync** and **Shopping list** sections appear. Click **Sync now** for an immediate sync. The service also repeats syncs on the configured refresh interval.

## When cookies expire

Regular polling keeps cookies alive for a long time, but they do eventually expire. When that happens the status bar turns red and HA sends a persistent notification. Re-run whichever method you used the first time and you're back in business.
