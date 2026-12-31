package main

import (
	"archive/tar"
	"bufio"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Dictation settings and models, for the Hub's Dictation page.
//
// The engine is `ryoku-dictate` (Ryoku's own, in ryoku/dictation). This file is
// the only writer of ~/.config/ryoku/dictation.conf and the model store: the
// page reads a snapshot, writes one key at a time, and the daemon picks the
// change up live over its socket.

// Path and file helpers shared by the Hub's writers. They lived beside the
// Voxtype backend this replaced.
func configHome() string {
	if b := os.Getenv("XDG_CONFIG_HOME"); b != "" {
		return b
	}
	return filepath.Join(os.Getenv("HOME"), ".config")
}

func dataHome() string {
	if b := os.Getenv("XDG_DATA_HOME"); b != "" {
		return b
	}
	return filepath.Join(os.Getenv("HOME"), ".local", "share")
}

func readFileString(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}

// piperVoiceInstalled reports a Piper voice under piper-voices in a data
// directory, where the shell looks for one to read answers with.
func piperVoiceInstalled() bool {
	for _, icons := range iconSearchDirs() {
		if found, _ := filepath.Glob(filepath.Join(filepath.Dir(icons), "piper-voices", "*.onnx")); len(found) > 0 {
			return true
		}
	}
	return false
}

func onPath(bin string) bool {
	_, err := exec.LookPath(bin)
	return err == nil
}

const dictationConfHeader = "# Ryoku dictation. Edited by Settings > Dictation; the daemon reads this file."

type dictationModel struct {
	ID        string                 `json:"id"`
	Label     string                 `json:"label"`
	Detail    string                 `json:"detail"`
	Language  string                 `json:"language"`
	WER       string                 `json:"wer"`
	Size      string                 `json:"size"`
	SizeBytes int64                  `json:"sizeBytes"`
	Licence   string                 `json:"licence"`
	Removable bool                   `json:"removable"`
	Installed bool                   `json:"installed"`
	Path      string                 `json:"path"`
	URL       string                 `json:"-"`
	SHA256    string                 `json:"-"`
	File      string                 `json:"-"`
	Gzip      bool                   `json:"-"`
	Files     []dictationModelFile   `json:"-"`
	Runtime   *dictationModelRuntime `json:"-"`
}

type dictationModelFile struct {
	File      string
	URL       string
	SHA256    string
	SizeBytes int64
}

type dictationModelRuntime struct {
	Archive dictationModelFile
	Files   []dictationModelFile
}

type dictationSource struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Default     bool   `json:"default"`
}

// a configured model that is not one of the catalogue's files: the engine
// still loads it, so the page shows it instead of claiming nothing is chosen
type dictationCustomModel struct {
	Path    string `json:"path"`
	File    string `json:"file"`
	Present bool   `json:"present"`
}

type dictationSnapshot struct {
	Enabled     bool   `json:"enabled"`
	Source      string `json:"source"`
	Model       string `json:"model"`
	Device      string `json:"device"`
	Language    string `json:"language"`
	Mode        string `json:"mode"`
	MaxDuration int    `json:"maxDurationSecs"`
	SilenceMs   int    `json:"silenceMs"`
	SilenceDb   int    `json:"silenceDb"`
	TypeDelayMs int    `json:"typeDelayMs"`
	// what Super+` does: "type" for voice typing, "control" for voice commands,
	// whether commands Ryoku does not know go to Ryoni, whether it keeps
	// listening for a moment after it answers, and whether it listens for the
	// wake word without the shortcut
	Action   string `json:"action"`
	AskRyoni bool   `json:"askRyoni"`
	FollowUp bool   `json:"followUp"`
	Wake     bool   `json:"wake"`
	// whether "comma", "new line" and "scratch that" become marks and keys
	SpokenPunctuation bool `json:"spokenPunctuation"`
	Engine            bool `json:"engine"`
	// whether answers are read aloud, and whether anything here can read
	Speak      bool `json:"speak"`
	SpeakReady bool `json:"speakReady"`
	// who writes speech down and who reads answers: this computer, or a
	// hosted model by API key through `ryoku agent speech`
	Stt string `json:"stt"`
	Tts string `json:"tts"`
	// whether the engine package can be installed here, and why not: dictation
	// ships from the Ryoku repository on every edition, so this is a repository
	// question rather than an AUR one
	PackageAvailable bool   `json:"packageAvailable"`
	PackageReason    string `json:"packageReason"`
	GPU              string `json:"gpu"`
	Backends         string `json:"backends"`
	ActiveModel      string `json:"activeModel"`
	// the compute backend the running daemon reports, e.g. "Vulkan0" or "CPU"
	ActiveBackend string                `json:"activeBackend"`
	Running       bool                  `json:"running"`
	State         string                `json:"state"`
	CustomModel   *dictationCustomModel `json:"customModel"`
	Models        []dictationModel      `json:"models"`
	Sources       []dictationSource     `json:"sources"`
}

func dictationConfPath() string {
	return filepath.Join(configHome(), "ryoku", "dictation.conf")
}

func dictationModelsDir() string {
	return filepath.Join(dataHome(), "ryoku", "dictation", "models")
}

func dictationSystemModelsDir() string {
	return filepath.Join(orDefault(os.Getenv("RYOKU_DICTATION_PREFIX"), "/"), "usr", "share", "ryoku", "dictation", "models")
}

