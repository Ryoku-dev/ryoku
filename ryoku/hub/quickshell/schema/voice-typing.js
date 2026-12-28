.pragma library

var title = "Voice and agents";
var lead = "Type or give commands with your voice, choose the speech model it listens with, and decide what AI agents may do on this computer.";

var sections = [
    { id: "voice", title: "Voice" },
    { id: "control", title: "Voice control" },
    { id: "agents", title: "Computer use" },
    { id: "model", title: "Engine and model" },
    { id: "microphone", title: "Microphone and behaviour" },
    { id: "engine", title: "Remove voice typing" }
];

function vt(key) { return { store: "dictation", key: key }; }
function agent(name) {
    return { store: "command", get: ["ryoku", "agent", "config", "get", name], set: ["ryoku", "agent", "config", "set", name, "{value}"] };
}
var controlling = { bind: vt("action"), is: ["control"] };
// once Ember is turned off in Ryoni the text says so; until that is known the row stands as usual
function decidingWith(off) { return { bind: vt("action"), is: ["control"], also: [{ bind: agent("ember-off"), is: off ? [true] : [false, undefined] }] }; }

function model(key, label, detail, words) {
    return { id: "model-" + key, section: "model", label: label, detail: detail, template: true,
             keywords: ["model", "engine", "speech model", "download", "parakeet", "whisper"].concat(words) };
}

