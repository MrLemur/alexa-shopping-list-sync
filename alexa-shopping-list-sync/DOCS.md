# Alexa Shopping List Sync

## Setup

1. Install and start the addon.
2. Open the Web UI from the addon page or Home Assistant sidebar.
3. Pick your Amazon region and click **Save region**.
4. Import Amazon cookies in **Amazon cookies** using either **A: CDP (auto)** or **B: Paste cURL**.
5. Pick the Home Assistant todo entity to sync, then click **Save**.
6. Click **Sync now**, or wait for the configured refresh interval.

The addon runs under Supervisor, so the Home Assistant URL and token are supplied automatically. The standalone Home Assistant connection step is hidden in the addon.

## Cookie Import

Use **A: CDP (auto)** when Home Assistant can reach a Chromium browser running with `--remote-debugging-port=9222`.

Use **B: Paste cURL** when Home Assistant is on another machine, or when you use Firefox. Open the Alexa shopping list page from the UI, open DevTools, refresh the page, copy any Amazon request as cURL, and paste it into the UI.

Both methods import cookies and matching browser request headers. This matters because Amazon can reject requests when the browser headers do not match the session that issued the cookies.

## Advanced Settings

- **Refresh interval** controls how often the service polls Amazon.
- **Log level** can be set to `debug`, `info`, `warn`, or `error`.
- **Amazon request headers** are populated by cookie import and should usually be left alone.

## When Cookies Expire

The status bar turns red and Home Assistant receives a persistent notification. Re-run the same cookie import method to refresh the session.

Full documentation: <https://github.com/MrLemur/alexa-shopping-list-sync>