// The catalogue is pinned: a model is a known file with a known hash, not a
// name to look up at runtime. WER values use LibriSpeech test-clean. GGUF
// figures use Q8_0; Peel uses its pinned int8 ONNX model and sherpa CPU path.
func dictationCatalogue() []dictationModel {
	models := []dictationModel{
		{
			ID: "parakeet-110m", Label: "Parakeet 110M", Language: "English",
			Detail: "Small, quick, and accurate enough for everyday English dictation.",
			WER:    "2.43%", Size: "135 MB", SizeBytes: 135373280, Licence: "CC-BY-4.0",
			URL:    "https://huggingface.co/handy-computer/parakeet-tdt_ctc-110m-gguf/resolve/main/parakeet-tdt_ctc-110m-Q8_0.gguf",
			SHA256: "7dd44c74a331d788a4e5f8b16913b3feb29ced22cf5613aad0e0f6cd30516296",
			File:   "parakeet-tdt_ctc-110m-Q8_0.gguf",
		},
		{
			ID: "parakeet-v2", Label: "Parakeet 0.6B", Language: "English",
			Detail: "Markedly more accurate on English, still quick on a CPU. The everyday upgrade.",
			WER:    "1.69%", Size: "730 MB", SizeBytes: 729574912, Licence: "CC-BY-4.0",
			URL:    "https://huggingface.co/handy-computer/parakeet-tdt-0.6b-v2-gguf/resolve/main/parakeet-tdt-0.6b-v2-Q8_0.gguf",
			SHA256: "f0d0e99cebb6d3b83f1f7069b82b5d3c2e39a54545b0da039cb4bafd9c4e5caa",
			File:   "parakeet-tdt-0.6b-v2-Q8_0.gguf",
		},
		{
			ID: "parakeet-ultra", Label: "Parakeet Ultra", Language: "25 European languages",
			Detail: "Detects the language itself. The right choice when you dictate in more than English.",
			WER:    "1.80%", Size: "740 MB", SizeBytes: 740363168, Licence: "CC-BY-4.0",
			URL:    "https://huggingface.co/handy-computer/parakeet-ultra-gguf/resolve/main/parakeet-ultra-Q8_0.gguf",
			SHA256: "007a59761e9258779f189df396b50d12b83bb5b79e66df4b955c230d2f2a0a59",
			File:   "parakeet-ultra-Q8_0.gguf",
		},
		{
			ID: "gigaam-v4", Label: "GigaAM v4", Language: "Russian and English",
			Detail: "The most accurate choice for Russian, and it handles English too.",
			WER:    "2.05%", Size: "255 MB", SizeBytes: 255076352, Licence: "MIT",
			URL:    "https://huggingface.co/handy-computer/gigaam-v4-e2e-rnnt-gguf/resolve/main/gigaam-v4-e2e-rnnt-Q8_0.gguf",
			SHA256: "debd6179b9948beba5c60c0944285e577f732610dd50dee1233884e4b46e3e29",
			File:   "gigaam-v4-e2e-rnnt-Q8_0.gguf",
		},
		{
			ID: "whisper-turbo", Label: "Whisper Large v3 Turbo", Language: "About 100 languages",
			Detail: "Whisper's wide language coverage for anything outside Parakeet's set.",
			WER:    "2.01%", Size: "886 MB", SizeBytes: 886381728, Licence: "MIT",
			URL:    "https://huggingface.co/handy-computer/whisper-large-v3-turbo-gguf/resolve/main/whisper-large-v3-turbo-Q8_0.gguf",
			SHA256: "257aa7ec9121c22c167d5e2c49e3e76b4ba0e6e27ebc13074eba0a80f8190220",
			File:   "whisper-large-v3-turbo-Q8_0.gguf",
		},
	}
	models = append(models, dictationModel{
		ID: "peel-listen-1", Label: "Peel Listen 1", Language: "English",
		Detail: "Compact English-only speech recognition. Its CPU runtime downloads when selected.",
		WER:    "2.55%", Size: "57 MB download", SizeBytes: 56792063, Licence: "Apache-2.0", File: "peel-listen-1-46mb",
		Files: peelListenModelFiles(), Runtime: peelListenRuntime(),
	})
	// TinyASR's pinned upstream packs cover all 75 languages in 36 packs. The
	// gzipped downloads are verified before they are expanded to the .tzf files
	// that the engine opens. Keep the upstream hashes and sizes here so menu
	// inventory never trusts a mutable remote catalogue.
	for _, pack := range tinyASRPacks {
		models = append(models, dictationModel{
			ID: "tinyasr-" + pack.file, Label: "TinyASR · " + pack.languages,
			Language: pack.languages, Detail: "Small multilingual on-device model. Language is detected automatically.",
			Size: fmt.Sprintf("%.0f MB", float64(pack.size)/1_000_000), SizeBytes: pack.size,
			Licence: "Apache-2.0", URL: "https://huggingface.co/TelegramMessenger/TinyASR/resolve/444b8ff/models/" + pack.file + ".tzf.gz",
			SHA256: pack.sha256, File: pack.file + ".tzf", Gzip: true,
		})
	}
	return models
}

func peelListenModelFiles() []dictationModelFile {
	const base = "https://huggingface.co/BananaPeelLabs/peel-listen-1/resolve/e0b0d515b74bdc63f7ca8dd63a95493038d35392/"
	return []dictationModelFile{
		{File: "encoder.int8.onnx", URL: base + "46mb/encoder.int8.onnx", SHA256: "94665f39ec3bd5b4d25e01e2054250539d0ec85cf265872dc2a5ae8f68b8c9cd", SizeBytes: 44590377},
		{File: "decoder.int8.onnx", URL: base + "46mb/decoder.int8.onnx", SHA256: "f53683efaa6e639af378234700859c0d3066d7ed769ca6fab170282b6ed5215d", SizeBytes: 1217088},
		{File: "joiner.int8.onnx", URL: base + "46mb/joiner.int8.onnx", SHA256: "da05c1ba57f9959ff00f2460be7afda188c166d40380ffa6e7901536310c46ae", SizeBytes: 162913},
		{File: "tokens.txt", URL: base + "46mb/tokens.txt", SHA256: "a238b7a0fa67aa6be998ca13dd129d69c50639970583e32232dd149e5448210a", SizeBytes: 5180},
		{File: "bpe.vocab", URL: base + "bpe.vocab", SHA256: "61b1d1041920f2c48a351a62775aa03170a90dc1ba1ccbc5da600a8ea94863b1", SizeBytes: 12576},
		{File: "low-memory.cfg", URL: base + "low-memory.cfg", SHA256: "bb0501c263af84372a9f859cea1e24ce53ed53961c05002de341c54c8b2520bd", SizeBytes: 39},
	}
}

func peelListenRuntime() *dictationModelRuntime {
	const base = "https://github.com/k2-fsa/sherpa-onnx/releases/download/v2.0.4/sherpa-onnx-v2.0.4-linux-x64-shared-lib.tar.bz2"
	return &dictationModelRuntime{
		Archive: dictationModelFile{File: "sherpa-onnx-runtime.tar.bz2", URL: base,
			SHA256: "aa6c181dc00285bb56ad0c9d7dcce77e536d44e265f96cb87da29cc8761ab242", SizeBytes: 10803890},
		Files: []dictationModelFile{
			{File: "libonnxruntime.so", SHA256: "4b3607aebd1784b26b6f9b20e4bd974c7ab8287043e4d095cb7d2cb40b5e566e", SizeBytes: 27026609},
			{File: "libsherpa-onnx-c-api.so", SHA256: "601cc50a4d8c53db858e150dd2377b64a2be9016ce805b8acbfc54e1d47134e7", SizeBytes: 8088856},
		},
	}
}

