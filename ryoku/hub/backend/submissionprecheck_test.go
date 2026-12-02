package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// The card inspector's own policy and fixtures, read in place so the two
// policies cannot drift apart without this test failing.
var submissionInspectorDir = filepath.Join("..", "..", "..", "release", "team-badges", "inspector")

// Python judges every vector with policy.inspect_pack and worker.decode_all; the
// inspector's own fixtures are added on the Python side.
const submissionJudge = `
import base64, json, sys
from fixtures import fixtures
from policy import inspect_pack
from worker import decode_all
cases = json.load(sys.stdin)
for name, raw in fixtures().items():
    cases.append({'name': name, 'kind': 'hero' if 'hero' in name else 'design', 'zip': base64.b64encode(raw).decode()})
for case in cases:
    raw = base64.b64decode(case['zip'])
    case.update(ok=True, reason='', exception='')
    try:
        files, infos, spec = inspect_pack(raw, case['kind'])
        for name, info in infos.items():
            decode_all(files[name], info)
    except Exception as error:
        case.update(ok=False, reason=str(error), exception=type(error).__name__)
json.dump(cases, sys.stdout)
`

type submissionVector struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Zip       string `json:"zip"`
	OK        bool   `json:"ok"`
	Reason    string `json:"reason"`
	Exception string `json:"exception"`
}

func submissionJudgeVectors(t *testing.T, cases []submissionVector) []submissionVector {
	t.Helper()
	if _, err := os.Stat(filepath.Join(submissionInspectorDir, "policy.py")); err != nil {
		t.Skip("inspector source not in this checkout")
	}
	// TestMain pins PATH to a fixed tool set, so look where it does
	python := ""
	for _, dir := range []string{"/usr/bin", "/bin"} {
		if candidate := filepath.Join(dir, "python3"); isFile(candidate) {
			python = candidate
			break
		}
	}
	if python == "" {
		t.Skip("python3 unavailable")
	}
	if exec.Command(python, "-c", "import PIL").Run() != nil {
		t.Skip("Pillow unavailable for the inspector's fixtures")
	}
	input, err := json.Marshal(append([]submissionVector{}, cases...))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-c", submissionJudge)
	cmd.Dir = submissionInspectorDir
	cmd.Stdin = bytes.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("inspector judge failed: %v\n%s", err, stderr.String())
	}
	var judged []submissionVector
	if err = json.Unmarshal(out, &judged); err != nil {
		t.Fatal(err)
	}
	return judged
}

func submissionTestZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	p := designPack{files: files}
	for name, data := range files {
		p.names = append(p.names, name)
		p.bytes += int64(len(data))
	}
	sort.Strings(p.names)
	raw, err := designZip(p)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

type submissionRawEntry struct {
	name  string
	data  []byte
	flags uint16
	junk  []byte
}

