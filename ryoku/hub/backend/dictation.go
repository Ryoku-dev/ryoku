package main

import (
	"bufio"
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
	"path/filepath"
	"slices"
	"strconv"
	"strings"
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
	ID        string `json:"id"`
	Label     string `json:"label"`
	Detail    string `json:"detail"`
	Language  string `json:"language"`
	WER       string `json:"wer"`
	Size      string `json:"size"`
	SizeBytes int64  `json:"sizeBytes"`
	Licence   string `json:"licence"`
	Removable bool   `json:"removable"`
	Installed bool   `json:"installed"`
	Path      string `json:"path"`
	URL       string `json:"-"`
	SHA256    string `json:"-"`
	File      string `json:"-"`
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
// name to look up at runtime. WER is LibriSpeech test-clean at Q8_0 from the
// engine's own WER pipeline, so the numbers are comparable to each other.
func dictationCatalogue() []dictationModel {
	return []dictationModel{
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
		changes["model"] = *update.Model
	}
	if update.Device != nil {
		if *update.Device != "auto" && *update.Device != "cpu" && *update.Device != "gpu" {
			return errors.New("device must be auto, cpu or gpu")
		}
		if *update.Device == "gpu" {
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

	dir := dictationModelsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	final := filepath.Join(dir, chosen.File)
	if err := dictationDownloadFile(chosen.URL, chosen.SHA256, chosen.SizeBytes, final, os.Stdout); err != nil {
		return err
	}
	// The model the user just installed is the one they mean to use.
	if err := dictationWriteConf(map[string]string{"model": final}); err != nil {
		return err
	}
	dictationNotify("set model " + final)
	fmt.Println("installed")
	return nil
}

// dictationDownloadFile fetches a model into a staging name, checks its hash and
// only then renames it into place, so a cancelled or corrupt transfer can never
// become the model the daemon loads. Percent lines go to progress for the page.
func dictationDownloadFile(url, want string, size int64, final string, progress io.Writer) error {
	staging := final + ".part"
	response, err := http.Get(url)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: %s", response.Status)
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
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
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
