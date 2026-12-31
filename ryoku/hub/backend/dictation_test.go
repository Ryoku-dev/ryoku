package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestDictationSelectTinyModelSwitchesDeviceBeforeModel(t *testing.T) {
	isolate(t)
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if err := os.MkdirAll(runtimeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", filepath.Join(runtimeDir, "ryoku-dictate.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	commands := make(chan []string, 1)
	go func() {
		var got []string
		for i := 0; i < 2; i++ {
			conn, err := listener.Accept()
			if err != nil {
				commands <- []string{err.Error()}
				return
			}
			scanner := bufio.NewScanner(conn)
			if scanner.Scan() {
				got = append(got, scanner.Text())
			}
			_, _ = io.WriteString(conn, "ok\n")
			_ = conn.Close()
		}
		commands <- got
	}()

	model := filepath.Join(dictationModelsDir(), "tinyasr-en-es.tzf")
	if err := dictationSelectModel(model, "auto"); err != nil {
		t.Fatal(err)
	}
	if got := <-commands; len(got) != 2 || got[0] != "set device auto" || got[1] != "set model "+model {
		t.Fatalf("daemon commands = %v, want device auto before model", got)
	}
	if values := dictationValues(); values["device"] != "auto" || values["model"] != model {
		t.Fatalf("selected model settings = %+v", values)
	}
}

func TestPeelListenCatalogueHasPinnedCpuModelFiles(t *testing.T) {
	var peel *dictationModel
	peelIndex, firstTinyASRIndex := -1, -1
	for index, model := range dictationCatalogue() {
		if model.ID == "peel-listen-1" {
			peel = &model
			peelIndex = index
		}
		if strings.HasPrefix(model.ID, "tinyasr-") && firstTinyASRIndex == -1 {
			firstTinyASRIndex = index
		}
	}
	if peel == nil {
		t.Fatal("Peel Listen 1 is missing from the dictation catalogue")
	}
	if peel.Label != "Peel Listen 1" || peel.Language != "English" || peel.Licence != "Apache-2.0" {
		t.Fatalf("unexpected Peel Listen metadata: %+v", peel)
	}
	if firstTinyASRIndex < 0 || peelIndex >= firstTinyASRIndex {
		t.Fatalf("Peel Listen menu index %d should precede TinyASR packs at %d", peelIndex, firstTinyASRIndex)
	}
	if !dictationRequiresCPU(filepath.Join("models", peel.File)) {
		t.Fatal("Peel Listen must be CPU-only")
	}
	if len(peel.Files) != 6 {
		t.Fatalf("Peel Listen files = %d, want 6", len(peel.Files))
	}
	if peel.Runtime == nil || len(peel.Runtime.Files) != 2 {
		t.Fatalf("Peel Listen runtime is incomplete: %+v", peel.Runtime)
	}
	var total int64
	for _, file := range peel.Files {
		if filepath.Base(file.File) != file.File || len(file.SHA256) != sha256.Size*2 || file.SizeBytes <= 0 {
			t.Errorf("invalid pinned Peel Listen file: %+v", file)
		}
		if !strings.Contains(file.URL, "e0b0d515b74bdc63f7ca8dd63a95493038d35392") {
			t.Errorf("un-pinned Peel Listen URL: %s", file.URL)
		}
		total += file.SizeBytes
	}
	if !strings.Contains(peel.Runtime.Archive.URL, "sherpa-onnx-v2.0.4-linux-x64-shared-lib") ||
		len(peel.Runtime.Archive.SHA256) != sha256.Size*2 || peel.Runtime.Archive.SizeBytes <= 0 {
		t.Errorf("runtime archive is not pinned: %+v", peel.Runtime.Archive)
	}
	total += peel.Runtime.Archive.SizeBytes
	for _, file := range peel.Runtime.Files {
		if filepath.Base(file.File) != file.File || len(file.SHA256) != sha256.Size*2 || file.SizeBytes <= 0 {
			t.Errorf("invalid pinned runtime file: %+v", file)
		}
	}
	if total != peel.SizeBytes {
		t.Errorf("catalogue size = %d, file total = %d", peel.SizeBytes, total)
	}
}

func TestDictationDownloadModelFilesPublishesCompleteDirectory(t *testing.T) {
	root := t.TempDir()
	contents := map[string][]byte{
		"encoder.int8.onnx": []byte("encoder"),
		"tokens.txt":        []byte("tokens"),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := contents[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	defer server.Close()

	files := make([]dictationModelFile, 0, len(contents))
	for name, body := range contents {
		sum := sha256.Sum256(body)
		files = append(files, dictationModelFile{
			File: name, URL: server.URL + "/" + name,
			SHA256: hex.EncodeToString(sum[:]), SizeBytes: int64(len(body)),
		})
	}
	final := filepath.Join(root, "peel-listen-1-46mb")
	var progress bytes.Buffer
	if err := dictationDownloadModelFiles(context.Background(), files, final, &progress); err != nil {
		t.Fatal(err)
	}
	lastPercent := 0
	for _, line := range strings.Fields(progress.String()) {
		percent, err := strconv.Atoi(line)
		if err != nil {
			continue
		}
		if percent < lastPercent {
			t.Fatalf("download progress went backwards: %d after %d", percent, lastPercent)
		}
		lastPercent = percent
	}
	if lastPercent != 100 {
		t.Fatalf("final download progress = %d, want 100", lastPercent)
	}
	for name, want := range contents {
		got, err := os.ReadFile(filepath.Join(final, name))
		if err != nil || string(got) != string(want) {
			t.Errorf("installed %s = %q, %v; want %q", name, got, err, want)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), filepath.Base(final)+".part-") {
			t.Errorf("staging directory remains: %s", entry.Name())
		}
	}

	if err := os.WriteFile(filepath.Join(final, "old-file"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	bad := append([]dictationModelFile(nil), files...)
	bad[0].SHA256 = strings.Repeat("0", sha256.Size*2)
	if err := dictationDownloadModelFiles(context.Background(), bad, final, io.Discard); err == nil {
		t.Fatal("corrupt file set unexpectedly installed")
	}
	if _, err := os.Stat(filepath.Join(final, "old-file")); err != nil {
		t.Errorf("failed replacement removed installed model: %v", err)
	}
}

func TestDictationConcurrentModelInstallsPublishOneCompleteSet(t *testing.T) {
	root := t.TempDir()
	content := map[string][]byte{
		"a/encoder": []byte("a-encoder"), "a/tokens": []byte("a-tokens"),
		"b/encoder": []byte("b-encoder"), "b/tokens": []byte("b-tokens"),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(content[strings.TrimPrefix(r.URL.Path, "/")])
	}))
	defer server.Close()
	makeFiles := func(prefix string) []dictationModelFile {
		files := make([]dictationModelFile, 0, 2)
		for _, name := range []string{"encoder", "tokens"} {
			body := content[prefix+"/"+name]
			sum := sha256.Sum256(body)
			files = append(files, dictationModelFile{File: name, URL: server.URL + "/" + prefix + "/" + name,
				SHA256: hex.EncodeToString(sum[:]), SizeBytes: int64(len(body))})
		}
		return files
	}
	final := filepath.Join(root, "peel-listen-1-46mb")
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, prefix := range []string{"a", "b"} {
		files := makeFiles(prefix)
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- dictationDownloadModelFiles(context.Background(), files, final, io.Discard)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	encoder, err := os.ReadFile(filepath.Join(final, "encoder"))
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := os.ReadFile(filepath.Join(final, "tokens"))
	if err != nil {
		t.Fatal(err)
	}
	if !((string(encoder) == "a-encoder" && string(tokens) == "a-tokens") ||
		(string(encoder) == "b-encoder" && string(tokens) == "b-tokens")) {
		t.Fatalf("concurrent installs published a mixed model: encoder=%q tokens=%q", encoder, tokens)
	}
}

func isolate(t *testing.T) (conf string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "run"))
	t.Setenv("RYOKU_DICTATION_PREFIX", home)
	t.Setenv("PATH", t.TempDir())
	return dictationConfPath()
}

func TestDictationWriteConfKeepsCommentsAndUnknownKeys(t *testing.T) {
	conf := isolate(t)
	if err := os.MkdirAll(filepath.Dir(conf), 0o755); err != nil {
		t.Fatal(err)
	}
	original := dictationConfHeader + "\n" +
		"# a note the page must not lose\n" +
		"enabled=true\n" +
		"mode=type\n" +
		"someone_elses_key=keepme\n"
	if err := os.WriteFile(conf, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := dictationWriteConf(map[string]string{"mode": "paste", "silence_ms": "900"}); err != nil {
		t.Fatal(err)
	}
	after := readFileString(conf)

	if !strings.Contains(after, "# a note the page must not lose") {
		t.Errorf("comment lost:\n%s", after)
	}
	if !strings.Contains(after, "someone_elses_key=keepme") {
		t.Errorf("unknown key lost:\n%s", after)
	}
	if !strings.Contains(after, "mode=paste") {
		t.Errorf("changed key not written:\n%s", after)
	}
	if strings.Contains(after, "mode=type") {
		t.Errorf("old value still present:\n%s", after)
	}
	if !strings.Contains(after, "silence_ms=900") {
		t.Errorf("new key not appended:\n%s", after)
	}
	if strings.Count(after, "mode=") != 1 {
		t.Errorf("key duplicated:\n%s", after)
	}

	values := dictationValues()
	if values["mode"] != "paste" || values["silence_ms"] != "900" || values["enabled"] != "true" {
		t.Fatalf("read back %+v", values)
	}
}

func TestDictationSetRejectsBadValues(t *testing.T) {
	isolate(t)

	if err := dictationSet(`{"mode":"sing"}`); err == nil {
		t.Error("an unknown mode was accepted")
	}
	// No GPU backend exists on this test box (the engine is not even installed),
	// so asking for the GPU must be refused rather than quietly running on the CPU.
	if err := dictationSet(`{"device":"gpu"}`); err == nil {
		t.Error("gpu was accepted with no backend installed")
	} else if !strings.Contains(err.Error(), "GPU") {
		t.Errorf("gpu refusal should name the missing backend, got %q", err)
	}
	if err := dictationSet(`{"device":"cpu"}`); err != nil {
		t.Errorf("cpu refused: %v", err)
	}
	if values := dictationValues(); values["device"] != "cpu" {
		t.Errorf("device not persisted: %+v", values)
	}
	if err := dictationSet(`{"device":"quantum"}`); err == nil {
		t.Error("an unknown device was accepted")
	}
	// Super+` either types or runs voice commands; nothing else
	if err := dictationSet(`{"action":"sing"}`); err == nil {
		t.Error("an unknown action was accepted")
	}
	if err := dictationSet(`{"action":"control","askRyoni":false,"followUp":true,"wake":true,"speak":true,"spokenPunctuation":true}`); err != nil {
		t.Errorf("voice control refused: %v", err)
	}
	if values := dictationValues(); values["action"] != "control" || values["ask_ryoni"] != "false" || values["follow_up"] != "true" || values["wake"] != "true" || values["speak"] != "true" || values["spoken_punctuation"] != "true" {
		t.Errorf("voice control not persisted: %+v", values)
	}
	// a hosted model by API key, with the free ones on this computer the default
	if err := dictationSet(`{"stt":"groq","tts":"elevenlabs"}`); err != nil {
		t.Errorf("hosted speech refused: %v", err)
	}
	if values := dictationValues(); values["stt"] != "groq" || values["tts"] != "elevenlabs" {
		t.Errorf("hosted speech not persisted: %+v", values)
	}
	if dictationSet(`{"stt":"siri"}`) == nil || dictationSet(`{"tts":"groq"}`) == nil {
		t.Error("an unknown speech model was accepted")
	}
}

func TestDictationDownloadVerifiesBeforePublishing(t *testing.T) {
	body := strings.Repeat("parakeet weights", 512)
	sum := sha256.Sum256([]byte(body))
	hash := hex.EncodeToString(sum[:])

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()

	dir := t.TempDir()
	final := filepath.Join(dir, "model.gguf")
	var progress strings.Builder

	if err := dictationDownloadFile(server.URL, hash, int64(len(body)), final, &progress); err != nil {
		t.Fatalf("download: %v", err)
	}
	if _, err := os.Stat(final); err != nil {
		t.Fatalf("model not published: %v", err)
	}
	if _, err := os.Stat(final + ".part"); !os.IsNotExist(err) {
		t.Error("staging file survived a successful install")
	}
	lines := strings.Split(strings.TrimSpace(progress.String()), "\n")
	if len(lines) == 0 || lines[len(lines)-1] != "progress 100" {
		t.Errorf("progress never reached 100: %q", progress.String())
	}

	// A wrong hash must leave nothing at the final name and no staging behind:
	// a half-trusted model is worse than no model.
	badDir := t.TempDir()
	badFinal := filepath.Join(badDir, "model.gguf")
	err := dictationDownloadFile(server.URL, strings.Repeat("0", 64), int64(len(body)), badFinal, &progress)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("bad checksum accepted: %v", err)
	}
	if _, err := os.Stat(badFinal); !os.IsNotExist(err) {
		t.Error("a model with the wrong hash was published")
	}
	if _, err := os.Stat(badFinal + ".part"); !os.IsNotExist(err) {
		t.Error("the staging file of a failed install was left behind")
	}

	oversized := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, "more than the pinned size")
	}))
	defer oversized.Close()
	oversizedFinal := filepath.Join(t.TempDir(), "model.gguf")
	if err := dictationDownloadFile(oversized.URL, hash, 4, oversizedFinal, &progress); err == nil || !strings.Contains(err.Error(), "exceeds expected size") {
		t.Fatalf("oversized response accepted: %v", err)
	}
	if _, err := os.Stat(oversizedFinal); !os.IsNotExist(err) {
		t.Error("oversized response was published")
	}
	if _, err := os.Stat(oversizedFinal + ".part"); !os.IsNotExist(err) {
		t.Error("oversized response left its staging file")
	}

	notFound := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer notFound.Close()
	missingDir := t.TempDir()
	missingFinal := filepath.Join(missingDir, "model.gguf")
	if err := dictationDownloadFile(notFound.URL, hash, 10, missingFinal, &progress); err == nil {
		t.Error("a 404 was accepted")
	}
	if _, err := os.Stat(missingFinal + ".part"); !os.IsNotExist(err) {
		t.Error("a refused download left a staging file")
	}
}

