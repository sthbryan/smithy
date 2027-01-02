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
itself in wazero. The person can choose one of them, the Mac's own, Whistle, BloodASR, or a server or a program of their own.**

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
- All `dictation.*` settings are read from the user's settings only.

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

`dictation.engine`: `auto`, `hex`, `tinyasr`, `mac`, `whistle`, `bloodasr`, `server` or `command`.

- **Automatic** is Hex when it works, else TinyASR. When Hex fails and TinyASR is downloaded, TinyASR writes that sound down and the answer says
  so; when it is not, the error offers it. A Hex that hangs is given up after a minute.
- **A chosen engine is the only one asked.** When it fails, its own last words are shown, and the person may have TinyASR write
  that one sound down (`engine` in `POST /v1/dictation`), which does not change the setting.
- **The Mac's own** (`SFSpeechRecognizer`) runs in the desktop app, in Rust through `objc2`, for the message box and for other apps. The daemon
  cannot ask it: it has no app bundle, and so no permission. `requiresOnDeviceRecognition` is always set, so the sound is not sent to Apple;
  without a model for the language on that Mac it says where macOS downloads it. With "Whichever I speak" it takes `you.language`, else the system's.
  `SpeechAnalyzer`, the newer one, can be reached only from Swift, a toolchain more.

### One's own, and Whistle

At first everything ran on the person's machines and Settings said so. But people have their tools already: a whisper.cpp, a
server for the whole house, an account with a company. Two ways in cover them, without a line of code for any of them:

- **A server** that takes `POST {address}/audio/transcriptions` as OpenAI's does. With it the sound can leave the person's machines,
  so each engine now says where it goes, a server by the name of its host. Plain http is only for this machine, private networks and the
  tailnet, and the address that a name leads to is checked when it connects. No redirect is followed, for the sound and the key
  would go along. The key is in the auth store as `dictation`, goes only to that host, and is dropped when the address names another one.
- **A program** that gets a WAV file and prints the text, or JSON with a `text`. The command is split into arguments first and `{file}` and
  `{language}` are filled in after, so no shell reads them. It has the same private file and time limit as Hex, and its children end with it.
- **Who may set them:** only the token of the machine they are on, as with everything that says where a key goes or what runs. A paired
  phone chooses between what is there. A single request cannot name one of the two unless it is the engine of the settings.
- Neither is part of the automatic choice, and nothing steps in for them: the person may ask TinyASR to write that one sound down.

**Whistle** (Cactus Compute, Apache-2.0) is 18 MB with its module and knows German, French, Dutch and Polish too, and no Portuguese. It is
its maker's own WebAssembly build, downloaded with the model, both pinned by revision and sha256. Unlike TinyASR's it imports things: it gets more memory, an
empty environment and a clock that stands still; touching a file or anything else ends it. A call cannot be stopped halfway, so long
sound goes in pieces of at most 25 seconds, cut where it is quiet.

| On a Mac, in wazero but for the first row | TinyASR | Whistle |
|---|---|---|
| Words wrong, 96 clips of people speaking Spanish, measured outside smithy | 5% | 11% |
| 7.6 s of sound | 0.75 s | 0.93 s |
| 3 minutes of sound | not measured | 21 s |
| Added to the daemon's memory while loaded | about 105 MB | about 50 MB |

Whistle's native build is faster than TinyASR's; in wazero it is not. So it is offered for its size and its languages, not for speed.

- wazero 1.12.0 compiles its module wrongly on arm64 (the remainder of a division, fixed in tetratelabs/wazero#2508) and it ends with "out of
  bounds memory access". `go.mod` names the commit of that fix until there is a release with it.
- Compiling a module takes several times the memory of the engine, some 170 MB for Whistle, which Go kept for minutes. It is given back
  right after loading, for TinyASR too.

**BloodASR** (github.com/SaddexRnx/BloodASR, Apache-2.0) is marked beta: it was days old when it came in, by one author, and has no program for
the Mac. Its engine for browsers is one WebAssembly module of 738 KB that runs in wazero. It runs TinyASR's models, one file for each language, and reads
them from the disk a piece at a time instead of holding them. It imports six calls for files and nothing else: it can open only what it is
handed by name (its languages, and what tells them apart), and read only but for the file it unpacks a language into.

| On an M6, in wazero, with the languages detected | TinyASR | BloodASR |
|---|---|---|
| Words wrong, 64 clips of Chilean Spanish | 4.1% | 4.0% |
| Words wrong, 32 clips of Spanish books | 5.4% | 5.5% |
| Words wrong, 32 clips of English books | 5.3% | 4.3% |
| Memory of the process at most | 154 MB | 53 MB |
| Sound written down in a second | 17 to 19 s | 10 s |
| Loading it (the first time it unpacks the languages) | 0.5 s | 0.1 s (1.2 s) |

- The module and what tells languages apart are pinned to one commit. The languages are cut out of its programs for Linux of version 0.1.0 with a range
  request, as its own web app gets them, and each is checked against its sha256. Those programs are never run.
- It needs the files of the language one chose, else of `you.language` and English. Another choice asks for a download again.
- It is never part of the automatic choice, and nothing steps in for it.

**Left out:** native libraries for Whistle (one for each system), and TinyASR's 36 other language packs. Each of those is 30 to 40 MB
more with its own sums; the language would have to choose the pack, and a person who mixes languages of two packs would need both loaded.

### Reading aloud

Answers are read by a voice of the person's device, the best one for the language of the answer. **Kanti Tiny** (kantiai/kanti-tts, Apache-2.0) is one more that is
part of smithy, as a WebAssembly module of 360 KB with its weights, run by the daemon in wazero. It speaks English only, and the setting says so with a tag.

- In the daemon, not in the page: the page's policy allows no WebAssembly, the app would carry the module twice, and the phone has nothing to load.
- It reads English answers when it was chosen, or when the device has no voice at all, as with many browsers on Linux. Any other language goes to the device.
- It has one import, which hands over the sound. The bytes are those its makers publish as a check, and a test holds it to that.
- 9 seconds of speech take 0.08 s on an M6, with SIMD; the build without it takes 1.5 s in wazero and was left out. It takes 2.4 MB of memory, and leaves a minute after the
  last sentence. The page asks for a piece of at most 280 letters at a time and stays 20 seconds ahead.
- `tools/scripts/kanti-wasm.mjs` takes the module out of the npm package, pinned by sha256, without running it.

**Left out:** kanti-blood, a port that is faster on one processor. It is for Linux on x86-64, and the sound is the same.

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
- One word alone and names of tools come out wrong more often than sentences do. Who needs better installs Hex, or brings their own.
- Each new major version of Hex has to be tried and added by hand.
