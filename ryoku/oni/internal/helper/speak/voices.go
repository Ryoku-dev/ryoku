package speak

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"ryoku/oni/wire"
)

// samples are sentences read to let a person hear a voice, by language.
var samples = map[string]string{
	"en": "Hello. This is how I sound when I read to you.",
	"de": "Hallo. So klinge ich, wenn ich dir vorlese.",
	"fr": "Bonjour. Voici ma voix quand je vous lis un texte.",
	"es": "Hola. Así sueno cuando te leo en voz alta.",
	"it": "Ciao. Ecco come suono quando ti leggo ad alta voce.",
	"pt": "Olá. É assim que eu soo quando leio para você.",
	"nl": "Hallo. Zo klink ik als ik je voorlees.",
	"pl": "Cześć. Tak brzmię, kiedy czytam ci na głos.",
	"ru": "Привет. Так звучит мой голос, когда я читаю вслух.",
	"uk": "Привіт. Так звучить мій голос, коли я читаю вголос.",
	"tr": "Merhaba. Sana sesli okurken böyle duyuluyorum.",
	"sv": "Hej. Så här låter jag när jag läser högt för dig.",
	"cs": "Ahoj. Takhle zním, když ti čtu nahlas.",
	"fi": "Hei. Tältä kuulostan, kun luen sinulle ääneen.",
	"zh": "你好。这是我为你朗读时的声音。",
	"ja": "こんにちは。これが読み上げるときの私の声です。",
	"ko": "안녕하세요. 제가 읽어 드릴 때 이런 목소리예요.",
	"ar": "مرحبا. هكذا يبدو صوتي عندما أقرأ لك.",
}

// sampleFor is the sample sentence for a language code such as en_US.
func sampleFor(lang string) string {
	base := strings.ToLower(lang)
	if i := strings.IndexAny(base, "_-"); i >= 0 {
		base = base[:i]
	}
	if s, ok := samples[base]; ok {
		return s
	}
	return samples["en"]
}

// dataDirs are where Piper voices are looked for: piper-voices under the
// XDG data directories, the person's own first.
func dataDirs() []string {
	var dirs []string
	home := os.Getenv("XDG_DATA_HOME")
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = filepath.Join(h, ".local", "share")
		}
	}
	if home != "" {
		dirs = append(dirs, home)
	}
	system := os.Getenv("XDG_DATA_DIRS")
	if system == "" {
		system = "/usr/local/share:/usr/share"
	}
	for _, d := range filepath.SplitList(system) {
		if filepath.IsAbs(d) && !contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	if !contains(dirs, "/usr/share") {
		dirs = append(dirs, "/usr/share")
	}
	out := make([]string, 0, len(dirs))
	for _, d := range dirs {
		out = append(out, filepath.Join(d, "piper-voices"))
	}
	return out
}

// piperVoices are the Piper voices installed in dirs, the first of a name
// winning, sorted by language then name.
func piperVoices(dirs []string) []Voice {
	seen := map[string]bool{}
	var out []Voice
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name, ok := strings.CutSuffix(e.Name(), ".onnx")
			if !ok || seen[name] || e.IsDir() {
				continue
			}
			model := filepath.Join(dir, e.Name())
			v, err := piperVoice("piper:"+name, model)
			if err != nil {
				continue
			}
			seen[name] = true
			out = append(out, v)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Language != out[j].Language {
			return out[i].Language < out[j].Language
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// piperVoice reads one Piper voice file and its settings beside it.
func piperVoice(id, model string) (Voice, error) {
	config := model + ".json"
	cfg, err := readPiperConfig(config)
	if err != nil {
		return Voice{}, err
	}
	lang := cfg.Language.Code
	if lang == "" {
		lang = cfg.Espeak.Voice
	}
	return Voice{
		HelperVoice: wire.HelperVoice{
			ID: id, Engine: wire.HelperEnginePiper, Name: voiceName(cfg, model),
			Language: lang, Installed: true, Sample: sampleFor(lang),
		},
		Model: model, Config: config,
	}, nil
}

// voiceName is "Ljspeech, medium" from a voice's dataset and quality, or
// the file's name.
func voiceName(cfg piperConfig, model string) string {
	name := strings.TrimSpace(strings.ReplaceAll(cfg.Dataset, "_", " "))
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(model), filepath.Ext(model))
	}
	r := []rune(name)
	r[0] = unicode.ToUpper(r[0])
	name = string(r)
	if q := cfg.Audio.Quality; q != "" && cfg.Dataset != "" {
		name += ", " + strings.ReplaceAll(q, "_", " ")
	}
	return name
}

// localVoice is a voice file the person added, which may have gone since.
func localVoice(path string) Voice {
	v, err := piperVoice("local:"+path, path)
	if err != nil {
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		why := err.Error()
		if _, serr := os.Stat(path); serr != nil {
			why = "The voice file is no longer there."
		}
		return Voice{HelperVoice: wire.HelperVoice{
			ID: "local:" + path, Engine: wire.HelperEnginePiper, Name: name,
			Local: true, Path: path, Sample: sampleFor(""), Why: why,
		}, Model: path, Config: path + ".json"}
	}
	v.Local, v.Path = true, path
	return v
}

// CheckLocal reads a voice file a person picked, saying in words what is
// wrong with it.
func CheckLocal(path string) (Voice, error) {
	if !localPath(path) {
		return Voice{}, wire.NewError(wire.CodeInvalid, "Pick a Piper voice file: the full path of a .onnx file.")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return Voice{}, wire.NewError(wire.CodeNotFound, path+" is not a file Oni can read.")
	}
	v, err := piperVoice("local:"+path, path)
	if err != nil {
		return Voice{}, wire.NewError(wire.CodeInvalid, "A Piper voice needs its settings file beside it: "+filepath.Base(path)+".json. "+err.Error())
	}
	v.Local, v.Path = true, path
	return v, nil
}