func TestDictationRemovesDownloadedRecommendedModel(t *testing.T) {
	isolate(t)
	path := filepath.Join(dictationModelsDir(), dictationCatalogue()[0].File)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("downloaded model"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := dictationWriteConf(map[string]string{"model": path}); err != nil {
		t.Fatal(err)
	}
	model := dictationModelInventory(path)[0]
	if !model.Installed || !model.Removable || model.Path != path {
		t.Fatalf("downloaded model is not usable and removable: %+v", model)
	}
	if err := dictationRemove(model.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("downloaded model survived removal: %v", err)
	}
	if dictationValues()["model"] != "" {
		t.Fatal("removed model is still selected")
	}
}

func TestDictationSystemModelsRemainReadOnly(t *testing.T) {
	isolate(t)
	path := filepath.Join(dictationSystemModelsDir(), dictationCatalogue()[0].File)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("existing system model"), 0o644); err != nil {
		t.Fatal(err)
	}
	model := dictationModelInventory("")[0]
	if !model.Installed || model.Removable || model.Path != path {
		t.Fatalf("system model is not usable and read-only: %+v", model)
	}
	if err := dictationRemove(model.ID); err == nil {
		t.Fatal("user removal accepted a system model")
	}
	if !fileExists(path) {
		t.Fatal("user removal deleted a system model")
	}
}

