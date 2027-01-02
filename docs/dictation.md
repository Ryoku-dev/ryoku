# Dictation

Voice typing is Ryoku's own. `ryoku-dictate` records the microphone, transcribes
on the machine and types the words into the window that has focus.
`Super + grave` starts and stops it; Ryoku Settings > Apps > Voice and agents
(`ryoku/hub/quickshell/pages/VoiceTyping.qml`, backed by `ryoku-hub dictation`)
switches it on, chooses the model, and picks the computer that runs it.

The source is `ryoku/dictation/` and the package is `ryoku-dictation`, on every
edition. Nothing about it comes from an AUR helper. Voice typing is off until
you enable it in Settings. The shortcut starts the user unit on demand, and the
model is unmapped after 90 seconds of idleness.

## Getting started

Until voice is on with a model, the Voice section of the page is a short guide
instead of its switches: install the engine, download Parakeet 0.6B (730 MB),
check the microphone, then choose speech to text or voice control and turn it
on. Pressing `Super + grave` while voice is off, or when the engine cannot
start, opens this guide, as a Mac asks to turn dictation on. The guide offers
the 0.6B rather than the 110M because on a laptop microphone's hiss the 110M
typed "testing the boys models" where the 0.6B typed every word right.

The microphone check (`ryoku-hub dictation mic-check`) records three seconds
with `pw-record` from the chosen microphone, keeps nothing, and judges 100 ms
windows: the loudest tenth is the voice, the quietest tenth the background.
It answers `loud` (clipping, or a roar of gain noise), `silent`, `quiet`,
`unclear` (nothing stood 8 dB above the background) or `ok`. On a laptop
microphone, 60 dB of boost clipped on room noise alone and the engine heard
nothing; at 40 percent, silence sat 2 to 4 dB over the hiss and a read
sentence 13 dB over it, and transcribed word for word. The fix button sets the
microphone's PipeWire volume (40, 25, then 15 percent when loud, 100 percent
when quiet, unmuted when silent) and checks again; `unclear` only asks for a
sentence closer to the computer, since more volume raises the hiss as well. The same check is a row
under Microphone and behaviour.

## How it works

| Piece | What it does |
|---|---|
| `ryoku-dictate` | one process: PipeWire capture, inference, text insertion, its own settings file |
| `ryoku-shell` (`ipc/dictate.go`) | holds the connection, mirrors the state into the `dictation` bus topic |
| the voice card | `shell/modules/dictation/DictationSurface.qml`: a transparent, card-sized window under the focused text field while voice typing, else at the focused screen's top-left, shared by every bar style |
| `ryoku-hub dictation` | the Settings page's backend: settings file, model catalogue, downloads |

Capture is a single 16 kHz mono PipeWire stream, and the same buffer feeds the
model and the meter, so the wave on screen is exactly what is being transcribed.
There is no second capture stream, no cava process and no bridge binary.

While someone talks, the card shows the words so far. Once speech starts the
engine reads everything recorded so far again, at most every 800 ms and never
more than half the time, and sends `partial <text>`; the card keeps the newest
words in view. A pass slower than 700 ms ends live text for that recording, so
a slow CPU only waits for the final text. With Parakeet 110M on the CPU, a ten
second sentence showed its first words at 1.7 s and grew every 0.8 s, and the
final text came 0.1 s after it stopped. The wake word's listen gets live text
too, but the card never shows it: the shell reads its first words to decide
whether the talk is for the computer at all.

A recording knows when someone talks by the room's own level, not a fixed one.
The engine keeps the quietest level it hears as the floor (it drops at once and
climbs 1 dB a second, and is kept between recordings), and a voice is sound 8 dB
above it, and above `silence_db`, for 120 ms. The fixed -45 dB gate it replaces
took a hissy laptop microphone, with its floor at -26 dB, for someone talking:
no recording ever stopped on silence, each ran to its 120 s limit, and the
model wrote two minutes of hiss as "brownie brown, brownie brown". Dictation
stops after `silence_ms` (1.5 s) of quiet once something was said, and a voice
command after 1 s.

