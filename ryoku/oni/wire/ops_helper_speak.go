package wire

// Read aloud for Oni Helper. Oni speaks a text one sentence at a time: it
// splits the text into sentences, makes the sound of the next sentence
// while the current one plays, and plays each through the desktop's sound
// server. Nothing of it runs while nothing is read: the voice program and
// the player start for a reading and end with it.
//
// Voices come from four places, each an engine:
//
//   - piper (HelperEnginePiper): Piper voices that ship with Ryoku, found in
//     the system voice folders. One English voice is the default.
//   - piper with Local set: a Piper .onnx voice file the person added
//     (helper.voice.add), with its .onnx.json beside it.
//   - elevenlabs (HelperEngineElevenLabs): ElevenLabs voices, reached with
//     the key Kura holds in oni.helper.tts.elevenlabs.key.
//   - openai (HelperEngineOpenAI): any server that answers OpenAI's
//     /v1/audio/speech, reached with the key Kura holds in
//     oni.helper.tts.openai.key.
//
// A cloud key never reaches onid: Oni sends each request through Kura,
// which attaches the key the way its host binding says, exactly as it does
// for the Gate's providers. A key Kura holds but has not bound to the
// voice host reads "unbound", and the person binds it as for a Gate
// provider (ElevenLabs takes the key in the xi-api-key header, OpenAI as a
// bearer token).
const (
	// OpHelperSpeak starts reading a text aloud and returns its run at once;
	// progress follows on TopicHelperSpeak. A new reading stops the one
	// before it.
	OpHelperSpeak = "helper.speak"
	// OpHelperSpeakStop stops a reading; an empty Run stops whatever reads.
	OpHelperSpeakStop = "helper.speak.stop"
	// OpHelperVoices lists every voice Oni can read with, the read-aloud
	// settings in effect and the state of the cloud keys.
	OpHelperVoices = "helper.voices"
	// OpHelperVoiceAdd adds a Piper .onnx voice file the person picked.
	OpHelperVoiceAdd = "helper.voice.add"
	// OpHelperVoiceRemove forgets a voice the person added; the file stays.
	OpHelperVoiceRemove = "helper.voice.remove"

	// TopicHelperSpeak carries HelperSpeakEvent.
	TopicHelperSpeak = "helper_speak"
)

// HelperSpeakTextMax bounds the text one reading takes, in bytes.
const HelperSpeakTextMax = 200 << 10

// The settings under oni.helper.tts, as settings.patch takes them.
const (
	// SettingHelperTTSVoice is the voice id (HelperVoice.ID) read with; ""
	// is the default Piper voice.
	SettingHelperTTSVoice = "helper.tts.voice"
	// SettingHelperTTSSpeed is the reading speed, from HelperSpeedMin to
	// HelperSpeedMax; 1 is the voice's own pace.
	SettingHelperTTSSpeed = "helper.tts.speed"
	// SettingHelperTTSElevenLabsURL is the ElevenLabs address; "" is
	// HelperElevenLabsURL.
	SettingHelperTTSElevenLabsURL = "helper.tts.elevenlabs.url"
	// SettingHelperTTSElevenLabsKey is the Kura item that holds the
	// ElevenLabs key.
	SettingHelperTTSElevenLabsKey = "helper.tts.elevenlabs.key"
	// SettingHelperTTSElevenLabsModel is the ElevenLabs model id; "" is
	// HelperElevenLabsModel.
	SettingHelperTTSElevenLabsModel = "helper.tts.elevenlabs.model"
	// SettingHelperTTSOpenAIURL is the base address of the OpenAI-compatible
	// server, up to and with /v1; "" is HelperOpenAIURL.
	SettingHelperTTSOpenAIURL = "helper.tts.openai.url"
	// SettingHelperTTSOpenAIKey is the Kura item that holds the server's
	// key; "" sends no key, for a server on this machine that takes none.
	SettingHelperTTSOpenAIKey = "helper.tts.openai.key"
	// SettingHelperTTSOpenAIModel is the speech model; "" is
	// HelperOpenAIModel.
	SettingHelperTTSOpenAIModel = "helper.tts.openai.model"
	// SettingHelperTTSOpenAIVoices are the voice names the server takes;
	// empty is OpenAI's own voices.
	SettingHelperTTSOpenAIVoices = "helper.tts.openai.voices"
)

// The defaults of the read-aloud settings.
const (
	HelperSpeedMin        = 0.5
	HelperSpeedMax        = 2.0
	HelperElevenLabsURL   = "https://api.elevenlabs.io"
	HelperElevenLabsModel = "eleven_multilingual_v2"
	HelperOpenAIURL       = "https://api.openai.com/v1"
	HelperOpenAIModel     = "gpt-4o-mini-tts"
	// HelperLocalVoicesMax bounds the voice files a person may add.
	HelperLocalVoicesMax = 32
	// HelperOpenAIVoicesMax bounds SettingHelperTTSOpenAIVoices.
	HelperOpenAIVoicesMax = 64
)