func TestDictationGetReportsTheEngine(t *testing.T) {
	conf := isolate(t)
	if err := os.MkdirAll(filepath.Dir(conf), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(conf, []byte("enabled=false\ndevice=cpu\nmode=type\nlanguage=de\nsilence_ms=0\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// A page reload must show what the file says even with no daemon running,
	// and must say the engine is missing rather than pretending otherwise.
	stdout := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	getErr := dictationGet()
	_ = writer.Close()
	os.Stdout = stdout
	if getErr != nil {
		t.Fatalf("get: %v", getErr)
	}
	captured, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}

	var snapshot dictationSnapshot
	if err := json.Unmarshal(captured, &snapshot); err != nil {
		t.Fatalf("get printed %q: %v", captured, err)
	}
	if snapshot.Enabled {
		t.Error("enabled=false was not reported")
	}
	if snapshot.Device != "cpu" || snapshot.Mode != "type" || snapshot.Language != "de" {
		t.Errorf("settings not reported: %+v", snapshot)
	}
	if snapshot.SilenceMs != 0 {
		t.Errorf("silence_ms=0 read back as %d", snapshot.SilenceMs)
	}
	if snapshot.Engine {
		t.Error("the engine was reported installed with nothing on PATH")
	}
}

func TestDictationRequiresExplicitOptIn(t *testing.T) {
	isolate(t)
	snapshot := func() dictationSnapshot {
		t.Helper()
		out := captureStdout(t, func() {
			if err := dictationGet(); err != nil {
				t.Fatal(err)
			}
		})
		var state dictationSnapshot
		if err := json.Unmarshal([]byte(out), &state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	if snapshot().Enabled {
		t.Fatal("a new user must not have voice typing enabled")
	}
	for _, step := range []struct {
		update  string
		enabled bool
	}{
		{`{"mode":"type"}`, false},
		{`{"enabled":true}`, true},
		{`{"device":"cpu"}`, true},
		{`{"enabled":false}`, false},
	} {
		captureStdout(t, func() {
			if err := dictationSet(step.update); err != nil {
				t.Fatal(err)
			}
		})
		if got := snapshot().Enabled; got != step.enabled {
			t.Fatalf("after %s: enabled=%t, want %t", step.update, got, step.enabled)
		}
	}
}

func TestDictationReportsAModelOutsideTheCatalogue(t *testing.T) {
	isolate(t)
	read := func() dictationSnapshot {
		t.Helper()
		out := captureStdout(t, func() {
			if err := dictationGet(); err != nil {
				t.Fatal(err)
			}
		})
		var state dictationSnapshot
		if err := json.Unmarshal([]byte(out), &state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	set := func(update string) {
		t.Helper()
		captureStdout(t, func() {
			if err := dictationSet(update); err != nil {
				t.Fatal(err)
			}
		})
	}

	catalogue := filepath.Join(dictationModelsDir(), dictationCatalogue()[0].File)
	custom := filepath.Join(t.TempDir(), "my-own-model.gguf")
	for _, path := range []string{catalogue, custom} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("weights"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if state := read(); state.CustomModel != nil {
		t.Fatalf("nothing configured reported a custom model: %+v", state.CustomModel)
	}

	set(`{"model":"` + catalogue + `"}`)
	if state := read(); state.CustomModel != nil {
		t.Fatalf("a catalogue model reported as custom: %+v", state.CustomModel)
	}

	set(`{"model":"` + custom + `"}`)
	state := read()
	if state.CustomModel == nil || state.CustomModel.File != "my-own-model.gguf" || !state.CustomModel.Present {
		t.Fatalf("a present custom model: %+v", state.CustomModel)
	}

	set(`{"enabled":true}`)
	set(`{"enabled":false}`)
	if got := read().Model; got != custom {
		t.Fatalf("switching voice typing on and off changed the model to %q", got)
	}

	if err := os.Remove(custom); err != nil {
		t.Fatal(err)
	}
	state = read()
	if state.CustomModel == nil || state.CustomModel.Present || state.CustomModel.Path != custom {
		t.Fatalf("a missing custom model: %+v", state.CustomModel)
	}

	set(`{"model":"` + catalogue + `"}`)
	if state := read(); state.CustomModel != nil || state.Model != catalogue {
		t.Fatalf("choosing a catalogue model kept the custom one: %+v model=%q", state.CustomModel, state.Model)
	}
}

// Levels from real recordings on the owner's laptop: a boosted mic clipped on
// room noise, silence sat 2-4 dB over the hiss, a read sentence 13 dB over it.
// A click in silence must not count as a voice.
func TestMicLevelVerdicts(t *testing.T) {
	seed := uint32(1)
	hiss := func(a float64) float64 {
		seed = seed*1664525 + 1013904223
		return a * (float64(seed>>16)/32768 - 1)
	}
	samples := func(f func(i int) float64) []byte {
		raw := make([]byte, 2*48000)
		for i := range 48000 {
			binary.LittleEndian.PutUint16(raw[2*i:], uint16(int16(max(-1, min(1, f(i)))*32767)))
		}
		return raw
	}
	// speech: a tone in two of every five 100 ms windows
	speaking := func(a float64) func(int) float64 {
		return func(i int) float64 {
			if (i/1600)%5 < 2 {
				return a * math.Sin(float64(i)/5)
			}
			return 0
		}
	}
	for _, c := range []struct {
		name string
		raw  []byte
		want string
	}{
		{"nothing", samples(func(int) float64 { return 0 }), "silent"},
		{"hiss and a click", samples(func(i int) float64 {
			if i == 24000 {
				return 1
			}
			return hiss(0.09)
		}), "unclear"},
		{"far away", samples(speaking(0.01)), "quiet"},
		{"speech over hiss", samples(func(i int) float64 { return speaking(0.35)(i) + hiss(0.09) }), "ok"},
		{"boosted noise", samples(func(int) float64 { return hiss(1) }), "loud"},
	} {
		if got := micLevel(c.raw); got.Verdict != c.want {
			t.Errorf("%s: got %+v, want %s", c.name, got, c.want)
		}
	}
}