The card fades and lifts into place, then closes after transcription finishes.
While voice typing it opens under the field the words will land in: the daemon
asks `ryoku agent caret` when a capture starts, which reads only the focused
field's position from the accessibility tree, and the card waits up to 250 ms
for it. GTK 4 and Qt Quick fields do not report where their caret is, so the
card goes under the field itself. Without a tree, or for a tiled window on
niri, which does not report where tiled windows are, the card keeps its
corner. Voice control has no caret and always uses the corner.
Its Lithic engraved trace shows activity above the recent microphone baseline,
not absolute input gain. A short startup calibration keeps hot microphones at
rest until the sound changes; speech gets a quick rise and a softer release.
The separate dB readout remains the absolute captured level. Samples ease
between updates, and the chart range stays fixed so silence cannot expand into
a high plateau. While transcribing, Lithic's Working mark indicates progress
without pretending to be microphone activity. The card takes no pointer or
keyboard input.

Text arrives either by paste (the clipboard plus Ctrl+V, the default, because a
busy application drops synthesised keystrokes) or by typing, which the daemon
does itself over the Wayland virtual-keyboard protocol. It uses the seat's real
layout for characters available there, so native and XWayland apps receive the
same letters, punctuation and modifier keys. Characters outside that layout use
a temporary Unicode map for native Wayland apps. Typing leaves the clipboard
alone; `wtype` is no longer part of dictation.

Quick Settings has a Voice control tile while voice typing is on. It makes
the same choice as "Use your voice for" in Settings: on, Super+` runs
commands; off, it writes what you say.

With Settings › Apps › Voice and agents › Say punctuation on
(`spoken_punctuation`), voice typing writes the marks you name: "comma",
"period", "question mark", "colon", "quote", "dash", "new line", "new
paragraph" and the rest. A mark joins the word before it and the next word
after a full stop starts with a capital. Said on its own, "scratch that"
erases what the last utterance typed, "backspace three" and "enter" press the
key, and "stop dictation" types nothing. "Press enter to continue" stays text,
because the key words only count when they are all that was said.

The shortcut waits for held modifiers to be released before starting or stopping
voice typing on Hyprland. A quick transcription must not turn its first letters
into workspace shortcuts while Super is still down.

## Models

Ryoku builds three speech engines into the same dictation daemon:
[transcribe.cpp](https://github.com/handy-computer/transcribe.cpp) (MIT) for
GGUF models, [TinyASR](https://github.com/dkaraush/tinyasr) (Apache-2.0) for
`.tzf` packs, and [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx)
(Apache-2.0) for Peel Listen 1's Zipformer ONNX files. Models are downloaded
in Voice typing and checked against pinned SHA-256 hashes before they become
selectable. The table's word error rates are LibriSpeech test-clean at Q8_0
from transcribe.cpp's own pipeline, so those numbers compare.

| Model | Size | WER | Languages |
|---|---|---|---|
| parakeet-tdt_ctc-110m | 135 MB | 2.43% | English |
| parakeet-tdt-0.6b-v2 | 730 MB | 1.69% | English |
| parakeet-ultra | 740 MB | 1.80% | 25 European |
| whisper-large-v3-turbo | 886 MB | 2.01% | about 100 |
| Peel Listen 1 | 46 MB model | 2.55% | English |
| TinyASR packs | 30 to 40 MB compressed each | not measured | 75 across 38 packs |

TinyASR packs appear beside the GGUF models in Settings > Apps > Voice typing.
Choose a pack that includes the language you speak; TinyLID detects that
language within the selected pack. The first TinyASR install also downloads its
shared language detector and Silero VAD files (about 6 MB total). TinyASR runs
on CPU; selecting one of its packs changes the device setting to Auto. Its
full-context transcription keeps its punctuation, capitalization, and
language-specific writing rules. Its published accuracy measurements use
different test sets from the GGUF models above, so they are not compared here.

Peel Listen 1 is the small English-only option. Settings downloads its six
model files and the CPU runtime archive into one staged directory, then selects
the model only after every file passes its pinned size and SHA-256 check. The
11 MB compressed runtime archive is downloaded only when Peel is selected and
extracts to 35 MB. Its 2.55% WER was measured across all 2,620 LibriSpeech
test-clean utterances after Peel marker cleanup, lowercasing, and punctuation
removal. Choosing the model switches the device setting to Auto.

Updates deliver the engine, not speech models. Every model has an explicit
**Download** control in Ryoku Settings > Apps > Voice and agents, including Parakeet 110M.
Installed models have **Use** controls, and the selected model is marked
**In use** under **Engine and model**. A completed, verified download selects
that model, while an unfinished download leaves the current choice alone.

Each model is pinned by SHA-256 in `ryoku/hub/backend/dictation.go`, downloaded
to staging and published only after the hash matches, so a cancelled or corrupt
transfer can never become the model the daemon loads. Every installing row
shows **Cancel**. TinyASR archives are decompressed only after their compressed
bytes verify.

## The CPU and GPU switch

The engine package includes CPU and Vulkan modules together under
`/usr/lib/ryoku/dictation`; GPU support no longer needs a separate package.
Settings probes the engine on the machine using it. A working Vulkan driver
and supported GPU are still required; CPU remains available when they are
absent. Asking explicitly for an unavailable GPU reports that failure rather
than silently switching to CPU.

Measured on an 11-second clip (Ryzen 9 7940HS, RTX 4060 / Radeon 780M): the
110M model takes 117 ms on the CPU and 42 ms on Vulkan; the 0.6B model
takes 485 ms and 113 ms. A GPU backend compiles its shaders on the first real
run, which measured 11 s on a cold box, so the daemon warms the model while the
card still says Preparing.

## Settings

`~/.config/ryoku/dictation.conf`, flat `key=value`, written only by Settings and
re-read by the daemon over its socket, so a change takes effect without a
restart: `enabled`, `source`, `model`, `device`, `language`, `mode`,
`max_duration_secs`, `silence_ms`, `silence_db`, `type_delay_ms`,
`idle_unload_secs`, `action`, `ask_ryoni`, `follow_up`, `wake`, `wake_word`, `speak`. The tool's `README.md` documents
each one, the socket protocol and the model catalogue.

## Voice control

With `action=control` (Settings → Voice and agents → Use your voice for →
Voice control; the other choice is Speech to text), Super+` listens with `start capture`, which transcribes without
typing. The shell runs what was heard through `ryoku agent voice`, and the card
shows the words, then Ryoku's answer. A rising and a falling tone mark the
start and end of listening; both are cues in Settings → Sounds.