// Hand-laid archives for layout faults no ordinary writer produces.
func submissionRawZip(t *testing.T, entries ...submissionRawEntry) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, e := range entries {
		f, err := w.CreateRaw(&zip.FileHeader{Name: e.name, Method: zip.Store, Flags: e.flags, CRC32: crc32.ChecksumIEEE(e.data), CompressedSize64: uint64(len(e.data)), UncompressedSize64: uint64(len(e.data))})
		if err != nil {
			t.Fatal(err)
		}
		f.Write(e.data)
		f.Write(e.junk)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func submissionUnzip(t *testing.T, raw []byte) map[string][]byte {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name], err = readBounded(rc, 24<<20)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func submissionGIFBytes(t *testing.T, delay, loop int) []byte {
	t.Helper()
	palette := color.Palette{color.Black, color.White}
	var frames []*image.Paletted
	for i := range 2 {
		frame := image.NewPaletted(image.Rect(0, 0, 4, 4), palette)
		frame.SetColorIndex(i, i, 1)
		frames = append(frames, frame)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, &gif.GIF{Image: frames, Delay: []int{delay, delay}, LoopCount: loop}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func submissionPNGBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Go-built vectors for rules the inspector's own fixtures leave out, each
// judged by the inspector rather than by an expectation written here.
func submissionGoVectors(t *testing.T, valid map[string][]byte) []submissionVector {
	t.Helper()
	var cases []submissionVector
	add := func(name, kind string, raw []byte) {
		cases = append(cases, submissionVector{Name: name, Kind: kind, Zip: base64.StdEncoding.EncodeToString(raw)})
	}
	spec := func(edit func(map[string]any), replace ...string) []byte {
		dec := json.NewDecoder(bytes.NewReader(valid["design.json"]))
		dec.UseNumber()
		var s map[string]any
		if err := dec.Decode(&s); err != nil {
			t.Fatal(err)
		}
		edit(s)
		raw, err := cardAccountJSON(s)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i+1 < len(replace); i += 2 {
			raw = bytes.Replace(raw, []byte(replace[i]), []byte(replace[i+1]), 1)
		}
		files := map[string][]byte{}
		for k, v := range valid {
			files[k] = v
		}
		files["design.json"] = raw
		return submissionTestZip(t, files)
	}
	words := func(s map[string]any) map[string]any {
		return s["card"].(map[string]any)["words"].(map[string]any)
	}
	add("go-repack-valid-design", "design", submissionTestZip(t, valid))
	add("go-design-without-kanji", "design", spec(func(s map[string]any) { delete(s["badge"].(map[string]any), "kanji") }))
	add("go-design-null-kanji", "design", spec(func(s map[string]any) { s["badge"].(map[string]any)["kanji"] = nil }))
	add("go-design-spaced-tagline", "design", spec(func(s map[string]any) { words(s)["tagline"] = " Private proof" }))
	add("go-design-decomposed-tagline", "design", spec(func(s map[string]any) { words(s)["tagline"] = "Cafe\u0301" }))
	add("go-design-markup-epithet", "design", spec(func(s map[string]any) { words(s)["epithet"] = "a<b" }))
	add("go-design-lone-surrogate", "design", spec(func(s map[string]any) { s["name"] = "SURROGATE" }, "SURROGATE", `\ud800x`))
	add("go-design-float-version", "design", spec(func(map[string]any) {}, `"version":1`, `"version":1.0`))
	add("go-design-missing-effects", "design", spec(func(s map[string]any) { delete(s["card"].(map[string]any), "effects") }))
	add("go-design-deep-art", "design", spec(func(s map[string]any) {
		s["card"].(map[string]any)["art"].([]any)[0].(map[string]any)["depth"] = json.Number("1.5")
	}))
	add("go-design-empty-background", "design", spec(func(s map[string]any) { s["card"].(map[string]any)["background"] = "" }))
	add("go-design-absent-frame", "design", spec(func(s map[string]any) { s["card"].(map[string]any)["frame"] = "nothere.png" }))
	add("go-design-low-contrast", "design", spec(func(s map[string]any) {
		s["card"].(map[string]any)["palette"].(map[string]any)["ink"] = "#15100f"
	}))

	gifArt := valid["art.gif"]
	add("go-hero-deflated", "hero", func() []byte {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		f, _ := w.CreateHeader(&zip.FileHeader{Name: "hero.gif", Method: zip.Deflate})
		f.Write(gifArt)
		w.Close()
		return b.Bytes()
	}())
	add("go-hero-with-design", "hero", submissionTestZip(t, map[string][]byte{"hero.gif": gifArt, "design.json": valid["design.json"]}))
	add("go-hero-long-gif", "hero", submissionTestZip(t, map[string][]byte{"hero.gif": submissionGIFBytes(t, 1100, 0)}))
	add("go-hero-gif-65535-loops", "hero", submissionTestZip(t, map[string][]byte{"hero.gif": submissionGIFBytes(t, 10, 65535)}))
	add("go-hero-wide-png", "hero", submissionTestZip(t, map[string][]byte{"hero.png": submissionPNGBytes(t, 2049, 1)}))
	add("go-hero-png-trailer", "hero", submissionTestZip(t, map[string][]byte{"hero.png": append(submissionPNGBytes(t, 4, 4), 'x')}))
	apng := submissionPNGBytes(t, 4, 4)
	control := []byte("acTL\x00\x00\x00\x01\x00\x00\x00\x00")
	chunk := binary.BigEndian.AppendUint32(nil, 8)
	chunk = binary.BigEndian.AppendUint32(append(chunk, control...), crc32.ChecksumIEEE(control))
	apng = append(append(append([]byte{}, apng[:33]...), chunk...), apng[33:]...)
	add("go-hero-apng", "hero", submissionTestZip(t, map[string][]byte{"hero.png": apng}))
	add("go-hero-empty", "hero", submissionTestZip(t, map[string][]byte{"hero.gif": gifArt, "empty.png": {}}))

	plain := submissionRawZip(t, submissionRawEntry{name: "hero.gif", data: gifArt})
	add("go-raw-plain", "hero", plain)
	method := append([]byte{}, plain...)
	method[8] = 8
	add("go-raw-local-method", "hero", method)
	checksum := append([]byte{}, plain...)
	checksum[14] ^= 1
	add("go-raw-local-crc", "hero", checksum)
	descriptor := submissionRawZip(t, submissionRawEntry{name: "hero.gif", data: gifArt, flags: 8})
	descriptor = append([]byte{}, descriptor...)
	descriptor[30+len("hero.gif")+len(gifArt)+4] ^= 1
	add("go-raw-descriptor", "hero", descriptor)
	add("go-raw-gap", "design", submissionRawZip(t, submissionRawEntry{name: "art.gif", data: gifArt, junk: []byte("hide")}, submissionRawEntry{name: "design.json", data: valid["design.json"]}, submissionRawEntry{name: "emblem.png", data: valid["emblem.png"]}))
	add("go-raw-hidden-tail", "hero", submissionRawZip(t, submissionRawEntry{name: "hero.gif", data: gifArt, junk: []byte("hide")}))
	add("go-raw-encrypted", "hero", submissionRawZip(t, submissionRawEntry{name: "hero.gif", data: gifArt, flags: 1}))
	extra := func() []byte {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		// Info-ZIP's Unix owner field, which `zip` adds by default
		f, _ := w.CreateHeader(&zip.FileHeader{Name: "hero.gif", Method: zip.Store, Extra: []byte{0x75, 0x78, 0x0b, 0x00, 0x01, 0x04, 0xe8, 0x03, 0x00, 0x00, 0x04, 0xe8, 0x03, 0x00, 0x00}})
		f.Write(gifArt)
		w.Close()
		return b.Bytes()
	}()
	add("go-zip-unix-extra", "hero", extra)
	commented := func() []byte {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		w.SetComment("note")
		f, _ := w.Create("hero.gif")
		f.Write(gifArt)
		w.Close()
		return b.Bytes()
	}()
	add("go-zip-comment", "hero", commented)
	add("go-zip-prefixed", "hero", append([]byte("MZ"), plain...))
	return cases
}

// Every inspector fixture and Go-built vector gets the same verdict from both
// policies, and a refusal carries the inspector's own reason.
func TestSubmissionPrecheckMatchesInspector(t *testing.T) {
	seed := submissionJudgeVectors(t, nil)
	var valid map[string][]byte
	for _, v := range seed {
		if v.Name == "valid-design" {
			raw, _ := base64.StdEncoding.DecodeString(v.Zip)
			valid = submissionUnzip(t, raw)
		}
	}
	if valid == nil {
		t.Fatal("inspector fixtures lost valid-design")
	}
	judged := submissionJudgeVectors(t, submissionGoVectors(t, valid))
	for _, v := range judged {
		t.Run(v.Name, func(t *testing.T) {
			raw, err := base64.StdEncoding.DecodeString(v.Zip)
			if err != nil {
				t.Fatal(err)
			}
			findings := submissionInspect(v.Kind, raw)
			for _, f := range findings {
				if f.Rule == "" {
					t.Errorf("finding %q has no plain-words rule", f.Reason)
				}
			}
			if v.OK {
				if len(findings) > 0 {
					t.Fatalf("inspector accepts, local check refuses:\n%v", findings)
				}
				// the whole local route must take what the inspector takes
				pack, err := designReadZip(raw, "")
				if err != nil {
					t.Fatalf("local pack reader refuses an accepted submission: %v", err)
				}
				if v.Kind == "design" {
					if _, err = designValidate(pack); err != nil {
						t.Fatalf("local design check refuses an accepted submission: %v", err)
					}
				}
				return
			}
			if len(findings) == 0 {
				t.Fatalf("inspector refuses (%s: %s), local check accepts", v.Exception, v.Reason)
			}
			// a plain ValueError is a policy.py rule; other exceptions are parser failures
			if v.Exception == "ValueError" && !strings.HasPrefix(v.Reason, "'ascii' codec") {
				for _, f := range findings {
					if f.Reason == v.Reason {
						return
					}
				}
				t.Fatalf("inspector refuses for %q, local findings differ:\n%v", v.Reason, findings)
			}
		})
	}
}

// The Settings message names each file, field and rule, so one attempt shows
// everything to fix.
func TestSubmissionPrecheckListsEveryFinding(t *testing.T) {
	art := submissionGIFBytes(t, 1100, 0)
	spec := []byte(`{"version":1,"name":" Spaced","badge":{"emblem":"emblem.png","title":"T","accent":"#f0781e"},"card":{"palette":{"ink":"#f0e8dc","accent":"#f0781e","plate":"#15100e","rim":"#f0781e"},"art":[{"image":"art.gif","depth":2,"blend":"normal"}],"effects":[],"words":{"tagline":"","epithet":""}}}`)
	raw := submissionTestZip(t, map[string][]byte{"design.json": spec, "art.gif": art, "emblem.png": submissionPNGBytes(t, 300, 300)})
	err := submissionPrecheck("design", raw)
	if err == nil {
		t.Fatal("accepted a pack with three faults")
	}
	for _, want := range []string{"art.gif: an animation can play for at most 20 seconds", "design.json (name): must be 1 to 24 characters", "design.json (art layer 1 depth): depth, strength and speed"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in:\n%s", want, err)
		}
	}
}

// Sizes are this computer's canonical copies of the Menacing pack: the inspector refused the first
// (its archive came to 9,585,517 bytes) and kept the second (7,435,601 bytes).
func TestSubmissionStoredPrecheckCatchesInspectorRefusal(t *testing.T) {
	webp := func(size int, animated bool) []byte {
		data := make([]byte, size)
		copy(data, "RIFF\x00\x00\x00\x00WEBPVP8L")
		if animated {
			copy(data[12:], "VP8X\x0a\x00\x00\x00\x12")
		}
		return data
	}
	pack := func(stills, moving []int) designPack {
		p := designPack{files: map[string][]byte{"design.json": make([]byte, 964), "emblem.png": make([]byte, 156503)}}
		for i, size := range stills {
			p.files[string(rune('a'+i))+".webp"] = webp(size, false)
		}
		for i, size := range moving {
			p.files[string(rune('m'+i))+".webp"] = webp(size, true)
		}
		for name := range p.files {
			p.names = append(p.names, name)
		}
		return p
	}
	refused := pack([]int{949966, 438550, 17094, 225712, 1536858}, []int{3035034, 1646354})
	if err := submissionStoredPrecheck(refused); err == nil || !strings.Contains(err.Error(), "must fit in 8 MB") {
		t.Fatalf("pack the inspector refused passed: %v", err)
	}
	kept := pack([]int{752782, 438550, 17094, 225712, 1391164}, []int{1897320, 1292692})
	if err := submissionStoredPrecheck(kept); err != nil {
		t.Fatalf("pack the inspector kept refused: %v", err)
	}
}

// The submission manifest the client signs is the one the inspector verifies:
// same canonical JSON, signing domain and card id derivation.
func TestSubmissionManifestMatchesInspectorVector(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(submissionInspectorDir, "protocol-vectors.json"))
	if os.IsNotExist(err) {
		t.Skip("inspector source not in this checkout")
	}
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Domain, SeedHex, PublicKey, CanonicalUtf8, Payload, Sig, PayloadSha string
	}
	if err = json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	seed, err := hex.DecodeString(v.SeedHex)
	if err != nil {
		t.Fatal(err)
	}
	pub := badgeDevicePublic(seed)
	if base64.StdEncoding.EncodeToString(pub) != v.PublicKey {
		t.Fatal("device key derivation differs")
	}
	dec := json.NewDecoder(strings.NewReader(v.CanonicalUtf8))
	dec.UseNumber()
	var manifest map[string]any
	if err = dec.Decode(&manifest); err != nil {
		t.Fatal(err)
	}
	if manifest["cardId"] != cardIDText(pub) {
		t.Fatal("card id derivation differs")
	}
	payload, err := cardAccountJSON(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if string(payload) != v.CanonicalUtf8 || base64.StdEncoding.EncodeToString(payload) != v.Payload || cardAccountHash(payload) != v.PayloadSha {
		t.Fatalf("canonical manifest encoding differs:\n%s", payload)
	}
	if base64.StdEncoding.EncodeToString(signDomain(seed, v.Domain, payload)) != v.Sig {
		t.Fatal("manifest signature differs")
	}
}