// template rows feed search; the page draws the models the catalogue offers
var rows = [
    { id: "vt-enabled", section: "voice", label: "Use your voice",
      detail: "Press the shortcut and speak. Press it again, or pause, to finish",
      keywords: ["dictation", "speech to text", "stt", "microphone", "dictate", "on", "off"],
      control: "toggle", bind: vt("enabled"), "default": false },
    { id: "vt-action", section: "voice", label: "Use your voice for",
      detail: "Speech to text writes what you say into the app in front. Voice control runs it as a command, like \u201copen Firefox\u201d or \u201cshow numbers\u201d",
      keywords: ["voice control", "voice commands", "speech", "commands", "easyspeak", "hands free", "type or control", "tts", "prefer"],
      control: "segmented", options: [
          { label: "Speech to text", value: "type" }, { label: "Voice control", value: "control" }
      ], bind: vt("action"), "default": "type" },
    { id: "vt-punctuation", section: "voice", label: "Say punctuation",
      detail: "Say \u201ccomma\u201d, \u201cperiod\u201d or \u201cnew line\u201d to write them. \u201cScratch that\u201d removes what you just said, and \u201cbackspace three\u201d or \u201center\u201d press the key",
      keywords: ["punctuation", "comma", "period", "full stop", "question mark", "new line", "new paragraph", "scratch that", "backspace", "enter", "easyspeak", "dictation"],
      control: "toggle", bind: vt("spokenPunctuation"), "default": false, when: { bind: vt("action"), is: ["type"] } },
    { id: "vt-install", section: "voice", label: "Install voice typing",
      detail: "Install the Ryoku engine. Speech models are downloaded separately below",
      keywords: ["install", "engine", "package", "dictation", "ryoku-dictation"], control: "custom", activatable: true },
    { id: "vt-shortcut", section: "voice", label: "Shortcut",
      detail: "Change the keys that start and stop listening",
      keywords: ["hotkey", "keybind", "shortcut", "super grave"], control: "link", link: "shortcuts" },

    { id: "vt-ask-ryoni", section: "control", label: "Ask Ryoni when Ryoku doesn't know a command",
      detail: "Anything else you say becomes a task Ryoni does on your screen, with the model chosen in Ryoni Settings › Ryoku. With nothing else connected, it uses Ryoku Ember",
      keywords: ["ryoni", "assistant", "ai", "ask", "question", "provider", "fallback"],
      control: "toggle", bind: vt("askRyoni"), "default": true, when: controlling },
    { id: "vt-follow-up", section: "control", label: "Keep listening after an answer",
      detail: "After Ryoku answers, it listens for five more seconds so you can say the next command without the shortcut",
      keywords: ["follow up", "conversation", "hands free", "keep listening", "easyspeak", "continuous"],
      control: "toggle", bind: vt("followUp"), "default": false, when: controlling },
    { id: "vt-wake", section: "control", label: "Listen for \u201cHey computer\u201d",
      detail: "Say \u201cHey computer\u201d and a command without pressing anything. The microphone stays open while this is on, and a mark at the top left says so. Speech is turned into text on this computer and dropped unless it starts with \u201ccomputer\u201d",
      keywords: ["wake word", "hey computer", "hands free", "always listening", "easyspeak", "hotword"],
      control: "toggle", bind: vt("wake"), "default": false, when: controlling },
    { id: "vt-speak", section: "control", label: "Read answers aloud",
      detail: "Ryoku says its short answer as well as showing it, in the Piper voice Oni Helper reads with, or eSpeak NG. Pressing the shortcut stops it",
      keywords: ["text to speech", "tts", "speak", "read aloud", "spoken", "voice", "piper", "espeak", "answer", "prefer"],
      control: "toggle", bind: vt("speak"), "default": false, when: controlling },
    { id: "vt-speak-install", section: "control", label: "Install a voice to read with",
      detail: "Neither Piper nor eSpeak NG is installed, so answers stay on screen. This installs eSpeak NG",
      keywords: ["espeak", "install", "text to speech", "tts", "voice"],
      control: "action", command: ["kitty", "--hold", "-e", "ryoku-host", "pkg", "install", "espeak-ng"], actionText: "Install",
      when: { bind: vt("action"), is: ["control"], also: [{ bind: vt("speak"), is: [true] }, { bind: vt("speakReady"), is: [false] }] } },
    { id: "vt-tts", section: "control", label: "Read answers with",
      detail: "The voice on this computer is free. OpenAI, ElevenLabs and xAI sound more natural, get each answer's text, and use your own API key, asked for once and kept in your keyring",
      keywords: ["text to speech", "tts", "voice", "openai", "elevenlabs", "xai", "grok", "api key", "read aloud"],
      control: "picker", options: [
          { label: "This PC", value: "piper" }, { label: "OpenAI", value: "openai" }, { label: "ElevenLabs", value: "elevenlabs" }, { label: "xAI", value: "xai" }
      ], bind: vt("tts"), "default": "piper", when: { bind: vt("action"), is: ["control"], also: [{ bind: vt("speak"), is: [true] }] } },
    { id: "vt-decide", section: "control", label: "Understand other ways of saying it with",
      detail: "A decision model matches what you said to a command when Ryoku does not know it. Ryoku Ember runs TypeSafe Jev as part of your plan; TypeSafe Jev and OpenAI use your own key. It gets your words and, for a click, the app, the window's title and the names of its buttons. To find something on the screen, a picture goes to Ryoku Ember or, with your own key, to TypeSafe, also when OpenAI is chosen. With Off, no model is asked this way. Ryoku can still hand what you said to Ryoni; “Ask Ryoni” above decides that",
      keywords: ["decision model", "ember", "typesafe", "jev", "openai", "api key", "paraphrase", "understand"],
      control: "segmented", options: [
          { label: "Ryoku Ember", value: "ember" }, { label: "TypeSafe Jev", value: "jev" }, { label: "OpenAI", value: "openai" }, { label: "Off", value: "off" }
      ], bind: agent("decide"), "default": "ember", when: decidingWith(false) },
    { id: "vt-decide-off", section: "control", label: "Understand other ways while Ryoku Ember is off",
      detail: "Ryoku Ember is off in Ryoni under Settings › Models. Until it is on again, your own TypeSafe key answers in its place if you have one. The model gets your words and, for a click, the app, the window's title and the names of its buttons. With a TypeSafe key, a picture goes to TypeSafe to find something on the screen, also when OpenAI is chosen. With Off, no model is asked this way. Ryoku can still hand what you said to Ryoni; “Ask Ryoni” above decides that",
      keywords: ["decision model", "ember", "typesafe", "jev", "openai", "api key", "paraphrase", "understand"],
      control: "segmented", options: [
          { label: "Ryoku Ember", value: "ember" }, { label: "TypeSafe Jev", value: "jev" }, { label: "OpenAI", value: "openai" }, { label: "Off", value: "off" }
      ], bind: agent("decide"), "default": "ember", when: decidingWith(true) },
    { id: "vt-typesafe", section: "control", label: "Understand other ways of saying it",
      detail: "Only needed without Ryoku Ember. Adds a TypeSafe Jev key, kept in your keyring. Ryoku then sends what you say, with the names of the focused window's buttons, to TypeSafe to match it to a command in under a second, and a screenshot when an agent asks where something is on screen",
      keywords: ["typesafe", "jev", "decision model", "api key", "paraphrase", "understand"],
      control: "action", command: ["ryoku", "agent", "key", "set", "typesafe", "--ask"], actionText: "Add key", when: controlling },
    { id: "vt-typesafe-remove", section: "control", label: "Remove the TypeSafe key",
      detail: "Deletes it from your keyring. Voice control goes back to its own commands and Ryoni",
      keywords: ["typesafe", "jev", "api key", "remove", "forget"],
      control: "action", command: ["ryoku", "agent", "key", "clear", "typesafe"], actionText: "Remove", when: controlling, more: true },
    { id: "vt-keys-forget", section: "control", label: "Forget API keys",
      detail: "Deletes every key Ryoku kept for TypeSafe, OpenAI, Groq, xAI and ElevenLabs. Voice goes back to the models on this computer where it can",
      keywords: ["api key", "openai", "groq", "xai", "elevenlabs", "typesafe", "remove", "forget", "keyring"],
      control: "action", command: ["ryoku", "agent", "key", "clear", "all"], actionText: "Forget", more: true },

    { id: "ag-computer-use", section: "agents", label: "Let AI agents use this computer",
      detail: "Claude Code, Codex, Ryoni and other agents may look at the screen and use the mouse and keyboard. Moving your own mouse or pressing a key makes them wait, and Super+Ctrl+Escape stops them",
      keywords: ["computer use", "agent", "mcp", "claude", "codex", "omp", "automation", "screen", "mouse", "keyboard", "accessibility"],
      control: "toggle", bind: agent("computer-use"), "default": false },
    { id: "ag-web-apps", section: "agents", label: "Let agents read Electron and Chromium apps",
      detail: "Starts apps like Obsidian, Vesktop and Chromium with their controls listed, so agents press buttons instead of guessing from the screen. Those apps start a little slower and need a restart to notice",
      keywords: ["electron", "chromium", "chrome", "obsidian", "vesktop", "discord", "vs code", "accessibility", "force-renderer-accessibility", "computer use", "agent"],
      control: "toggle", bind: agent("web-apps"), "default": false, more: true },
    { id: "ag-terminals", section: "agents", label: "Let agents read and type in kitty",
      detail: "kitty windows opened after this let agents read the screen and, after you approve, type into them. Any program you run can then read your terminals",
      keywords: ["kitty", "terminal", "remote control", "shell", "console", "computer use", "agent"],
      control: "toggle", bind: agent("terminals"), "default": false, more: true },
    { id: "ag-resume", section: "agents", label: "Hand control back to agents",
      detail: "After Super+Ctrl+Escape, agents stay stopped until you resume them here",
      keywords: ["resume", "stop", "agent", "computer use", "escape"],
      control: "action", command: ["ryoku", "agent", "resume"], actionText: "Resume", more: true },

    { id: "vt-stt", section: "model", label: "Write speech down with",
      detail: "The model on this computer is free and private. OpenAI, Groq, xAI and ElevenLabs get each recording and use your own API key, asked for once and kept in your keyring. Live words and \u201cHey computer\u201d stay on this computer",
      keywords: ["speech to text", "stt", "transcribe", "whisper", "openai", "groq", "xai", "grok", "elevenlabs", "scribe", "api key", "cloud"],
      control: "picker", options: [
          { label: "This PC", value: "local" }, { label: "OpenAI", value: "openai" }, { label: "Groq", value: "groq" }, { label: "xAI", value: "xai" }, { label: "ElevenLabs", value: "elevenlabs" }
      ], bind: vt("stt"), "default": "local" },
    { id: "vt-device", section: "model", label: "Runs on",
      detail: "Automatic uses a supported GPU with a working Vulkan driver. CPU is available on every machine",
      keywords: ["gpu", "cpu", "vulkan", "cuda", "acceleration", "speed", "backend"],
      control: "segmented", options: [
          { label: "Automatic", value: "auto" }, { label: "CPU", value: "cpu" }, { label: "GPU", value: "gpu" }
      ], bind: vt("device"), "default": "auto" },

    model("parakeet-110m", "Parakeet 110M", "English only. Small and quick, 135 MB download", ["parakeet", "english", "small", "download"]),
    model("parakeet-v2", "Parakeet 0.6B", "English only. Clearly more accurate, still quick on a CPU", ["parakeet", "english", "accurate"]),
    model("parakeet-ultra", "Parakeet Ultra", "25 European languages, detected by itself", ["parakeet", "ultra", "european", "multilingual"]),
    model("gigaam-v4", "GigaAM v4", "Russian and English, 255 MB download", ["gigaam", "russian", "english", "download"]),
    model("whisper-turbo", "Whisper Large v3 Turbo", "About 100 languages, for anything outside Parakeet's set", ["whisper", "turbo", "multilingual", "languages"]),

    { id: "vt-source", section: "microphone", label: "Microphone",
      detail: "Leave it on the system default unless you dictate through a specific device",
      keywords: ["microphone", "input", "device", "headset", "mic"], control: "custom" },
    { id: "vt-mic-check", section: "microphone", label: "Check the microphone",
      detail: "Records three seconds and says whether your voice comes through clearly, too quiet or too loud",
      keywords: ["microphone", "mic", "test", "check", "level", "volume", "loud", "quiet", "noise", "clipping", "gain"],
      control: "custom", activatable: true },
    { id: "vt-language", section: "microphone", label: "Language hint",
      detail: "Empty lets the model decide. Parakeet 110M is English only; Ultra and Whisper cover more",
      keywords: ["language", "accent", "french", "german", "spanish"], control: "text", bind: vt("language"), "default": "" },
    { id: "vt-mode", section: "microphone", label: "How the words arrive",
      detail: "Paste is one clipboard step and never drops a character; typing sends each key",
      keywords: ["paste", "type", "clipboard", "keystrokes", "typing"],
      control: "segmented", options: [
          { label: "Paste", value: "paste" }, { label: "Type", value: "type" }
      ], bind: vt("mode"), "default": "paste" },
    { id: "vt-silence", section: "microphone", label: "Stop after silence",
      detail: "Milliseconds of quiet after you stop speaking. 0 keeps recording until you press the shortcut again",
      keywords: ["silence", "stop", "auto", "end", "quiet"],
      control: "stepper", min: 0, max: 8000, unit: "ms", bind: vt("silenceMs"), "default": 1500 },
    { id: "vt-max", section: "microphone", label: "Longest recording",
      detail: "The card's bar measures against this; recording stops on its own when it runs out",
      keywords: ["maximum", "length", "duration", "limit", "seconds"],
      control: "stepper", min: 10, max: 600, unit: "s", bind: vt("maxDurationSecs"), "default": 120 },
    { id: "vt-delay", section: "microphone", label: "Gap between keystrokes",
      detail: "Only used when words arrive by typing. A short gap keeps slow apps from dropping letters",
      keywords: ["delay", "keystroke", "speed", "typing"],
      control: "stepper", min: 0, max: 50, unit: "ms", bind: vt("typeDelayMs"), "default": 2,
      when: { bind: vt("mode"), is: ["type"] }, more: true },

    { id: "vt-remove", section: "engine", label: "Remove voice typing",
      detail: "Uninstalls the Ryoku engine. Your model choice and downloaded models stay on disk",
      keywords: ["uninstall", "remove", "engine", "package", "ryoku-dictation"], control: "custom", activatable: true }
];

// what the Voice control section shows it understands; each phrase is one the
// command list in ryoku agent voice matches as written
var examples = [
    { title: "Apps and windows", say: ["open Firefox", "switch to terminal", "workspace 3", "full screen", "close window"] },
    { title: "Click anything", say: ["show numbers", "click 3", "show grid", "click Save", "drag 3 to 7", "start tracking"] },
    { title: "The web", say: ["search for cats", "go to github.com", "tab 2", "go back", "scroll down"] },
    { title: "Sound and system", say: ["volume 40", "mute", "next song", "do not disturb on", "bluetooth off", "lock the screen"] },
    { title: "Words and keys", say: ["type hello there", "copy", "paste", "undo", "press control shift t"] }
];
var askExample = { title: "Anything else", say: ["ask Ryoni what is using my memory"] };

var related = ["shortcuts", "screen-capture"];