With `follow_up=true` (Keep listening after an answer), the shell listens once
more after each answer, as easyspeak does, so the next command needs no
shortcut. The card keeps the answer up under "Anything else?", and the engine
closes the microphone if nobody speaks within five seconds
(`start capture 5000`). It listens on only after a command that worked: words
it could not run, often noise, and "cancel", "that's all", "thank you" or
"stop listening" end the conversation.

The engine answers a command it turns down with `error <reason>`, and the shell
stops waiting at that line. It used to wait for an `ok` that never came, two
seconds and a retry for each tap, and showed "i/o timeout". A tap to stop that
finds no voice command recording stops whatever the engine records instead.

With `speak=true` (Read answers aloud), the shell says the answer as well. It
uses `piper-tts` with the first voice under `piper-voices` in the data
directories, `en_US-ljspeech-medium` first, which is the voice Oni Helper reads
with, played by `pw-play`. Without Piper it uses `espeak-ng`, and Settings
offers to install that when neither is there. The follow-up listen starts
once the answer has been said, so the microphone does not hear it, and
pressing the shortcut cuts it short.

"Show me where the search box is", "where is X" or "point at X" circles the thing: Jev boxes it in a screenshot and the overlay draws round it, with no agent in between. "Write <words> on the screen" puts them in a note near the top, and "clear that", "erase the circle" or "clear the screen" removes what was drawn; otherwise it fades after 20 s. The overlay takes no clicks, so the app underneath keeps them.

Free models on this computer are the default. Settings › Voice and agents can send the words to OpenAI (`gpt-transcribe`), Groq (`whisper-large-v3-turbo`), xAI or ElevenLabs (`scribe_v2`) instead (`stt=`), have answers read by OpenAI, ElevenLabs or xAI (`tts=`), and match other ways of saying a command with OpenAI's Decisions model (`gpt-6-luna`) instead of TypeSafe Jev (`decide=` in `agent.conf`). Picking one without a key asks for it once; keys live in the keyring and `ryoku agent key clear all` forgets them. The engine hands the recording to `ryoku agent speech transcribe`; live text and the wake word stay on this computer.

