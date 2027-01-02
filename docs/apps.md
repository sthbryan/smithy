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

Settings > Voice has what writes it down. Each one says where the sound goes; smithy does not keep it. Except with a server or a program of yours it stays on
the computer where smithy runs.

- **Automatic** is Hex when it works on the computer where smithy runs, else TinyASR.
- **[Hex](https://github.com/anomalyco/hex)**, version 3 or 4, hears best. It is an app of its own with a model of about 700 MB. For Spanish it needs a
  model that knows it, such as Parakeet v3.
- **[TinyASR](https://huggingface.co/TelegramMessenger/TinyASR)** is small: smithy downloads 38 MB when you say so. English, Spanish, Italian and
  Portuguese.
- **The Mac's own** works only in the Mac app. Turn on Dictation in System Settings, Keyboard, and add your language there. It hears one
  language at a time: the one you chose, else the one smithy answers you in, else your system's. macOS asks once whether smithy may use it.

- **Whistle** is smaller still, 18 MB, and hears worse. It knows English, German, French, Spanish, Italian, Dutch and Polish.
- **[BloodASR](https://github.com/SaddexRnx/BloodASR)** (beta) runs TinyASR's models in a third of the memory, and slower. It is a new project, so
  expect surprises. smithy downloads one file of about 30 MB for each language: the one you chose, or with "Whichever I speak" the one smithy answers you in
  and English. It unpacks them, which takes that much again on the disk. English, Spanish, Italian, Portuguese, German, French and Polish.
- **A server** of your own, or a company's, that takes sound the way OpenAI's does (`/v1/audio/transcriptions`). Give its address up to
  `/v1`, and a model and a key if it asks for them. The sound goes there. `http://` works on the same computer, your own network and your
  tailnet; elsewhere it has to be `https://`. The key is kept with your other keys and goes only to that server.
- **A program** of your own that gets a sound file and prints the text.

One you choose is the only one asked. In Automatic, TinyASR steps in when Hex fails, and smithy says so. **Try it** in the same place shows what was heard, by
which engine and how long it took, or what went wrong.

Browsers give the microphone only to pages on https, such as the address of `smithy remote on`, or on the same computer. Where
there is none the button is not shown, and Settings > Voice says why. The language, the engine and the
switch are there too. How it was chosen: [ADR 0029](adr/0029-voice-input-on-your-machine.md).

### Your own server or program

[whisper.cpp](https://github.com/ggml-org/whisper.cpp) can be both. As a server, with the address `http://127.0.0.1:8080/v1`:

```
whisper-server -m ~/models/ggml-small.bin -l auto --inference-path /v1/audio/transcriptions
```

As a program, or with [WhisperKit](https://github.com/argmaxinc/WhisperKit) on a Mac:

```
whisper-cli -m ~/models/ggml-small.bin -l {language} -nt -f {file}
whisperkit-cli transcribe --audio-path {file}
```

`{file}` becomes a WAV file that is deleted after, `{language}` the code of the language you chose, or `auto`. The program prints the words, or JSON
with a `text`. It is run as it is, not by a shell: no pipes and no variables, but quotes and `~/` work. On Windows put a path in single
quotes. Only the computer where smithy runs can change the address, the key and the command, not a paired phone.

Do you dictate with Wispr Flow, superwhisper, Handy, VoiceInk or FluidVoice? They type into smithy as into any app: there is nothing to
set up.

### Talk to type in other apps

You are in Slack, Notes or a browser: hold right Option and right Shift, say "see you at five", let go, and those words are typed there. The
Hex app does the same, so with Hex open you need only one of the two. Turn it on in Settings > Voice. It works while the Mac app
runs, also with its window closed.

**Keys.** Pick some, or press Change and then keys of your own: one like right Option, right Command or Fn, two or three together, or a
shortcut like Option+Space or F5. A shortcut with a normal key does not reach the app in front. Keys that you need for writing are refused, and
Settings says when macOS or smithy uses them too.

**Ways to use them.**

- **Hold**: talk while you hold them, let go to finish.
- **Tap**: press once to start and once more to finish.
- **Double tap**: press twice quickly to start and once to finish.

With Tap and Double tap it ends by itself after 20 seconds of silence and writes what you said until then. In all of them Escape gives up, and one talk is
at most 3 minutes. The same keys in a normal shortcut, or while you type, start nothing.

**The sign.** A capsule at the bottom of the screen shows that it listens, how loud it hears you and when it writes. It takes no clicks. With
Tap and Double tap it has an orange edge and says how to finish. A thin one can stay there as a reminder: that is off.

**Try the keys** in Settings shows at once whether smithy sees them. Where a password is typed it does nothing and says so. When something fails, or
you went to another app meanwhile, press the keys within half a minute to try once more. The clipboard is not used.

macOS asks for two permissions: the microphone, and Accessibility, for the keys and the typing. While one is missing, Settings > Voice says so
first, with a button. macOS can forget Accessibility with an update of the app and still show smithy as on: the button clears that old entry
and has macOS ask again. Once you allow it, it works without a restart. Windows and Linux do not have this.

## Sounds

The web and desktop app play a short sound when something needs you, finishes or fails, and when a bot
answers. Settings has a switch for all, one for each kind, and the volume (`ui.sounds*`). There is one sound at most
every 1.5 seconds, in one tab only, and none for the chat you are looking at. Browsers allow no sound before your first
click or key in the page.