// The engines a voice reads with.
const (
	HelperEnginePiper      = "piper"
	HelperEngineElevenLabs = "elevenlabs"
	HelperEngineOpenAI     = "openai"
)

// The kinds of HelperSpeakEvent.
const (
	HelperSpeakStart    = "start"
	HelperSpeakSentence = "sentence"
	HelperSpeakDone     = "done"
	HelperSpeakError    = "error"
)

// HelperTTSCloud is one cloud engine's settings.
type HelperTTSCloud struct {
	URL   string `json:"url"`
	Key   string `json:"key"`
	Model string `json:"model"`
	// Voices is used by openai only: the names the server takes.
	Voices []string `json:"voices,omitempty"`
}

// HelperTTSSettings is oni.helper.tts with every default filled in.
type HelperTTSSettings struct {
	Voice string  `json:"voice"`
	Speed float64 `json:"speed"`
	// LocalVoices are the full paths of the .onnx voices the person added;
	// helper.voice.add and helper.voice.remove change it.
	LocalVoices []string       `json:"localVoices"`
	ElevenLabs  HelperTTSCloud `json:"elevenlabs"`
	OpenAI      HelperTTSCloud `json:"openai"`
}

// HelperSpeakArgs is a text to read. Voice "" is the voice the settings
// name, and Speed 0 the speed they name. With Wait the call also sends
// each HelperSpeakEvent as an event named TopicHelperSpeak and returns
// when the reading ends; ending the call stops the reading.
type HelperSpeakArgs struct {
	Text  string  `json:"text"`
	Voice string  `json:"voice,omitempty"`
	Speed float64 `json:"speed,omitempty"`
	Wait  bool    `json:"wait,omitempty"`
}

// HelperSpeakResult names the reading.
type HelperSpeakResult struct {
	Run string `json:"run"`
}

// HelperSpeakStopArgs names the reading to stop; "" is any.
type HelperSpeakStopArgs struct {
	Run string `json:"run,omitempty"`
}

// HelperSpeakEvent is one step of a reading. Start opens it with the
// voice read with; sentence says sentence Index (from 0), which spans the
// text from Start to End, begins to play; done ends it, with Stopped when
// a stop or a newer reading cut it short; error ends it with the reason in
// words. Start and End count UTF-16 code units, as JavaScript and QML
// index a string.
type HelperSpeakEvent struct {
	Run     string `json:"run"`
	Kind    string `json:"kind"`
	Index   int    `json:"index"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
	Voice   string `json:"voice,omitempty"`
	Stopped bool   `json:"stopped,omitempty"`
	Error   string `json:"error,omitempty"`
}

// HelperVoice is one voice. ID is engine:name, as "piper:en_US-lessac-medium",
// "local:/full/path.onnx", "elevenlabs:<voice id>" or "openai:alloy".
// Installed says it can read now; Why says, when it cannot, what is
// missing. Sample is a sentence in the voice's language to read as a
// sample with helper.speak.
type HelperVoice struct {
	ID       string `json:"id"`
	Engine   string `json:"engine"`
	Name     string `json:"name"`
	Language string `json:"language"`
	// Local marks a voice file the person added; Path is that file.
	Local     bool   `json:"local,omitempty"`
	Path      string `json:"path,omitempty"`
	Installed bool   `json:"installed"`
	// Default marks the voice read with when the settings name none.
	Default bool   `json:"default,omitempty"`
	Sample  string `json:"sample"`
	Why     string `json:"why,omitempty"`
}

// HelperVoicesResult is every voice, the settings in effect, whether the
// Piper and player programs are present, and the state of each cloud key
// as the Gate reports a provider's: stored, locked, missing or unbound, or
// "" when no key is named.
type HelperVoicesResult struct {
	Voices        []HelperVoice     `json:"voices"`
	Settings      HelperTTSSettings `json:"settings"`
	Piper         bool              `json:"piper"`
	Player        bool              `json:"player"`
	ElevenLabsKey string            `json:"elevenlabsKey"`
	OpenAIKey     string            `json:"openaiKey"`
	// Errors are the cloud voice lists that could not be read, in words.
	Errors []string `json:"errors,omitempty"`
}

// HelperVoiceAddArgs is the full path of a Piper .onnx voice file.
type HelperVoiceAddArgs struct {
	Path string `json:"path"`
}

// HelperVoiceRemoveArgs names a voice the person added.
type HelperVoiceRemoveArgs struct {
	ID string `json:"id"`
}
