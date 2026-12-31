# Skills, tools and apps

Three pages of the web and desktop app show what your agents can do, how much each thing is used, and
switch it on or off. Then: [voice input](#voice-input) and [sounds](#sounds).

## Skills

The page lists smithy's skills, yours (each agent's skills folder and `~/.agents/skills`) and those of your
projects, with the text of each and how often it was used.

Turning one off adds it to `kit.skills_off`. The sessions smithy starts from then on do not see it: Claude Code
gets it in `skillOverrides`, Codex in the private config smithy makes for it, and OpenCode in its permissions. No
skill file is changed. The other agents have no way to be told, so a skill that only they load has no
switch. The same goes for ACP sessions and for the ones you start yourself.

**Give it to every agent** opens Settings, Session kit: a skill that is on there is linked into the agents that
do not have it (`kit.skills`).

## Tools

The page lists the tools smithy gives its agents, your MCP servers, and the servers it saw in use that come from
an agent's own settings. Each has its calls and failures in the last 7 and 30 days, counted from the sessions
in smithy's event log. Codex and ACP agents do not report their tool calls there, so they are not counted.

A tool that is off is not offered to the next session. A server of yours goes to Claude Code, Codex and
ACP agents. smithy keeps its command or address in its settings, so do not write a key in it.

## Apps

With a key from [Composio](https://composio.dev), your bots can use mail, calendars, documents and about a
thousand other apps. It is optional, and what an app sends and returns goes through Composio.

1. Open **Apps** and paste a key from Composio: the key of a project (its settings, under API keys) or your
   personal one (`ck_`, what the plan "For You" gives). smithy sees which it is, keeps it with its other keys and
   does not show it again.
2. Pick an app and sign in on the tab that opens. The page notices when you are done.
3. Choose who may use it. Until you do, nobody can.

**Ask me before it changes something** is on for each app: any action that Composio does not mark as only
reading waits for your answer, for 10 minutes at most. In a chat app, a long one comes with a file that has all of it.
A session that a bot starts has the apps of that bot.

With a personal key Composio does not say which actions only read, so smithy asks about every one. The
question then has a third answer, **always allow**, that ends the questions about that one action for
everybody who may use the app. The app's settings list those actions and take them back.
 GitHub, Linear, Discord, Slack and Telegram are
built into smithy and need no Composio.

Some apps need a sign-in of your own made in Composio first; the page marks them. How it works and
why: [ADR 0027](adr/0027-apps-through-the-daemon.md).

## Voice input

The message box has a microphone: press it, talk, press it again, and what you said is written where the cursor is.
Holding the mouse down works too, Enter ends it and Escape gives up. Nothing is sent until you send it.

Settings, Appearance, Voice input has what writes it down. All of them work on your own machines: the sound goes to no company and is not kept.

- **Automatic** is Hex when it works on the computer where smithy runs, else TinyASR.
- **[Hex](https://github.com/anomalyco/hex)**, version 3 or 4, hears best. It is an app of its own with a model of about 700 MB. For Spanish it needs a
  model that knows it, such as Parakeet v3.
- **[TinyASR](https://huggingface.co/TelegramMessenger/TinyASR)** is small: smithy downloads 38 MB when you say so. English, Spanish, Italian and
  Portuguese.
- **The Mac's own** works only in the Mac app. Turn on Dictation in System Settings, Keyboard, and add your language there. It hears one
  language at a time: the one you chose, else the one smithy answers you in, else your system's. macOS asks once whether smithy may use it.

One you choose is the only one asked. In Automatic, TinyASR steps in when Hex fails, and smithy says so. **Try it** in the same place shows what was heard, by
which engine and how long it took, or what went wrong.

Browsers give the microphone only to pages on https, such as the address of `smithy remote on`, or on the same computer. Where
there is none the button is not shown, and Settings, Appearance, Voice input says why. The language, the engine and the
switch are there too. How it was chosen: [ADR 0029](adr/0029-voice-input-on-your-machine.md).

### Talk to type in other apps

You are in Slack, Notes or a browser: hold right Option and right Shift, say "see you at five", let go, and those words are typed there. The
Hex app does the same, so with Hex open you need only one of the two. Turn it on in Settings, Appearance, Voice input, where the keys can be changed too. It works while the Mac app
runs, also with its window closed.

A small sign shows that it listens. Escape gives up. Another key in the first second gives up too: that was a shortcut. Where
a password is typed it does nothing and says so. When something fails, or you went to another app meanwhile, press the keys
within half a minute to try once more. The clipboard is not used.

macOS asks for two permissions: the microphone, and Accessibility, for the keys and the typing. It asks again after each
update of the app, for the app is not signed by a developer known to Apple. If Smithy is still on in the list of Accessibility
then, remove it there and allow it again. Windows and Linux do not have this.

## Sounds

The web and desktop app play a short sound when something needs you, finishes or fails, and when a bot
answers. Settings has a switch for all, one for each kind, and the volume (`ui.sounds*`). There is one sound at most
every 1.5 seconds, in one tab only, and none for the chat you are looking at. Browsers allow no sound before your first
click or key in the page.