With `wake=true` (Listen for "Hey computer"), the shell keeps a quiet capture
open (`start capture 30000 quiet`, opened again when it gives up) and needs no
shortcut. It shows no card and plays no tones, and the shell drops its level
frames. A mark at the top left says the microphone is open. The model reads
each utterance on the machine. Once the first whole word after an optional
"hey", "hi" or "okay" is not the wake word, the shell cancels the capture, so
the rest of what someone says is never read. The listen closes while the
screen is locked or the displays are asleep and opens again when they come
back. Between utterances the open microphone costs only the PipeWire stream:
the model runs when a voice stands above the room's floor. Read by a Piper voice,
"hey" came back as "A" or "Pay" in two of five tests, so those count as a
greeting too. Otherwise the rest runs
as a command. The word alone opens a command capture as the shortcut would.
The shortcut always takes the microphone back from the wake listen.

easyspeak detects "hey jarvis" with a separate wake-word model. Ryoku reuses
the speech model it already has, so the word must be one that model spells
reliably. "Ryoku" is not: in tests with the Parakeet models it came back as
"Ryo two", "Rio Tu" or "Rioku", so the default is "computer" (`wake_word` sets
another English word). The model stays loaded while the wake word is on.

Before anything else, a sentence that is a phrase of up to three words said
four times running is a speech model's loop over noise, and gets "I didn't
catch that". A sentence that chains commands with "and" or "then" runs them in
order when every part is one: "open firefox and search for ryoku on YouTube"
opens Firefox, then searches YouTube in that window rather than the default
browser. "Search for … on" YouTube, GitHub, Wikipedia, Reddit, Amazon or X
searches that site. A chained sentence with a part the grammar does not know is
a task, and goes to Ryoni whole, instead of becoming an app called "firefox and
make a post about ryoku". Sentences led by type, write, find, search, play,
click and the like keep their "and": "play Simon and Garfunkel" plays the duo.
An app name heard a letter or two off ("open firebox") still opens it.

`ryoku agent voice` tries three things in order. Its own grammar covers apps,
windows, workspaces, folders, settings pages, media, volume, brightness, tabs,
scrolling, editing keys, typing, clicking a control by its name, and turning
Wi-Fi, Bluetooth, Do Not Disturb and airplane mode on or off. With a
TypeSafe key in the keyring (`ryoku agent key set typesafe --ask`), the Jev
decision model then matches other ways of saying a command, or picks the
focused window's control, in well under a second. Anything left goes to the
Ryoni bot the owner last used, through the engine's `voice-ask` operation, when
`ask_ryoni` is on. A Ryoni without that operation (0.1.12 and older) gets the
question the way its own window sends one. A revision-checked `update` adds a
"Voice requests" conversation, `send` asks there, and the answer is read back with
`get`. That Ryoni was never asked to answer briefly, so the card shows only the
first paragraph. Commands spoken by the owner run without the computer-use
opt-in, since the owner is the one asking.

A control with no name to say can be reached by number. "Show numbers" puts a
keycap on every control of the focused window that its accessibility tree
lists, then on the shell's own: the bar, an open quick settings or popout, the
dock. The shell finds those itself (`ryoku-shell ipc call voicemarks controls
<output>`), since they are not app windows. "Click 4", or just "4", clicks it,
and "double click 4" or "right click 4" use the pointer. "Show grid" covers the focused display with a numbered
three by three grid, for apps with no accessibility tree: a number looks closer
at that cell, and "click" and a number clicks its middle. "Hide numbers" clears
either. The marks are drawn by the shell's `voicemarks` target and take no
input, so the pointer and keyboard still reach the app underneath. Each control
is numbered at the box its app reports; GTK 4 boxes can sit a little up and to
the left of what is drawn, and clicking by number still runs the control's own
action. "Middle click 4" and "drag 3 to 7" use the pointer too.

Every English phrase in easyspeak's command list is heard, part by part
(`TestEasyspeakPhrasesAreHeard` checks the list):

