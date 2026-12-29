package doctor

import (
	"os/exec"
	"strings"

	i18n "ryoku-i18n"
)

// ---- reconciler: playback stranded off the default sink -----------------------
//
// Connecting a headset makes it the default sink, but PipeWire's stream-restore
// remembers a device per application, so a stream that was already running keeps
// the old one. Sound then comes out of the wrong device, and every analyser in
// the shell goes flat at once: cava reads the DEFAULT sink's monitor (source =
// auto), so it is watching a device nothing is playing to. Nothing logs an error
// -- the bars just sit at zero.
//
// Only the unambiguous case is healed: the default sink carries no stream at all
// while another one carries every stream. A deliberate split (some apps moved on
// purpose, others left alone) keeps a stream on the default and is left alone.

type sinkInput struct{ id, sink string }

// pactlSinkInputs lists playing streams as (input id, sink id) pairs. `pactl
// list short sink-inputs` prints them one per line, id first and sink second.
func pactlSinkInputs() []sinkInput {
	out, err := exec.Command("pactl", "list", "short", "sink-inputs").Output()
	if err != nil {
		return nil
	}
	var got []sinkInput
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 {
			got = append(got, sinkInput{id: f[0], sink: f[1]})
		}
	}
	return got
}

// pactlSinks maps each sink's numeric index to its name, since sink-inputs
// report the index while the default sink and PipeWire links use names.
func pactlSinks() map[string]string {
	out, err := exec.Command("pactl", "list", "short", "sinks").Output()
	if err != nil {
		return nil
	}
	got := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 {
			got[f[0]] = f[1]
		}
	}
	return got
}

// pactlLinkGroups maps an index to its node.link-group for `sinks` or
// `sink-inputs`. The two ends of one filter share the group.
func pactlLinkGroups(kind string) map[string]string {
	out, err := exec.Command("pactl", "list", kind).Output()
	if err != nil {
		return nil
	}
	got := map[string]string{}
	id := ""
	for _, line := range strings.Split(string(out), "\n") {
		if line != "" && line[0] != ' ' && line[0] != '\t' {
			// "Sink Input #90"; the words are translated, the number is not
			id = line[strings.LastIndex(line, "#")+1:]
		} else if v, ok := strings.CutPrefix(strings.TrimSpace(line), "node.link-group = "); ok {
			got[id] = strings.Trim(v, `"`)
		}
	}
	return got
}

// pwLinkNodes reads `pw-link -l` once into a node-level graph: an unindented
// line names a port, the "|->" lines under it name the ports it feeds, and a
// node is a port name without its channel suffix. Nil when pw-link is absent
// or fails, so callers fall back to judging by sink alone.
func pwLinkNodes() map[string][]string {
	out, err := exec.Command("pw-link", "-l").Output()
	if err != nil {
		return nil
	}
	node := func(port string) string {
		if i := strings.LastIndex(port, ":"); i >= 0 {
			return port[:i]
		}
		return port
	}
	graph := map[string][]string{}
	var cur string
	for _, line := range strings.Split(string(out), "\n") {
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, "|->"):
			if cur != "" {
				from := node(cur)
				graph[from] = append(graph[from], node(strings.TrimSpace(t[3:])))
			}
		case t == "" || strings.HasPrefix(t, "|<-"):
		default:
			cur = t
		}
	}
	return graph
}

// sinkReaches reports whether audio fed into node from arrives at node to
// through the link graph. The visited set keeps cycles finite.
func sinkReaches(graph map[string][]string, from, to string) bool {
	seen := map[string]bool{from: true}
	queue := []string{from}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if n == to {
			return true
		}
		for _, next := range graph[n] {
			if !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	return false
}

func reconcileAudioRouting(checkOnly bool) recResult {
	if _, err := exec.LookPath("pactl"); err != nil {
		return okRes(i18n.T("pactl absent, nothing to check"))
	}
	out, err := exec.Command("pactl", "get-default-sink").Output()
	if err != nil {
		return okRes(i18n.T("no PipeWire session to inspect"))
	}
	def := strings.TrimSpace(string(out))
	if def == "" {
		return okRes(i18n.T("no default sink set"))
	}
	sinks := pactlSinks()
	idx := ""
	for i, name := range sinks {
		if name == def {
			idx = i
		}
	}
	if idx == "" {
		return okRes(i18n.T("default sink %s not listed"), def)
	}

	inputs := pactlSinkInputs()
	if len(inputs) == 0 {
		return okRes(i18n.T("nothing playing"))
	}
	ownGroup := pactlLinkGroups("sinks")[idx]
	var groups map[string]string
	if ownGroup != "" {
		groups = pactlLinkGroups("sink-inputs")
	}
	var stranded []string
	var links map[string][]string
	loaded := false
	for _, in := range inputs {
		if in.sink == idx {
			return okRes(i18n.T("playback is on the default sink"))
		}
		// the equalizer as the default sink plays to the card through its own output
		if ownGroup != "" && groups[in.id] == ownGroup {
			continue
		}
		// Effects sinks like Easy Effects take a stream on a virtual sink and
		// link its audio back into the default sink, possibly through filter
		// nodes. That sound is on the default already, and moving the stream
		// would only fight the effect, which links it straight back.
		if !loaded {
			links, loaded = pwLinkNodes(), true
		}
		if links != nil && sinkReaches(links, sinks[in.sink], def) {
			return okRes(i18n.T("playback is on the default sink"))
		}
		stranded = append(stranded, in.id)
	}
	if len(stranded) == 0 {
		return okRes(i18n.T("nothing playing"))
	}

	if checkOnly {
		return wouldRes(i18n.T("%d stream(s) playing off the default sink %s"), len(stranded), def).
			withFix("ryoku doctor")
	}
	moved := 0
	for _, id := range stranded {
		if exec.Command("pactl", "move-sink-input", id, def).Run() == nil {
			moved++
		}
	}
	if moved == 0 {
		return warnRes(i18n.T("%d stream(s) playing off the default sink %s"), len(stranded), def).
			withFix("pactl move-sink-input %s %s", stranded[0], def)
	}
	return fixedRes(i18n.T("moved %d stream(s) onto the default sink %s"), moved, def)
}