func dictationRequiresCPU(model string) bool {
	return strings.HasSuffix(model, ".tzf") || filepath.Base(filepath.Clean(model)) == "peel-listen-1-46mb"
}

type tinyASRPack struct {
	file, languages, sha256 string
	size                    int64
}

var tinyASRPacks = []tinyASRPack{
	{"am", "Amharic", "51a75b6df8bdc1b1d220015c5a9849499dfe63b8e1c59b7e9d4fa5777f6bb827", 36730123},
	{"ar", "Arabic", "ab77dcb6a17fd2b4b0d0ecf1534f6b1147ab28dbabcd6e5a4c4340bdd5eeb4e3", 31288180},
	{"be", "Belarusian", "550c75a2e67f7d9a8f9a294a30d174ea3d4e6823035ce7905581f034c406f744", 36771925},
	{"bg-sr-hr-bs-sl-mk", "Bulgarian · Serbian · Croatian · Bosnian · Slovenian · Macedonian", "5a0818f88129b4ca15a6e5684901329a056661d9b8b8025d69ac8bb242d9d189", 36792910},
	{"bn", "Bengali", "acf676cdf33b97072f83224a5af7af105f1a4d86d7e448b6a4afc5d387cba791", 35834382},
	{"el", "Greek", "d3f8672c1908d2bcc34c92ee33b32ea89deea0c0e94559b923d5b4a7f3cc2361", 35845004},
	{"en-es-it-pt", "English · Spanish · Italian · Portuguese", "7f2dcfcf16abd076769291aff538afa48ae08697c1ec69b90c7b9896f28b2e20", 32201841},
	{"en-fa", "English · Persian", "026ec5da9f9eede7619f2c18e1fe2766a389dd6368f998572d2edc7cb9e36411", 30111631},
	{"en-km", "English · Khmer", "3c967ecf85208ef859f8610084df306b844f01a82f072aeda1413f960774d590", 30127841},
	{"en-ru-uk", "English · Russian · Ukrainian", "5215d4e6c90b9c119f1267862d83833ba5b6ea9c28c5df4ebefe4265e26f2f53", 33400935},
	{"fa", "Persian", "88dce8f9af55e337f325834222808017fe5764a35e5a8ac52375b4779808e71f", 35815690},
	{"fr-de", "French · German", "bad824503ae2250abab9004e36e863746e540209e01200a2294314e185a6b226", 32274593},
	{"gu-bn-pa-si-or-as", "Gujarati · Bengali · Punjabi · Sinhala · Odia · Assamese", "5199fb8981ed019731d7baa1b078043607814b9c10ee76f0ef741a4583d9c83d", 38290793},
	{"he", "Hebrew", "dcda824d137c690816796803af6dfccaab82beb3a1d9387e446803b12aa2d365", 37799563},
	{"hi-mr-ur", "Hindi · Marathi · Urdu", "e3e961db0dfb0fc7508b70015280a1e7aae97d5a458840ca08b7d475e59a94ed", 31845582},
	{"hu-fi-et", "Hungarian · Finnish · Estonian", "1a9748a89206e1dd0d34111d36e9c26e6ce81118da9258287601adcaaebca353", 37774766},
	{"id-ms", "Indonesian · Malay", "5f4dc3a9a59b4ffbac3dfcef3cbd487c1859cb3967f38c1400e7a85230ae7eac", 31307736},
	{"ja", "Japanese", "a45ae9ceefd835f445129186d305162ee40a2c7603b2c8bd762e4a51cbb303d7", 38764152},
	{"ka-hy", "Georgian · Armenian", "28977ea8f4dae34968e1bc8f717dc8c34773fdbad97e5991c4fa369e22e5d73b", 36813389},
	{"kk-ky", "Kazakh · Kyrgyz", "9af0bc3bb49824d7c5e02a9f81118b19d5d8984af75479a8ab18e8e0ccc7bd12", 37766858},
	{"ko", "Korean", "90628502ceb88b0d06f7d47a0d01f2a2c5be7ff5df940050c8a58837396a24f0", 37771646},
	{"ku", "Kurdish", "142e1985f19571e75761fecd7d40d27d67f6c21090e4245cdebbb28205b08ae8", 36787158},
	{"lt-lv", "Lithuanian · Latvian", "908d833e27a77289c20ff114b9567e45836d33eb7b79af037df649906b7d6991", 36807639},
	{"mn", "Mongolian", "4ad0c074a4996f2e7de27a96504b5967fb53dc218b1c701c7c7b34d87f50f295", 36715471},
	{"my", "Burmese", "d0deec7b8c745e5f66424c3b98e745d300b0c5f881372a040216dfcbdffda7ce", 35838550},
	{"nl-sv-no-da-is-af", "Dutch · Swedish · Norwegian · Danish · Icelandic · Afrikaans", "f3953e13b986071c11fc333ae6d9ca973fc0a67e9364fb5203e4ac7082e8d234", 38278216},
	{"pl-cs-sk", "Polish · Czech · Slovak", "66ecf9a7b787e9dc77e8b1eb56357e38f309101ea8c531825b34961f8da891fd", 31813763},
	{"ro-sq", "Romanian · Albanian", "3ded1e7a2330cf38ebabbf1521d90f91ab6f3c32fbf01be009910fc190546d91", 36809390},
	{"ta-te-kn-ml", "Tamil · Telugu · Kannada · Malayalam", "650a602c38c3472f0edc7aed79419fa059dc1b8887dc2e49e2333503add04853", 38749394},
	{"tg", "Tajik", "362f72d70df36b7c7dfeb78b440165d2c3035468dcb39eed0997aa371ebe2f69", 36742394},
	{"th-lo", "Thai · Lao", "0293cfe94a3a344c308365e348570427d6436f7bcc737da961d69eedc4c2b7d8", 36804870},
	{"tk", "Turkmen", "17c8a03f92f6a80f3d20536fea81b685b8fe801f7b2226c767cf0f27fb27c967", 36778359},
	{"tr-az", "Turkish · Azerbaijani", "8c24de3262e4615cb0734a32be7ebf9e48eaddf60d9a9bfd4f95d16bb0691a78", 31313496},
	{"tt-ba", "Tatar · Bashkir", "3417ec872ce7cd9fff0935534a01d788d05b66d5c3e1b6c84f2b46d020442052", 37754681},
	{"uz", "Uzbek", "28593eb4d94907077162a508c3953913e25ee1ae7e1c49888812e86e4a955546", 34192838},
	{"vi", "Vietnamese", "57435cb0ccc03aabd571b15fe550dcb5474f7abc75d4e7f541aaa7d5cf6d25fe", 36794068},
	{"yue", "Cantonese", "8e7cce5aed5c546930259bb7f0eb5073b72194c2a403775b5b30e00c32fec29e", 39728127},
	{"zh", "Chinese", "533cd1ccf30fc6f4e0308dfa81f80f0323bacc51a927c1850a24e7a8e176bb59", 37248428},
}

