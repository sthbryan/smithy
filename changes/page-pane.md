### Highlights

- **See the page while you talk about it.** When an agent starts a web page on your computer, press its address and it opens
  beside the chat, in the web app and the desktop app. Reload it, see it as wide as a phone, change how much room it takes, or press
  Ask for a change to begin the message. Artifacts open there too.

### New

- A local address that an agent writes, like `http://localhost:5173`, is a link.

### Details

- The page runs in a sandboxed frame that reaches neither your token nor smithy (ADR 0030). Only `localhost`, `127.0.0.1` and
  artifacts open, when you press; from another device the panel says that the page is on another machine.
- In Safari and the Mac app a page whose script never ends stops smithy too, until you open it again.
