package speak

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"ryoku/oni/wire"
)

// TestRealPiperSpeaksASentence runs the real Piper program when one is
// there: ONI_TEST_PIPER names the program (else piper-tts on PATH) and
// ONI_TEST_PIPER_VOICE a .onnx voice (else the default voice in the system
// voice folders).
func TestRealPiperSpeaksASentence(t *testing.T) {
	prog := os.Getenv("ONI_TEST_PIPER")
	if prog == "" {
		var err error
		if prog, err = exec.LookPath(PiperProgram); err != nil {
			t.Skip("no Piper program: set ONI_TEST_PIPER or install piper-tts-bin")
		}
	}
	model := os.Getenv("ONI_TEST_PIPER_VOICE")
	if model == "" {
		for _, dir := range dataDirs() {
			if p := filepath.Join(dir, DefaultPiperVoice+".onnx"); fileExists(p) {
				model = p
				break
			}
		}
	}
	if model == "" {
		t.Skip("no Piper voice: set ONI_TEST_PIPER_VOICE or install piper-voice-en-us-ljspeech")
	}
	voice, err := piperVoice("piper:test", model)
	if err != nil {
		t.Fatal(err)
	}
	p := Piper{Lookup: func(string) (string, error) { return prog, nil }}
	slow, err := p.Synthesize(context.Background(), Job{Voice: voice, Text: "Hello from Ryoku.", Speed: 1, Settings: Defaults()})
	if err != nil {
		t.Fatal(err)
	}
	if slow.Rate != 22050 || len(slow.Data) < slow.Rate/2 || len(slow.Data)%2 != 0 {
		t.Fatalf("Piper made %d bytes at %d Hz", len(slow.Data), slow.Rate)
	}
	fast, err := p.Synthesize(context.Background(), Job{Voice: voice, Text: "Hello from Ryoku.", Speed: 2, Settings: wire.HelperTTSSettings{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(fast.Data)*10 > len(slow.Data)*7 {
		t.Errorf("at twice the speed the sound is %d bytes, at the voice's own pace %d", len(fast.Data), len(slow.Data))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.Synthesize(ctx, Job{Voice: voice, Text: "Never.", Speed: 1}); err == nil {
		t.Error("a cancelled sentence still made sound")
	}
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}