func runDictation(args []string) error {
	if len(args) == 0 {
		return errors.New("dictation needs get|set|models|install|remove|mic-check")
	}
	switch args[0] {
	case "get":
		return dictationGet()
	case "set":
		if len(args) < 2 {
			return errors.New("dictation set needs a JSON argument")
		}
		return dictationSet(args[1])
	case "models":
		return dictationModels()
	case "install":
		if len(args) < 2 {
			return errors.New("dictation install needs a model id")
		}
		return dictationInstall(args[1])
	case "remove":
		if len(args) < 2 {
			return errors.New("dictation remove needs a model id")
		}
		return dictationRemove(args[1])
	case "mic-check":
		return dictationMicCheck()
	default:
		return fmt.Errorf("unknown dictation command: %s", args[0])
	}
}

func dictationValues() map[string]string {
	values := map[string]string{}
	for _, line := range strings.Split(readFileString(dictationConfPath()), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		values[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return values
}

func dictationInt(values map[string]string, key string, fallback int) int {
	if parsed, err := strconv.Atoi(values[key]); err == nil {
		return parsed
	}
	return fallback
}

func dictationModelInventory(configured string) []dictationModel {
	models := dictationCatalogue()
	userDir, systemDir := dictationModelsDir(), dictationSystemModelsDir()
	configuredName := filepath.Base(configured)
	for i := range models {
		owned := filepath.Join(userDir, models[i].File)
		path := owned
		installed := fileExists(path)
		if !installed {
			path = filepath.Join(systemDir, models[i].File)
			installed = fileExists(path)
		}
		if configuredName == models[i].File && fileExists(configured) {
			path, installed = configured, true
		}
		if installed {
			models[i].Path = path
			models[i].Installed = true
			models[i].Removable = filepath.Clean(path) == owned
		}
	}
	return models
}

func dictationCustomFor(configured string, models []dictationModel) *dictationCustomModel {
	if configured == "" {
		return nil
	}
	clean := filepath.Clean(configured)
	for _, m := range models {
		if m.Installed && filepath.Clean(m.Path) == clean {
			return nil
		}
	}
	return &dictationCustomModel{Path: configured, File: filepath.Base(clean), Present: fileExists(configured)}
}

func dictationGet() error {
	values := dictationValues()
	engine := dictationEnginePath()

	snapshot := dictationSnapshot{
		Enabled:           values["enabled"] == "true" || values["enabled"] == "1" || values["enabled"] == "yes" || values["enabled"] == "on",
		Source:            values["source"],
		Model:             values["model"],
		Device:            orDefault(values["device"], "auto"),
		Language:          values["language"],
		Mode:              orDefault(values["mode"], "paste"),
		MaxDuration:       dictationInt(values, "max_duration_secs", 120),
		SilenceMs:         dictationInt(values, "silence_ms", 1500),
		SilenceDb:         dictationInt(values, "silence_db", -45),
		TypeDelayMs:       dictationInt(values, "type_delay_ms", 2),
		Action:            orDefault(values["action"], "type"),
		AskRyoni:          values["ask_ryoni"] != "false",
		FollowUp:          values["follow_up"] == "true",
		Wake:              values["wake"] == "true",
		SpokenPunctuation: values["spoken_punctuation"] == "true",
		Engine:            engine != "",
		Speak:             values["speak"] == "true",
		Stt:               orDefault(values["stt"], "local"),
		Tts:               orDefault(values["tts"], "piper"),
		SpeakReady:        onPath("espeak-ng") || onPath("piper-tts") && onPath("pw-play") && piperVoiceInstalled(),
		Models:            dictationModelInventory(values["model"]),
		Sources:           dictationSources(),
	}
	var resolvedModel string
	snapshot.Backends, snapshot.GPU, resolvedModel = dictationEngineConfig(engine)
	if snapshot.Model == "" {
		snapshot.Model = resolvedModel
	}
	snapshot.PackageAvailable, snapshot.PackageReason = dictationPackageAvailability()
	snapshot.ActiveModel, snapshot.State, snapshot.Running, snapshot.ActiveBackend = dictationStatus()
	snapshot.CustomModel = dictationCustomFor(snapshot.Model, snapshot.Models)
	body, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func dictationEnginePath() string {
	system := filepath.Join(orDefault(os.Getenv("RYOKU_DICTATION_PREFIX"), "/"), "usr", "bin", "ryoku-dictate")
	if fileExists(system) {
		return system
	}
	path, _ := exec.LookPath("ryoku-dictate")
	return path
}

func dictationEngineConfig(engine string) (backends, gpu, model string) {
	out, err := exec.Command(engine, "--print-config").Output()
	if err != nil {
		return "cpu", "none", ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "backend=") {
			backends = strings.TrimSpace(strings.TrimPrefix(line, "backend="))
		} else if strings.HasPrefix(line, "model=") {
			model = strings.TrimSpace(strings.TrimPrefix(line, "model="))
		}
	}
	backends = orDefault(backends, "cpu")
	for _, candidate := range []string{"vulkan", "cuda", "rocm"} {
		if strings.Contains(backends, candidate) {
			return backends, candidate, model
		}
	}
	return backends, "none", model
}

// dictationMicCheck records three seconds from the microphone voice typing
// listens to and says whether speech would reach the engine. Nothing is kept.
func dictationMicCheck() error {
	args := []string{"--raw", "--rate", "16000", "--channels", "1", "--format", "s16"}
	if source := dictationValues()["source"]; source != "" {
		args = append(args, "--target", source)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "pw-record", append(args, "-")...).Output()
	if len(out) < 16000 {
		if err == nil {
			err = errors.New("no sound came back")
		}
		return fmt.Errorf("could not record from the microphone: %w", err)
	}
	return json.NewEncoder(os.Stdout).Encode(micLevel(out))
}

type micResult struct {
	Verdict string `json:"verdict"`
	// the loudest tenth of the 100 ms windows, and how far it stands above
	// the quietest tenth, in dB
	VoiceDb float64 `json:"voiceDb"`
	AboveDb float64 `json:"aboveDb"`
	// percent of samples at full scale
	Clipped float64 `json:"clipped"`
}

// micLevel judges raw 16-bit mono samples in 100 ms windows, so a single click
// cannot pass for a voice. Measured on a laptop mic: silence put the loudest
// and quietest tenths 2 to 4 dB apart, a read sentence 13 dB, and 60 dB of
// boost clipped a fifth of all samples.
func micLevel(raw []byte) micResult {
	const window = 1600
	var windows []float64
	var clipped, n int
	var sum, total float64
	for i := 0; i+1 < len(raw); i += 2 {
		s := float64(int16(binary.LittleEndian.Uint16(raw[i:])))
		if s >= 32700 || s <= -32700 {
			clipped++
		}
		sum += s * s
		total += s * s
		if n++; n%window == 0 {
			windows = append(windows, decibels(math.Sqrt(sum/window)))
			sum = 0
		}
	}
	if len(windows) == 0 {
		return micResult{Verdict: "silent", VoiceDb: -96}
	}
	slices.Sort(windows)
	floor, voice := windows[len(windows)/10], windows[len(windows)-1-len(windows)/10]
	r := micResult{VoiceDb: math.Round(voice*10) / 10, AboveDb: math.Round((voice-floor)*10) / 10,
		Clipped: math.Round(1000*float64(clipped)/float64(n)) / 10}
	switch {
	case r.Clipped > 0.5 || math.Sqrt(total/float64(n)) > 0.25*32768:
		r.Verdict = "loud"
	case voice < -55:
		r.Verdict = "silent"
	case voice < -35:
		r.Verdict = "quiet"
	case voice-floor < 8:
		r.Verdict = "unclear"
	default:
		r.Verdict = "ok"
	}
	return r
}

func decibels(rms float64) float64 { return 20 * math.Log10(max(rms, 1)/32768) }

func dictationSources() []dictationSource {
	out, err := exec.Command("pactl", "list", "short", "sources").Output()
	if err != nil {
		return nil
	}
	def, _ := exec.Command("pactl", "get-default-source").Output()
	defaultName := strings.TrimSpace(string(def))
	var sources []dictationSource
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) < 2 {
			continue
		}
		name := fields[1]
		if strings.HasSuffix(name, ".monitor") {
			continue
		}
		description := strings.TrimSpace(strings.Join(fields[2:], " "))
		if description == "" {
			description = name
		}
		sources = append(sources, dictationSource{
			Name:        name,
			Description: description,
			Default:     name == defaultName,
		})
	}
	return sources
}

