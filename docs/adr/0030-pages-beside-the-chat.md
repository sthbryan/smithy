# 0030 · Pages beside the chat: a sandboxed frame

- Status: accepted
- Date: 2026-12-31

## Context and Problem Statement

Agents make web pages, and people want to see and use them next to the conversation (TK-188). Such a page is code an
agent or a package wrote. The window it would run in holds the daemon's token, and in the desktop app also Tauri's
commands. A page on `localhost` is even the same site as the web app on `localhost`.

## Decision Outcome

**A page of this machine opens in a sandboxed `<iframe>` in the panel beside the chat, in the browser and in the desktop
app alike. Only `localhost`, `127.0.0.1` and artifacts open there, and only when the person presses.**

- Offered are the local addresses that the agent wrote or that its commands printed. Nothing scans ports. The daemon asks
  the address once, after the press (`GET /v1/localpage`), because a browser does not tell the app that a page refuses a frame or
  that nothing answers.
- The page keeps its own origin (`allow-same-origin`): the module scripts of dev servers do not load without one.
  This is safe only because the app's own port is never opened as a page, and the app refuses to be framed.
- No tunnel and no proxy: on a phone or another computer the panel says that the page is on another machine.

| What a page could try | What stops it |
|---|---|
| read the token, the storage or the page of the app | another origin; the sandbox |
| ask the API | the daemon wants the token, and other origins get no answer to read |
| take the window elsewhere (`top.location`, `_top`, a form) | no `allow-top-navigation` |
| hold the app with `alert` | no `allow-modals` |
| go to an outside site, or open Smithy inside itself | `frame-src` of the app; `frame-ancestors 'none'` and `X-Frame-Options` of the daemon |
| press Back for the app (WebKit lets a frame do it) | while a page is open, Back closes it and the app returns to the chat |
| call a Tauri command | the bridge and the invoke key are in the top page only; no capability has `remote` |
| open the browser unpressed from the desktop app | no `allow-popups` there; a browser has its own blocker |

`apps/web/scripts/frames.mjs` tries each of these with a hostile page, except the two about the desktop app. CI runs it in
Chrome, and `SIZES_BROWSER=webkit bash apps/web/scripts/sizes.sh` runs it in Safari's engine.
The desktop ones were tried by hand in a built app on macOS; `apps/desktop/test/frames.test.ts` keeps what they rest on.

### Rejected

- **A second Tauri webview without capabilities.** It has a stronger wall, but needs Tauri's `unstable` feature, floats over
  the app's menus and dialogs, and exists only in the desktop app, so the browser would still need the frame.
- **A sandbox without an origin, as artifacts have.** Most dev servers show a blank page in it.
- **Stopping Back with `preventDefault`.** WebKit then loses count of its history, and a later Back put the page in place
  of the app.
- **A tool that gives agents a screenshot and the console.** They have it: a headless Chrome from their own shell
  (`--headless --screenshot --enable-logging=stderr`) or Playwright.

## Consequences

- **A script that never ends.** `Origin-Agent-Cluster: ?1` lets Chromium give the page a process of its own, and the app
  goes on. WebKit (Safari, the Mac app) runs both in one: the app stops too, and has to be closed and opened again.
  Which page is open is not saved, so it does not come back by itself.
- An older browser without the Navigation API has no guard on Back. In Safari a page can also go back past Smithy, to
  what the tab showed before.
- The address shown is the one that was opened: a browser does not say where a page went after that.
- With the app on `127.0.0.1` and the page on `localhost`, a browser may hold back the page's cookies. It then asks to sign in
  again, or has to be opened in the browser.
- In the desktop app a link that wants a new window does nothing; "Open in the browser" is in the bar.
