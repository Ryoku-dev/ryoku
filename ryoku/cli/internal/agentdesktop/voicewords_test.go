package agentdesktop

import "testing"

// Every English phrase in easyspeak's command list (docs/commands.md, as of
// November 2026) reaches one of Ryoku's own rules rather than Ryoni. Left out
// on purpose: head tracking, qutebrowser's own settings (fix or restore
// rendering, allow or block ads), browser mode, the About box and quitting
// easyspeak, which have no counterpart here.
func TestEasyspeakPhrasesAreHeard(t *testing.T) {
	for _, phrase := range []string{
		// mouse grid
		"grid", "5", "3 7 5", "click", "double click", "right click", "middle click", "up", "left 5",
		"down 3", "scroll up", "scroll down 3", "scroll left", "scroll right", "mark", "drag", "again", "close",
		// browser
		"numbers", "hints", "zero two", "new tab", "close tab", "next tab", "switch tab", "last tab",
		"previous tab", "tab 3", "close tab 3", "undo tab", "back", "forward", "reload", "page up",
		"page down", "top", "bottom", "find cats", "find next", "find previous", "search cats",
		"go to example.com", "open youtube", "enter", "press tab", "press escape", "press down five",
		// keys while writing
		"backspace", "backspace five", "scratch that", "tab", "escape", "press down", "new line",
		"new paragraph",
		// apps and folders
		"open firefox", "close firefox", "open terminal", "close terminal", "open files",
		"open file manager", "close files", "close downloads", "open documents", "open downloads",
		"open pictures", "open music", "open videos", "open projects", "open home", "open desktop",
		"open trash",
		// media and system
		"play", "resume", "pause", "stop the music", "next", "skip", "previous", "volume up",
		"volume down", "louder", "quieter", "very loud", "very silent", "mute", "brightness up",
		"brightness down", "do not disturb on", "do not disturb off", "wifi on", "wireless off",
		"airplane mode on", "flight mode off", "bluetooth on", "bluetooth off",
		// listening
		"help", "go to sleep", "stop listening", "deactivate yourself", "require wake word",
		"free listening",
	} {
		if rule, _, ok := findVoiceRule(phrase); !ok || rule.run == nil {
			t.Errorf("%q is not heard as a command", phrase)
		}
	}
}

// The other four languages easyspeak takes read as the English command.
func TestForeignCommandsBecomeEnglish(t *testing.T) {
	for heard, want := range map[string]string{
		"Öffne Firefox.":             "open firefox",
		"Firefox öffnen":             "open firefox",
		"Lautstärke auf vierzig":     "volume to 40",
		"WLAN aus":                   "wi-fi off",
		"Bluetooth einschalten":      "bluetooth on",
		"Nächstes Lied":              "next song",
		"Geh schlafen.":              "go to sleep",
		"Ouvre les téléchargements.": "open downloads",
		"Baisse le son":              "quieter",
		"Active le mode avion":       "turn on airplane mode",
		"Ferme Firefox":              "close firefox",
		"Abre el escritorio":         "open desktop",
		"Vete a dormir":              "go to sleep",
		"Siguiente canción":          "next song",
		"Apri il cestino":            "open trash",
		"Alza il volume":             "louder",
		"Spegni il wifi":             "turn off wifi",
	} {
		rule, m, ok := findVoiceRule(heard)
		if !ok || rule.run == nil || m[0] != want {
			t.Errorf("%q read as %q, want %q", heard, m, want)
		}
	}
	// English is read as it was said, and a question still goes to Ryoni
	if _, m, _ := findVoiceRule("open die hard"); m[2] != "die hard" {
		t.Errorf("open die hard read as %q", m)
	}
	if _, _, ok := findVoiceRule("what is the weather in Lima"); ok {
		t.Error("a question in English must not turn into a command")
	}
}