// dictationPackageAvailability asks the host seam whether the engine can be
// installed here, so the page can say why it cannot rather than offering a
// button that fails.
func dictationPackageAvailability() (bool, string) {
	// "available" is a repository question and "installed" is a local one: a dev
	// box runs the checkout and has the package installed without the [ryoku]
	// repo synced, and either way the page may offer install or remove.
	if exec.Command("ryoku-host", "pkg", "available", "ryoku-dictation").Run() == nil ||
		exec.Command("ryoku-host", "pkg", "installed", "ryoku-dictation").Run() == nil {
		return true, ""
	}
	out, err := exec.Command("ryoku-host", "pkg", "why", "ryoku-dictation").Output()
	if err != nil {
		return false, ""
	}
	reason, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return false, strings.TrimSpace(reason)
}

func dictationStatus() (model, state string, running bool, backend string) {
	conn, err := net.DialTimeout("unix", dictationSocketPath(), 300*time.Millisecond)
	if err != nil {
		return "", "stopped", false, ""
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	if _, err := conn.Write([]byte("status\n")); err != nil {
		return "", "stopped", false, ""
	}
	buffer := make([]byte, 4096)
	n, _ := conn.Read(buffer)
	for _, line := range strings.Split(string(buffer[:n]), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok {
			continue
		}
		switch key {
		case "model":
			model = value
		case "state":
			state = value
		case "backend":
			backend = value
		}
	}
	return model, orDefault(state, "stopped"), true, backend
}

func dictationSocketPath() string {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		runtime = os.TempDir()
	}
	return filepath.Join(runtime, "ryoku-dictate.sock")
}

// dictationNotify pushes a changed key to a running daemon. A stopped daemon
// reads the file when it next starts, so a failure here is not an error.
func dictationNotify(line string) {
	conn, err := net.DialTimeout("unix", dictationSocketPath(), 300*time.Millisecond)
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	if _, err := conn.Write([]byte(line + "\n")); err != nil {
		return
	}
	reader := bufio.NewScanner(conn)
	for reader.Scan() {
		if reply := reader.Text(); reply == "ok" || strings.HasPrefix(reply, "error ") {
			return
		}
	}
}

