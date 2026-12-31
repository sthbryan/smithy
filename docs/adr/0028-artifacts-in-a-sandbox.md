# 0028 · Artifacts: agent pages on the daemon, in a sandbox

- Status: accepted
- Date: 2026-12-28

## Context and Problem Statement

People ask agents for pages to look at: a report, a chart, a mockup. Only Claude has a place for them; Codex,
DeepSeek and the others leave an HTML file in the project. The daemon already runs and serves the web
app, so it can serve these too. But such a page is code an agent wrote, maybe from text it read somewhere, and
the web app on the same address keeps the daemon's token in the browser. Behind `tailscale serve` it is worse: the
proxy signs the person in on every request, so a page would not even need the token.

## Decision Outcome

**The daemon serves artifacts at `/a/<id>/` on its own address, and every answer there carries a
`Content-Security-Policy` that takes the page out of that origin.**

- `sandbox` without `allow-same-origin` gives the page an origin of its own: it reads no token, cookie or
  storage of the web app, opened in a tab as much as in the app's frame.
- The desktop window hands the web app its token in a script, and Windows runs that script in every frame. It does
  nothing outside the top one, so an artifact's frame never sees the token.
- `connect-src` is the artifact's own folder and nothing else, so it cannot ask the API anything, whoever signed
  the request in. No daemon address is in the policy except that folder.
- Scripts, styles, fonts and images may come from https, because agents use chart and style libraries from a CDN.
  So a page can send out what it holds, in the address of an image. It holds only what its agent put in it.
- The id is the key: 128 random bits and no list without the daemon's token. A browser tab cannot send an
  `Authorization` header, and a cookie would bring back what ADR 0022 left out.
- The files are data in `~/.smithy/artifacts`, copied at publish time through `os.Root`: only kinds a page needs, no
  hidden files, no links. The tool reads a path only in the run's folder or the temp folder.
- `artifacts.enabled` is read from the user's settings only, so neither a repo nor an agent turns it on.

### Rejected

- **A second port.** It is a real second origin, but Tailscale, Docker and the desktop app would each need one more
  address to forward, and the policy above is needed there too.
- **HTML in the page's `srcdoc`.** It has no link to open or share between devices, and it takes no folder.
- **Leaving the pages to the desktop's browser (TK-188).** That shows a page; it does not give agents a place to
  put it. It can open these links, and since [ADR 0030](0030-pages-beside-the-chat.md) an artifact opens beside its chat too.

## Consequences

- A page has no `localStorage` and no live data from other sites. The tool says so, and agents put the data inside.
- The service worker leaves `/a/` alone, or it would keep an artifact as the app's offline page.
- A link lives as long as the daemon runs.
- The list of the web app shows each page small, in the same kind of frame and from the same address, with only
  `allow-scripts`: many pages draw with a script, so without it they are blank. They load one at a time and only near
  the screen. A page whose script never ends stops the app where the browser runs both in one process, so a preview
  that did is not loaded again until the page changes (`apps/web/src/lib/previews.ts`).
