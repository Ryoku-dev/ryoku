package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakePactl puts a stub `pactl` on PATH. It answers the three queries the
// reconciler makes from the fixture strings, and appends every move it is asked
// to make to a log so the test can assert on what was actually moved.
func fakePactl(t *testing.T, defaultSink, sinks, sinkInputs string) (moves string) {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(bin, "moves.log")
	script := "#!/bin/sh\n" +
		"case \"$1 $2\" in\n" +
		"'get-default-sink ') printf '%s\\n' '" + defaultSink + "' ;;\n" +
		"'list short') case \"$3\" in\n" +
		"  sinks) printf '%s' '" + sinks + "' ;;\n" +
		"  sink-inputs) printf '%s' '" + sinkInputs + "' ;;\n" +
		"esac ;;\n" +
		"'move-sink-input '*) printf '%s->%s\\n' \"$2\" \"$3\" >> '" + log + "' ;;\n" +
		"esac\n"
	if err := os.WriteFile(filepath.Join(bin, "pactl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func readLog(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return string(b)
}

// fakePwLink puts a stub `pw-link` on PATH that answers `-l` with the fixture,
// the same way fakePactl stubs pactl.
func fakePwLink(t *testing.T, links string) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\n[ \"$1\" = '-l' ] && printf '%s' '" + links + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "pw-link"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

const twoSinks = "30667\talsa_output.analog\tPipeWire\ts32le\tRUNNING\n38922\tbluez_output.bt\tPipeWire\tfloat32le\tIDLE\n"

// Playback already on the default sink is the healthy case: report ok and,
// above all, move nothing.
func TestAudioRoutingLeavesHealthyRoutingAlone(t *testing.T) {
	log := fakePactl(t, "bluez_output.bt", twoSinks, "37475\t38922\t37474\tPipeWire\n")
	if got := reconcileAudioRouting(false); got.status != recOK {
		t.Fatalf("healthy routing should be ok, got %v (%s)", got.status, got.detail)
	}
	if m := readLog(t, log); m != "" {
		t.Errorf("healthy routing must not move anything, moved: %q", m)
	}
}

// The break the shell actually hits: headphones become the default sink while
// the stream stays on the old one, so cava watches a device nothing plays to.
func TestAudioRoutingMovesStrandedPlayback(t *testing.T) {
	log := fakePactl(t, "bluez_output.bt", twoSinks, "37475\t30667\t37474\tPipeWire\n")
	fakePwLink(t, "")

	if got := reconcileAudioRouting(true); got.status != recWouldFix {
		t.Fatalf("check-only should report a fix, got %v (%s)", got.status, got.detail)
	}
	if m := readLog(t, log); m != "" {
		t.Errorf("check-only must not move anything, moved: %q", m)
	}

	got := reconcileAudioRouting(false)
	if got.status != recFixed {
		t.Fatalf("stranded playback should be fixed, got %v (%s)", got.status, got.detail)
	}
	if m := readLog(t, log); !strings.Contains(m, "37475->bluez_output.bt") {
		t.Errorf("stream not moved onto the default sink, log: %q", m)
	}
}

// A deliberate split keeps one stream on the default sink. Guessing at intent
// there would drag an app the user moved on purpose back again, so leave it.
func TestAudioRoutingLeavesDeliberateSplitAlone(t *testing.T) {
	log := fakePactl(t, "bluez_output.bt", twoSinks,
		"37475\t30667\t37474\tPipeWire\n37476\t38922\t37474\tPipeWire\n")
	fakePwLink(t, "")
	if got := reconcileAudioRouting(false); got.status != recOK {
		t.Fatalf("split routing should be left alone, got %v (%s)", got.status, got.detail)
	}
	if m := readLog(t, log); m != "" {
		t.Errorf("split routing must not move anything, moved: %q", m)
	}
}

// Silence is not a fault: with nothing playing there is no routing to judge.
func TestAudioRoutingIgnoresSilence(t *testing.T) {
	log := fakePactl(t, "bluez_output.bt", twoSinks, "")
	if got := reconcileAudioRouting(false); got.status != recOK {
		t.Fatalf("silence should be ok, got %v (%s)", got.status, got.detail)
	}
	if m := readLog(t, log); m != "" {
		t.Errorf("silence must not move anything, moved: %q", m)
	}
}

// Easy Effects plays the stream into its virtual sink and links that sink's
// monitor, through a filter node, into the default sink's playback ports. The
// sound is on the default already: report ok and never move the stream, or the
// effect would just link it back.
func TestAudioRoutingCountsEasyEffectsChainAsDefault(t *testing.T) {
	sinks := "58\teasyeffects_sink\tPipeWire\tfloat32le 2ch 48000Hz\tRUNNING\n" +
		"51834\tbluez_output.bt\tPipeWire\ts16le 2ch 48000Hz\tRUNNING\n"
	log := fakePactl(t, "bluez_output.bt", sinks, "56716\t58\t56715\tPipeWire\n")
	fakePwLink(t, "easyeffects_sink:monitor_FL\n"+
		"  |-> ee_soe_output_level:input_FL\n"+
		"easyeffects_sink:monitor_FR\n"+
		"  |-> ee_soe_output_level:input_FR\n"+
		"ee_soe_output_level:output_FL\n"+
		"  |-> bluez_output.bt:playback_FL\n"+
		"ee_soe_output_level:output_FR\n"+
		"  |-> bluez_output.bt:playback_FR\n"+
		"bluez_output.bt:playback_FL\n"+
		"  |<- ee_soe_output_level:output_FL\n")

	if got := reconcileAudioRouting(true); got.status != recOK {
		t.Fatalf("chained playback should be ok, got %v (%s)", got.status, got.detail)
	}
	if got := reconcileAudioRouting(false); got.status != recOK {
		t.Fatalf("chained playback should be ok in repair mode, got %v (%s)", got.status, got.detail)
	}
	if m := readLog(t, log); m != "" {
		t.Errorf("chained playback must not be moved, moved: %q", m)
	}
}

// Without pw-link on PATH the check must behave exactly as before: judge by
// sink alone, report the stranded stream and move it.
func TestAudioRoutingWithoutPwLinkKeepsOldBehaviour(t *testing.T) {
	log := fakePactl(t, "bluez_output.bt", twoSinks, "37475\t30667\t37474\tPipeWire\n")
	t.Setenv("PATH", filepath.Dir(log))

	if got := reconcileAudioRouting(true); got.status != recWouldFix {
		t.Fatalf("check-only should report a fix, got %v (%s)", got.status, got.detail)
	}
	if got := reconcileAudioRouting(false); got.status != recFixed {
		t.Fatalf("stranded playback should be fixed, got %v (%s)", got.status, got.detail)
	}
	if m := readLog(t, log); !strings.Contains(m, "37475->bluez_output.bt") {
		t.Errorf("stream not moved onto the default sink, log: %q", m)
	}
}

// A link cycle away from the default must not hang the search: the stream is
// still stranded and still moved.
func TestAudioRoutingLinkCycleDoesNotHang(t *testing.T) {
	log := fakePactl(t, "bluez_output.bt", twoSinks, "37475\t30667\t37474\tPipeWire\n")
	fakePwLink(t, "alsa_output.analog:monitor_FL\n"+
		"  |-> loop_node:input_FL\n"+
		"loop_node:output_FL\n"+
		"  |-> alsa_output.analog:playback_FL\n")

	if got := reconcileAudioRouting(true); got.status != recWouldFix {
		t.Fatalf("check-only should report a fix, got %v (%s)", got.status, got.detail)
	}
	if got := reconcileAudioRouting(false); got.status != recFixed {
		t.Fatalf("stranded playback should be fixed, got %v (%s)", got.status, got.detail)
	}
	if m := readLog(t, log); !strings.Contains(m, "37475->bluez_output.bt") {
		t.Errorf("stream not moved onto the default sink, log: %q", m)
	}
}

// fakePactlGroups answers the long lists too, the only ones that carry the
// group a filter's two ends share. Words before the # are in the user's language.
func fakePactlGroups(t *testing.T, log, sinks, sinkInputs string) {
	t.Helper()
	path := filepath.Join(filepath.Dir(log), "pactl")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	long := "'list sinks') printf '%s' '" + sinks + "' ;;\n'list sink-inputs') printf '%s' '" + sinkInputs + "' ;;\n"
	script := strings.Replace(string(b), "'list short')", long+"'list short')", 1)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

const eqSinks = "58\tryoku_equalizer\tPipeWire\tfloat32le 2ch 48000Hz\tRUNNING\n" +
	"60\talsa_output.analog\tPipeWire\ts32le 2ch 48000Hz\tRUNNING\n"

const eqSinksLong = "Ziel #58\n\tName: ryoku_equalizer\n\t\tnode.link-group = \"filter-chain-7-1\"\n\n" +
	"Ziel #60\n\tName: alsa_output.analog\n"

const eqInputsLong = "Ziel-Eingabe #90\n\t\tnode.name = \"ryoku_equalizer_out\"\n\t\tnode.link-group = \"filter-chain-7-1\"\n\n" +
	"Ziel-Eingabe #91\n\t\tnode.name = \"mpv\"\n"

// With the equalizer as the default sink, its own output is a stream on the
// real card (#1330). That is the way out of the default, not a stray stream.
func TestAudioRoutingIgnoresTheDefaultSinksOwnOutput(t *testing.T) {
	log := fakePactl(t, "ryoku_equalizer", eqSinks, "90\t60\t89\tPipeWire\n")
	fakePactlGroups(t, log, eqSinksLong, eqInputsLong)
	fakePwLink(t, "")
	for _, checkOnly := range []bool{true, false} {
		if got := reconcileAudioRouting(checkOnly); got.status != recOK {
			t.Fatalf("the equalizer's own output should be ok, got %v (%s)", got.status, got.detail)
		}
	}
	if m := readLog(t, log); m != "" {
		t.Errorf("the equalizer must not be moved onto itself, moved: %q", m)
	}
}

// A real stray stream beside it is still found, and only that one moves.
func TestAudioRoutingMovesOnlyTheStreamBesideAFilter(t *testing.T) {
	log := fakePactl(t, "ryoku_equalizer", eqSinks, "90\t60\t89\tPipeWire\n91\t60\t92\tPipeWire\n")
	fakePactlGroups(t, log, eqSinksLong, eqInputsLong)
	fakePwLink(t, "")
	if got := reconcileAudioRouting(false); got.status != recFixed {
		t.Fatalf("the stray stream should be fixed, got %v (%s)", got.status, got.detail)
	}
	if m := readLog(t, log); m != "91->ryoku_equalizer\n" {
		t.Errorf("only the stray stream moves, moved: %q", m)
	}
}