func dictationSet(raw string) error {
	var update struct {
		Enabled           *bool   `json:"enabled"`
		Source            *string `json:"source"`
		Model             *string `json:"model"`
		Device            *string `json:"device"`
		Language          *string `json:"language"`
		Mode              *string `json:"mode"`
		MaxDuration       *int    `json:"maxDurationSecs"`
		SilenceMs         *int    `json:"silenceMs"`
		SilenceDb         *int    `json:"silenceDb"`
		TypeDelayMs       *int    `json:"typeDelayMs"`
		Action            *string `json:"action"`
		AskRyoni          *bool   `json:"askRyoni"`
		FollowUp          *bool   `json:"followUp"`
		Wake              *bool   `json:"wake"`
		Speak             *bool   `json:"speak"`
		SpokenPunctuation *bool   `json:"spokenPunctuation"`
		Stt               *string `json:"stt"`
		Tts               *string `json:"tts"`
	}
	if err := json.Unmarshal([]byte(raw), &update); err != nil {
		return err
	}

	changes := map[string]string{}
	if update.Enabled != nil {
		changes["enabled"] = strconv.FormatBool(*update.Enabled)
	}
	if update.Source != nil {
		changes["source"] = *update.Source
	}
	if update.Model != nil {
		device := orDefault(dictationValues()["device"], "auto")
		if update.Device != nil {
			device = *update.Device
		}
		if dictationRequiresCPU(*update.Model) && device == "gpu" {
			return errors.New("this model runs on the CPU; choose Auto or CPU before selecting it")
		}
		changes["model"] = *update.Model
	}
	if update.Device != nil {
		if *update.Device != "auto" && *update.Device != "cpu" && *update.Device != "gpu" {
			return errors.New("device must be auto, cpu or gpu")
		}
		if *update.Device == "gpu" {
			if dictationRequiresCPU(dictationValues()["model"]) {
				return errors.New("this model runs on the CPU; choose Auto or CPU")
			}
			if _, gpu, _ := dictationEngineConfig(dictationEnginePath()); gpu == "none" {
				return errors.New("GPU dictation is unavailable on this machine; a working Vulkan driver and GPU backend are required")
			}
		}
		changes["device"] = *update.Device
	}
	if update.Language != nil {
		changes["language"] = *update.Language
	}
	if update.Mode != nil {
		if *update.Mode != "paste" && *update.Mode != "type" {
			return errors.New("mode must be paste or type")
		}
		changes["mode"] = *update.Mode
	}
	if update.MaxDuration != nil {
		changes["max_duration_secs"] = strconv.Itoa(*update.MaxDuration)
	}
	if update.SilenceMs != nil {
		changes["silence_ms"] = strconv.Itoa(*update.SilenceMs)
	}
	if update.SilenceDb != nil {
		changes["silence_db"] = strconv.Itoa(*update.SilenceDb)
	}
	if update.TypeDelayMs != nil {
		changes["type_delay_ms"] = strconv.Itoa(*update.TypeDelayMs)
	}
	if update.Action != nil {
		if *update.Action != "type" && *update.Action != "control" {
			return errors.New("action must be type or control")
		}
		changes["action"] = *update.Action
	}
	if update.AskRyoni != nil {
		changes["ask_ryoni"] = strconv.FormatBool(*update.AskRyoni)
	}
	if update.FollowUp != nil {
		changes["follow_up"] = strconv.FormatBool(*update.FollowUp)
	}
	if update.SpokenPunctuation != nil {
		changes["spoken_punctuation"] = strconv.FormatBool(*update.SpokenPunctuation)
	}
	if update.Wake != nil {
		changes["wake"] = strconv.FormatBool(*update.Wake)
	}
	if update.Speak != nil {
		changes["speak"] = strconv.FormatBool(*update.Speak)
	}
	for key, pick := range map[string]struct {
		value   *string
		allowed []string
	}{"stt": {update.Stt, []string{"local", "openai", "groq", "xai", "elevenlabs"}}, "tts": {update.Tts, []string{"piper", "openai", "elevenlabs", "xai"}}} {
		if pick.value == nil {
			continue
		}
		if !slices.Contains(pick.allowed, *pick.value) {
			return fmt.Errorf("%s must be one of %s", key, strings.Join(pick.allowed, ", "))
		}
		changes[key] = *pick.value
		askForKey(*pick.value)
	}
	if err := dictationWriteConf(changes); err != nil {
		return err
	}

	live := []string{"enabled", "device", "mode", "language", "model"}
	for _, key := range live {
		if value, ok := changes[key]; ok {
			dictationNotify("set " + key + " " + orDefault(value, "auto"))
		}
	}
	if update.Enabled != nil {
		_ = daemonCall("dictation.status", nil, nil)
	}
	return dictationGet()
}

