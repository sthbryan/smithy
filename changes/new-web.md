### New

- A new web and desktop app. Your bots and the sessions that move stand in a row at the top, each with its own face or mark, and you write to any of them from the same place. Every page has one width, one kind of list and one way to answer, in light and dark, on the desktop and the phone.
- Every bot has a face of its own, put together from 30 shapes, 30 colours and the rest of its features. `face:` in a bot file takes the parts; the eight names it took before still work.
- The home stands on moving dots in the colours of the bot you are writing to. The desktop app starts with its paintings, now lit as if by a fire. A switch at the bottom of the home changes it or turns it off.
- Beside a coding chat a forge burns: it rises while somebody works, throws sparks at each step and goes down to low flames after. A bot's chat has a light of its own, in the colours of its face, that falls from its place in the row. Both can be put out, and the forge can fill the screen. In the welcome your first bot brings its light with it.
- Notices pile at the top instead of covering each other. Those about a bot come out of its place in the row.
- When the machine does not answer, the app says so where you are, keeps what you wrote and tries again by itself or when you ask.
- Search (⌘K or Ctrl+K) finds bots, sessions, pages, settings and commands by any of their words.
- The web app's Automations, Memory, Bench, Stats, Usage and Agents pages are rebuilt in the new look. A forgotten or rejected memory can be restored.

### Details

- The sidebar is gone. Code sessions are one click away in the bar, or pinned at the left with ⌥[ or Alt+[.
- The first load of the web app is about half of what it was.
- `POST /v1/memory/{id}/restore` and `/unreject` undo a forget and a reject.
- `GET /v1/agents/{id}/version` is what an agent CLI answers to `--version`; the Agents page shows it.
- Two packages fewer: the web app no longer uses `@zovaris/sephiro` or `@winkfold/avatars`.
