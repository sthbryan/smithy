### New

- OpenCode's answers now appear in the chat as they are written, like Claude Code's, and an agent over ACP no longer waits for the end of a line.
- Codex's messages between its steps now show in the chat as each one is finished, not only the last one at the end. `codex exec` does not send a message while it is still writing it.

### Fixed

- Stopping OpenCode in the middle of an answer keeps what it had written.
- In the terminal chat, an answer that comes in pieces is one message instead of many short ones.