// dictationWriteConf edits the settings file in place: a changed key keeps its
// line, a new key is appended, and every comment and unknown key survives.
func dictationWriteConf(changes map[string]string) error {
	path := dictationConfPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	seen := map[string]bool{}
	var lines []string
	existing := readFileString(path)
	if strings.TrimSpace(existing) == "" {
		lines = append(lines, dictationConfHeader)
	} else {
		lines = strings.Split(strings.TrimSuffix(existing, "\n"), "\n")
	}
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		key, _, ok := strings.Cut(trimmed, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if value, changing := changes[key]; changing {
			lines[i] = key + "=" + value
			seen[key] = true
		}
	}
	for key, value := range changes {
		if !seen[key] {
			lines = append(lines, key+"="+value)
		}
	}
	body := strings.Join(lines, "\n") + "\n"
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(body), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func dictationSelectModel(path, device string) error {
	changes := map[string]string{"model": path}
	if device != "" {
		changes["device"] = device
	}
	if err := dictationWriteConf(changes); err != nil {
		return err
	}
	// Change the device first: a running daemon unloads its model on device
	// changes, and must see TinyASR's CPU requirement before the new path.
	if device != "" {
		dictationNotify("set device " + device)
	}
	dictationNotify("set model " + path)
	return nil
}

func dictationModels() error {
	models := dictationModelInventory(dictationValues()["model"])
	body, err := json.Marshal(models)
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

func dictationInstall(id string) error {
	var chosen *dictationModel
	for _, model := range dictationCatalogue() {
		if model.ID == id {
			copy := model
			chosen = &copy
			break
		}
	}
	if chosen == nil {
		return fmt.Errorf("unknown model: %s", id)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dir := dictationModelsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if len(chosen.Files) != 0 {
		final := filepath.Join(dir, chosen.File)
		unlock, err := dictationLockModel(final)
		if err != nil {
			return err
		}
		defer unlock()
		if err := dictationDownloadModelFilesLocked(ctx, chosen.Files, final, os.Stdout, chosen.Runtime); err != nil {
			return err
		}
		if err := dictationSelectModel(final, "auto"); err != nil {
			return err
		}
		fmt.Println("installed")
		return nil
	}
	if chosen.Gzip {
		if err := dictationEnsureTinyAssets(ctx, dir); err != nil {
			return err
		}
		final := filepath.Join(dir, chosen.File)
		if err := dictationDownloadGzip(ctx, chosen.URL, chosen.SHA256, chosen.SizeBytes, final, os.Stdout); err != nil {
			return err
		}
		if err := dictationSelectModel(final, "auto"); err != nil {
			return err
		}
		fmt.Println("installed")
		return nil
	}
	final := filepath.Join(dir, chosen.File)
	if err := dictationDownloadFileContext(ctx, chosen.URL, chosen.SHA256, chosen.SizeBytes, final, os.Stdout); err != nil {
		return err
	}
	// The model the user just installed is the one they mean to use.
	if err := dictationSelectModel(final, ""); err != nil {
		return err
	}
	fmt.Println("installed")
	return nil
}

type tinyASRAsset struct {
	name, url, sha256, unpackedSHA256 string
	size                              int64
}

var tinyASRAssets = []tinyASRAsset{
	{"silero_vad.onnx", "https://huggingface.co/TelegramMessenger/TinyASR/resolve/444b8ff/models/silero_vad.onnx.gz", "4f4fd094f7d05a852d037c5c190c91fd2c0b87047f4f788da63ad7322e7fbc13", "f6f4407b41e05e277e7f5cfd9b9ae957b1dfe763c6076a934734c0b448e09b31", 1936861},
	{"tinylid.bin", "https://huggingface.co/TelegramMessenger/TinyASR/resolve/444b8ff/models/tinylid.bin.gz", "40237963d6012b31ac8a62a3efe887f0a1a1a07ed6dd99bf0b3e48b739029876", "fd4535843d26625a3267b5ca269e145007c62188da718672930bb409653e64bc", 3877996},
}

func dictationEnsureTinyAssets(ctx context.Context, dir string) error {
	for _, asset := range tinyASRAssets {
		final := filepath.Join(dir, asset.name)
		if fileExists(final) {
			if actual, err := dictationFileSHA256(final); err == nil && actual == asset.unpackedSHA256 {
				continue
			}
			if err := os.Remove(final); err != nil {
				return fmt.Errorf("remove invalid TinyASR support file %s: %w", asset.name, err)
			}
		}
		if err := dictationDownloadGzip(ctx, asset.url, asset.sha256, asset.size, final, os.Stdout); err != nil {
			return fmt.Errorf("TinyASR support file %s: %w", asset.name, err)
		}
	}
	return nil
}

func dictationFileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// Download and verify the upstream archive before expanding it. Only the
// verified model is published at its final name, so an interrupted or damaged
// transfer cannot be selected by the daemon.
func dictationDownloadGzip(ctx context.Context, url, hash string, size int64, final string, progress io.Writer) error {
	archive := final + ".gz"
	if err := dictationDownloadFileContext(ctx, url, hash, size, archive, progress); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		os.Remove(archive)
		return err
	}
	input, err := os.Open(archive)
	if err != nil {
		return err
	}
	reader, err := gzip.NewReader(input)
	if err != nil {
		input.Close()
		os.Remove(archive)
		return fmt.Errorf("invalid gzip model: %w", err)
	}
	staging := final + ".part"
	output, err := os.Create(staging)
	if err != nil {
		reader.Close()
		input.Close()
		os.Remove(archive)
		return err
	}
	_, copyErr := io.Copy(output, reader)
	closeOutErr := output.Close()
	closeReaderErr := reader.Close()
	closeInErr := input.Close()
	if copyErr != nil || closeOutErr != nil || closeReaderErr != nil || closeInErr != nil {
		os.Remove(staging)
		os.Remove(archive)
		for _, failure := range []error{copyErr, closeOutErr, closeReaderErr, closeInErr} {
			if failure != nil {
				return failure
			}
		}
	}
	if err := ctx.Err(); err != nil {
		os.Remove(staging)
		os.Remove(archive)
		return err
	}
	if err := os.Rename(staging, final); err != nil {
		os.Remove(staging)
		os.Remove(archive)
		return err
	}
	return os.Remove(archive)
}

// dictationDownloadFile fetches a model into a staging name, checks its hash and
// only then renames it into place, so a cancelled or corrupt transfer can never
// become the model the daemon loads. Percent lines go to progress for the page.
func dictationDownloadFile(url, want string, size int64, final string, progress io.Writer) error {
	return dictationDownloadFileContext(context.Background(), url, want, size, final, progress)
}

func dictationDownloadFileContext(ctx context.Context, url, want string, size int64, final string, progress io.Writer) error {
	if size <= 0 {
		return errors.New("download has no positive size limit")
	}
	staging := final + ".part"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: %s", response.Status)
	}
	if response.ContentLength > size {
		return fmt.Errorf("download exceeds expected size of %d bytes", size)
	}
	file, err := os.Create(staging)
	if err != nil {
		return err
	}
	hasher := sha256.New()
	written := int64(0)
	buffer := make([]byte, 256*1024)
	lastPercent := -1
	for {
		n, readErr := response.Body.Read(buffer)
		if n > 0 {
			if int64(n) > size-written {
				file.Close()
				os.Remove(staging)
				return fmt.Errorf("download exceeds expected size of %d bytes", size)
			}
			if _, err := file.Write(buffer[:n]); err != nil {
				file.Close()
				os.Remove(staging)
				return err
			}
			hasher.Write(buffer[:n])
			written += int64(n)
			if size > 0 {
				percent := int(written * 100 / size)
				if percent != lastPercent {
					lastPercent = percent
					fmt.Fprintf(progress, "progress %d\n", percent)
				}
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			file.Close()
			os.Remove(staging)
			return readErr
		}
	}
	if err := file.Close(); err != nil {
		os.Remove(staging)
		return err
	}
	sum := hex.EncodeToString(hasher.Sum(nil))
	if sum != want {
		os.Remove(staging)
		return fmt.Errorf("checksum mismatch: downloaded %s", sum)
	}
	return os.Rename(staging, final)
}

type dictationModelProgress struct {
	files   []dictationModelFile
	current int
	writer  io.Writer
	last    int
}

func (p *dictationModelProgress) Write(line []byte) (int, error) {
	var filePercent int
	if _, err := fmt.Sscanf(string(line), "progress %d", &filePercent); err != nil {
		return len(line), nil
	}
	var total, completed int64
	for i, file := range p.files {
		total += file.SizeBytes
		if i < p.current {
			completed += file.SizeBytes
		}
	}
	if total <= 0 {
		return len(line), nil
	}
	file := p.files[p.current]
	completed += file.SizeBytes * int64(filePercent) / 100
	percent := int(completed * 100 / total)
	if percent > p.last {
		p.last = percent
		if _, err := fmt.Fprintf(p.writer, "progress %d\n", percent); err != nil {
			return 0, err
		}
	}
	return len(line), nil
}

func dictationLockModel(final string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(final), 0o755); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(final+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		lock.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
		_ = lock.Close()
	}, nil
}

func dictationDownloadModelFiles(ctx context.Context, files []dictationModelFile, final string, progress io.Writer) error {
	unlock, err := dictationLockModel(final)
	if err != nil {
		return err
	}
	defer unlock()
	return dictationDownloadModelFilesLocked(ctx, files, final, progress, nil)
}

func dictationDownloadModelFilesLocked(ctx context.Context, files []dictationModelFile, final string, progress io.Writer, runtime *dictationModelRuntime) error {
	if len(files) == 0 {
		return errors.New("model has no files")
	}
	staging, err := os.MkdirTemp(filepath.Dir(final), filepath.Base(final)+".part-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	progressFiles := append([]dictationModelFile(nil), files...)
	if runtime != nil {
		progressFiles = append(progressFiles, runtime.Archive)
	}
	modelProgress := &dictationModelProgress{files: progressFiles, writer: progress}
	for index, modelFile := range files {
		modelProgress.current = index
		if modelFile.File == "" || filepath.Base(modelFile.File) != modelFile.File {
			return fmt.Errorf("invalid model filename: %q", modelFile.File)
		}
		if err := dictationDownloadFileContext(ctx, modelFile.URL, modelFile.SHA256,
			modelFile.SizeBytes, filepath.Join(staging, modelFile.File), modelProgress); err != nil {
			return fmt.Errorf("download %s: %w", modelFile.File, err)
		}
	}
	if runtime != nil {
		archive := runtime.Archive
		if archive.File == "" || filepath.Base(archive.File) != archive.File {
			return fmt.Errorf("invalid runtime archive filename: %q", archive.File)
		}
		modelProgress.current = len(files)
		archivePath := filepath.Join(staging, archive.File)
		if err := dictationDownloadFileContext(ctx, archive.URL, archive.SHA256,
			archive.SizeBytes, archivePath, modelProgress); err != nil {
			return fmt.Errorf("download runtime: %w", err)
		}
		if err := dictationExtractRuntimeArchive(archivePath, staging, runtime.Files); err != nil {
			return err
		}
		if err := os.Remove(archivePath); err != nil {
			return err
		}
	}

	backup := final + ".old"
	if err := os.RemoveAll(backup); err != nil {
		return err
	}
	hadFinal := false
	if _, err := os.Lstat(final); err == nil {
		if err := os.Rename(final, backup); err != nil {
			return err
		}
		hadFinal = true
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(staging, final); err != nil {
		if hadFinal {
			_ = os.Rename(backup, final)
		}
		return err
	}
	if hadFinal {
		if err := os.RemoveAll(backup); err != nil {
			return err
		}
	}
	return nil
}

func dictationExtractRuntimeArchive(archivePath, destination string, files []dictationModelFile) error {
	archive, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer archive.Close()
	reader := tar.NewReader(bzip2.NewReader(archive))
	want := make(map[string]dictationModelFile, len(files))
	for _, file := range files {
		if file.File == "" || filepath.Base(file.File) != file.File {
			return fmt.Errorf("invalid runtime filename: %q", file.File)
		}
		want[file.File] = file
	}
	found := make(map[string]bool, len(files))
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read sherpa runtime archive: %w", err)
		}
		name := filepath.Base(filepath.Clean(header.Name))
		file, ok := want[name]
		if !ok {
			continue
		}
		if found[name] || header.Typeflag != tar.TypeReg || header.Size != file.SizeBytes {
			return fmt.Errorf("invalid sherpa runtime archive member: %s", header.Name)
		}
		outPath := filepath.Join(destination, file.File)
		out, err := os.OpenFile(outPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		hasher := sha256.New()
		written, copyErr := io.Copy(io.MultiWriter(out, hasher), io.LimitReader(reader, file.SizeBytes+1))
		closeErr := out.Close()
		if copyErr != nil || closeErr != nil || written != file.SizeBytes {
			_ = os.Remove(outPath)
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			return fmt.Errorf("runtime member %s has the wrong size", file.File)
		}
		if hex.EncodeToString(hasher.Sum(nil)) != file.SHA256 {
			_ = os.Remove(outPath)
			return fmt.Errorf("runtime member %s checksum mismatch", file.File)
		}
		found[name] = true
	}
	for name := range want {
		if !found[name] {
			return fmt.Errorf("runtime archive is missing %s", name)
		}
	}
	return nil
}

func dictationRemove(id string) error {
	var chosen *dictationModel
	for _, model := range dictationCatalogue() {
		if model.ID == id {
			copy := model
			chosen = &copy
			break
		}
	}
	if chosen == nil {
		return fmt.Errorf("unknown model: %s", id)
	}
	path := filepath.Join(dictationModelsDir(), chosen.File)
	if !fileExists(path) && fileExists(filepath.Join(dictationSystemModelsDir(), chosen.File)) {
		return errors.New("this model is installed system-wide; only downloaded models can be removed here")
	}
	if len(chosen.Files) != 0 {
		unlock, err := dictationLockModel(path)
		if err != nil {
			return err
		}
		defer unlock()
	}
	var err error
	if len(chosen.Files) != 0 {
		err = os.RemoveAll(path)
	} else {
		err = os.Remove(path)
	}
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if dictationValues()["model"] == path {
		if err := dictationWriteConf(map[string]string{"model": ""}); err != nil {
			return err
		}
		dictationNotify("set model ")
	}
	fmt.Println("removed")
	return nil
}

// askForKey asks once for the key of a hosted model chosen without one. The
// prompt outlives this command, so Settings is not held while it is open.
var askForKey = func(provider string) {
	if provider == "local" || provider == "piper" {
		return
	}
	if out, err := exec.Command("ryoku", "agent", "key", "status", provider).Output(); err == nil && strings.TrimSpace(string(out)) == "true" {
		return
	}
	_ = exec.Command("ryoku", "agent", "key", "set", provider, "--ask").Start()
}
