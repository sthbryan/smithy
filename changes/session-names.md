### New

- A new session gets a short title from its first message: "hola" is "Saludo", "quiero que hagamos una web" is "Nueva web". A cheap model of the session's own agent gives it. Turn it off in Settings, Sessions, Name new sessions (`session.names`).
- You can archive a bot: it leaves the bar and stops its routines, and it waits in Bots, where you bring it back or delete it for good. The apps you gave it have to be given again.

### Fixed

- The speed of an answer counts only the time the model worked. In a conversation with Claude Code it fell with every message, down to 2 tokens a second, because Claude Code reports the time of the whole conversation.
- A bot that another bot makes shows in the bar at once. So does one that was edited, archived or brought back in another window.
- A side question no longer changes how full the context of its session looks.

### Details

- The title is one call with no tools, in an empty folder. Its cost counts for the session. When the agent cannot answer it, the title is the start of the message, as before.