| easyspeak | Ryoku says |
|---|---|
| apps | "open firefox", "close firefox", "open terminal", "switch to terminal", "workspace 3" |
| base | "help", "cancel", "go to sleep", "stop listening", "deactivate yourself" (turn the wake word off), "require wake word" and "free listening" (keep listening after an answer off or on) |
| browser | "numbers" or "hints", "zero two", "new tab", "tab 3", "close tab 3", "next tab", "last tab", "undo tab", "back", "reload", "find …", "find next", "search …", "go to github.com", "open youtube" and easyspeak's other bookmarks, "enter", "press escape", "press down five" |
| dictation | voice typing itself, with Say punctuation: "comma", "period", "new paragraph", "scratch that", "backspace three", "enter"; in voice control "type …", "new line", "new paragraph", "backspace five", "tab", "escape", "scratch that" |
| files | "open files", "open downloads", "open projects", "open trash", "close downloads" |
| media | "play", "pause", "stop the music", "next", "previous" |
| headtrack | "start tracking", "freeze", "go", "recalibrate", "click", "stop tracking" |
| mousegrid | "grid", a number to look closer, "3 7 5" to look closer three times, "click", "middle click", "left 5" to nudge 20 pixels a step, "scroll down 3" at the grid, "mark" then "drag", "again", "close" |
| system | "volume up", "louder", "very loud" (85%), "very silent" (15%), "mute", "brightness up", "do not disturb on", "wifi off", "airplane mode on", "bluetooth off" |

A command said in German, French, Spanish or Italian is read again in English
words when the English reading finds nothing: "Öffne Firefox", "Firefox
öffnen", "Baisse le son", "Vete a dormir", "Apri il cestino". The tables in
`voicewords.go` are Ryoku's own, not easyspeak's. As in easyspeak, the grid
and browser words stay English.

easyspeak's browser plugin drives qutebrowser's link hints; Ryoku numbers the
controls of any app with an accessibility tree instead, links included, and
"zero two" picks 2. Its qutebrowser settings ("fix rendering", "allow ads"),
browser mode and About box are not copied: Ryoku has no browser of its own
to configure. Web searches use Google, as the launcher does.

Head tracking ("start tracking", or `ryoku agent head start`) moves the
pointer with your head through the webcam. Instead of easyspeak's PyTorch
pose model it uses OpenCV's YuNet face detector, downloaded once (230 KB,
checked against its SHA-256) to `~/.local/share/ryoku/agent/`, and needs
`python-opencv`. The first ten frames find where your nose rests; after that
the pointer follows the nose, mirrored, so turning right moves right.
`head_gain=12` (the default) in `~/.config/ryoku/agent.conf` sets how far a turn reaches.
Frames never leave the helper process: only the nose position does. "Freeze"
holds the pointer, "go" lets it move, "recalibrate" finds the middle again,
and "click" clicks where it is. In the nested niri, a video of a face sliding
50 pixels moved the pointer from the middle to the right edge and back, froze,
and came back to the middle after "recalibrate". On the grid,
"mark" remembers the point and "drag" makes the whole drag at once, since each
command is its own process.

A missing `enabled` key means off; an explicit saved choice survives updates.
The toggle updates the running engine and the shell's status together, and
turning it off cancels the current recording or transcription. Checking status
does not start the engine, and the shortcut checks the saved choice rather than
treating a stopped process as a disabled feature.

Source updates install the voice engine even when it was absent, through the
same model-free payload as the package. The executable, private CPU/Vulkan
libraries and on-demand service arrive together. The user manager reloads the
new service definition without enabling it; an active engine is restarted
unless `deploy.sh --no-reload` was requested. Enabling voice typing remains a
separate user choice, and pressing its shortcut starts the engine on demand.

Doctor uses the source checkout to identify this update lane, even when an older
desktop package is still installed, so it keeps the deployed engine instead of
removing it as an unowned package conflict.

## Tests

```bash
ryoku/dictation/build.sh              # CMake + Ninja, fetches the pinned engine
ryoku/dictation/build/dictate-test    # settings, UTF-8, keymap, WAV
ryoku/dictation/build/ryoku-dictate --selftest clip.wav --model model.gguf
RYOKU_TEST_HUB_BIN=/path/to/ryoku-hub python3 tests/voice-typing-page.py
RYOKU_TEST_HUB_BIN=/path/to/ryoku-hub python3 tests/dictation-store.py
python3 tests/dictation-levels.py
```

A dictation can also be proved end to end without a microphone: a PipeWire
loopback pair gives a virtual microphone, `pw-play` sends a clip into it, and the
daemon's `final` event carries the text. `RYOKU_DICTATE_NO_INSERT=1` keeps the
words out of the focused window while testing. The recipe is in
`ryoku/dictation/README.md`.
