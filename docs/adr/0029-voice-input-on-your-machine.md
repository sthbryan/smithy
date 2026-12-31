# 0029 · Voice input: Hex, or a small engine in WebAssembly

- Status: accepted
- Date: 2026-12-31

## Context and Problem Statement

Talking is faster than typing a long request, on a phone most of all. The browsers' own speech recognition sends the
sound to a company, or is missing (the Mac app's WebKit, Firefox). People who speak Spanish at work mix in English:
"corre los tests y haz el deploy". Whatever writes that down has to run on the person's own machines, need no
Python, and add neither cgo nor a new dependency to the binary.

## Decision Outcome

**The page records, the daemon writes it down: with Hex when that machine has it, else with TinyASR, which smithy runs
itself in wazero. The person can choose one of them, or the Mac's own.**

- The page asks for the microphone only on a press, brings the sound to 16 kHz in an `AudioWorklet` and sends it to
  `POST /v1/dictation`: at most 3 minutes, behind the daemon's own sign-in, never to a picked server. The text goes into the
  box. The person sends it.
- **Hex** hears best and many who dictate have it. It gets a file that smithy names, in a private temp folder that is deleted
  after. See "Which Hex" below. `SMITHY_HEX` names another program, or `off`.
- **TinyASR** (github.com/dkaraush/tinyasr, Apache-2.0) is one 0.3 MB module in the binary, built from a pinned commit by
  `tools/scripts/tinyasr-wasm.sh`. It imports nothing, so it can compute and do nothing else; a test keeps it so. Its models
  (38 MB: English, Spanish, Italian, Portuguese, a voice detector and a language detector) are downloaded once, after the person
  saw the size and said yes, from one revision on Hugging Face with their sha256 in the code. It leaves memory a minute after it
  was used (at first five, see below).
- `dictation.enabled`, `dictation.engine` and `dictation.language` are read from the user's settings only.

### What was measured

On a Mac mini, without network, the native engines through sherpa-onnx, with 83 clips of synthetic voices: 36 sentences of Mexican Spanish with English words, 27 in
Spanish, 20 in English. Word error rate, lower is better.

| Engine | Spanish with English words | of the English words, wrong | Spanish | English | Download |
|---|---|---|---|---|---|
| Parakeet v3, the model Hex uses | 4.4% | 8.8% | 4.6% | 1.5% | 488 MB, and a runtime for each system |
| **TinyASR in wazero** | 6.9% | 23.5% | 4.6% | 2.5% | 38 MB |
| Whisper small | 10.0% | 20.6% | 5.2% | 7.1% | 374 MB, and a runtime |
| Whisper base | 27.5% | 61.8% | 6.4% | 6.7% | 207 MB, and a runtime |

TinyASR gets half a second of silence before and after the sound, as the daemon gives it; without it it got 10.6%, 26.5%, 4.5% and
5.4%, and lost some sounds of one word. The others were measured without. It writes about 11 times faster than one talks and takes
110 MB of memory. Hex itself was not run for this table.

### Rejected

- **TinyASR in the page.** It is two to three times faster there and the sound would not leave the phone. But each browser would
  download the 38 MB and hold the 110 MB, and Hex needs the way through the daemon anyway: two paths for one button.
- **Parakeet or Whisper as smithy's own.** A native library for each system and ten times the download.
- **The system's recognizer as the only one, or in the automatic choice.** It is on the Mac only, needs a permission and Dictation
  turned on, and knows one language at a time. At first it was rejected altogether; now one can choose it (below).

### Which Hex

Hex 4 is another program under the same name and app identifier: it does not know `transcribe` and exits with 2, which people saw as
"Hex gave no answer". Smithy reads the version, from the app's `Info.plist` on a Mac and from `hex --version` elsewhere, which opens no window.

- **3 (and 2):** `hex transcribe <file> --json`.
- **4:** `hex --transcribe-wav <file> --model <file> [--lang <code>]`. Without `--model` it takes one that only knows English,
  whatever the person chose in the app, so smithy names it: the person's choice (`hex --setting model_path`, asked only where Hex has
  settings) when it knows the language, else the first in Hex's folder that does. Called this way Hex pastes nothing and
  keeps no history. Its control socket and local API take no sound, so the open app cannot be asked.
- **Any other** is not run. Settings says that smithy does not know it, and the automatic choice goes on with TinyASR.

Both were run on an M6 in a sandbox, with Parakeet v3 and four sounds (Spanish with English words, English, silence, faint noise). Both wrote the same
right words and nothing for the last two. Hex 4.0.0-beta.40 took 1.1 to 1.5 seconds, its model loaded each time; Hex 3.9.1 with its app closed took 6.4 to 6.7.

### Which engine

`dictation.engine`: `auto`, `hex`, `tinyasr` or `mac`.

- **Automatic** is Hex when it works, else TinyASR. When Hex fails and TinyASR is downloaded, TinyASR writes that sound down and the answer says
  so; when it is not, the error offers it. A Hex that hangs is given up after a minute.
- **A chosen engine is the only one asked.** When it fails, its own last words are shown, and the person may have TinyASR write
  that one sound down (`engine` in `POST /v1/dictation`), which does not change the setting.
- **The Mac's own** (`SFSpeechRecognizer`) runs in the desktop app, in Rust through `objc2`, for the message box and for other apps. The daemon
  cannot ask it: it has no app bundle, and so no permission. `requiresOnDeviceRecognition` is always set, so the sound is not sent to Apple;
  without a model for the language on that Mac it says where macOS downloads it. With "Whichever I speak" it takes `you.language`, else the system's.
  `SpeechAnalyzer`, the newer one, can be reached only from Swift, a toolchain more.

### In other apps (TK-323)

In the Mac app keys pressed anywhere do the same, and the words are typed where the cursor is. It is off until the person
turns it on. The recognizer stays the daemon's; the app only brings the sound, natively, for a page that is hidden cannot listen.

- **The person's own keys**, right Option and right Shift unless changed. Modifiers alone, each by its side, write nothing: they are watched
  and taken from nobody. A shortcut with a normal key is taken from the system (`RegisterEventHotKey`), so the app in front does not get it. Smithy
  hears only of these, never of what is typed. They are recorded in the app and not in the page, which does not see Fn. Refused: a key for
  writing by itself, Shift alone, Command with a letter every app needs, and Command with Option, for with Escape, which gives up, that opens Force Quit.
- **Hold, tap or double tap.** A tap counts when the keys come down from nothing and go up within 0.4 seconds with no other key, click or
  modifier in between, and no key was typed right before. One modifier by itself is held 0.3 seconds before it listens, others 0.15.
- **Nothing listens unseen.** With no finger on the keys it ends after 20 seconds without a voice: long enough to think, short for an open microphone. The
  silence is cut off before it is written down. What counts as a voice is measured against the room.
- **Typed, not pasted.** Pasting would mean to read the clipboard, for which macOS asks, and to put it back in time. The keys carry
  the text themselves and the clipboard is never touched.
- **Two permissions**, the microphone and Accessibility, which covers both the keys and the typing; Input Monitoring is not needed.
  The app is signed ad hoc: for macOS each update is another app. It takes Accessibility back but still shows Smithy as on in System Settings, so
  people saw it on and nothing happened. Settings now says it first, and its button removes that entry (`tccutil reset`, only the app's own, only while
  it is not trusted) before macOS asks.
- **Only the daemon of the same computer** writes it down; without one the setting is not there. Neither is it on Windows and Linux:
  keys, typing and the sign need other code on each, and Wayland keeps apps from both.
- **Memory.** Loading takes half a second (hash 15 ms, module 130 ms, unpacking 230 ms, models 110 ms). It is done while one talks
  (`POST /v1/dictation/warm`), so nobody waits for it and 1 minute in memory is enough. The module's memory comes from the
  system instead of Go: a daemon went from 25 MB to 134 MB with it and back to 36 MB. Before, about 450 MB stayed, for macOS
  counts what Go frees as still used.

## Consequences

- A page has the microphone only on https or on the same computer. Elsewhere there is no button, and Settings says why.
- The Mac app names the microphone in its `Info.plist` and its entitlements. It is not signed by a known developer, so macOS may ask
  again after an update.
- One word alone and names of tools come out wrong more often than sentences do. Who needs better installs Hex.
- Each new major version of Hex has to be tried and added by hand.
