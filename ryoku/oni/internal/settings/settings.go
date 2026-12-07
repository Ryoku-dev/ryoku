// Package settings reads and writes the oni object of the desktop settings
// file and Oni's own JSON files. The shell daemon writes the same file, so
// every write here takes the lock it takes and renames into place as it does.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"ryoku/oni/internal/paths"
)

// DefaultGatePort is the Gate's port when the settings name none.
const DefaultGatePort = 4102

// Gate is oni.gate: the shell reads it to hold the Gate's ports.
type Gate struct {
	On   bool `json:"on"`
	Port int  `json:"port"`
}

// Oni is the oni object of shell.json.
type Oni struct {
	On         bool   `json:"on"`
	FullAccess bool   `json:"fullAccess"`
	Harness    string `json:"harness"`
	Model      string `json:"model"`
	Provider   string `json:"provider"`
	Thinking   string `json:"thinking"`
	// Harnesses is the registry array as stored, with keys sorted and spacing
	// removed so two reads of the same registry compare equal.
	Harnesses json.RawMessage `json:"harnesses"`
	Shield    bool            `json:"shield"`
	// ShieldHide are extra paths the user wants hidden from shielded sessions.
	ShieldHide []string `json:"shieldHide"`
	Gate       Gate     `json:"gate"`
	LogText    bool     `json:"logText"`
	// Browser is the browser use switch; off by default.
	Browser bool `json:"browser"`
	// Chat is oni.chat: how Oni keeps the harness chats it hosts.
	Chat Chat `json:"chat"`
	// Helper is oni.helper: Oni Helper, off by default.
	Helper Helper `json:"helper"`
}

// DefaultChatIdleStop is how many minutes a chat's harness may sit idle
// before Oni stops it, when the settings name no other.
const DefaultChatIdleStop = 15

// MaxChatIdleStop bounds the idle minutes a person may set: one day.
const MaxChatIdleStop = 24 * 60

// Chat is oni.chat.
type Chat struct {
	// History keeps transcripts on disk, redacted; off makes every new
	// chat temporary. On by default.
	History bool `json:"history"`
	// IdleStopMinutes is how long a chat's harness may sit with no turn and
	// no open permission before Oni stops it; 0 never stops it.
	IdleStopMinutes int `json:"idleStopMinutes"`
}

// Defaults is what Oni uses for every key the file leaves out.
func Defaults() Oni {
	return Oni{
		Shield:  true,
		Gate:    Gate{Port: DefaultGatePort},
		LogText: true,
		Chat:    Chat{History: true, IdleStopMinutes: DefaultChatIdleStop},
		Helper:  helperDefaults(),
	}
}

// Read returns the oni object with a default for every missing key and for
// every key whose value has the wrong type. A missing file gives the
// defaults; a file that does not parse gives the defaults and an error.
func Read() (Oni, error) {
	b, err := os.ReadFile(paths.ShellJSON())
	if errors.Is(err, os.ErrNotExist) {
		return Defaults(), nil
	}
	if err != nil {
		return Defaults(), fmt.Errorf("could not read the desktop settings: %w", err)
	}
	return decode(b)
}

// Enabled reports whether Oni is switched on. An unreadable file counts as
// off, because off is Oni's default.
func Enabled() bool {
	oni, err := Read()
	return err == nil && oni.On
}

func decode(b []byte) (Oni, error) {
	out := Defaults()
	var file map[string]json.RawMessage
	if err := json.Unmarshal(b, &file); err != nil || file == nil {
		return out, errors.New("the desktop settings file is not valid JSON, so Oni uses its defaults")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(file["oni"], &fields) != nil {
		return out, nil
	}
	field(fields, "on", &out.On)
	field(fields, "fullAccess", &out.FullAccess)
	field(fields, "harness", &out.Harness)
	field(fields, "model", &out.Model)
	field(fields, "provider", &out.Provider)
	field(fields, "thinking", &out.Thinking)
	field(fields, "shield", &out.Shield)
	field(fields, "logText", &out.LogText)
	field(fields, "shieldHide", &out.ShieldHide)
	field(fields, "browser", &out.Browser)
	var chat map[string]json.RawMessage
	if json.Unmarshal(fields["chat"], &chat) == nil {
		field(chat, "history", &out.Chat.History)
		var idle int
		if json.Unmarshal(chat["idleStopMinutes"], &idle) == nil && idle >= 0 && idle <= MaxChatIdleStop {
			out.Chat.IdleStopMinutes = idle
		}
	}
	decodeHelper(fields["helper"], &out.Helper)
	out.Harnesses = canonicalArray(fields["harnesses"])
	var gate map[string]json.RawMessage
	if json.Unmarshal(fields["gate"], &gate) == nil {
		field(gate, "on", &out.Gate.On)
		var port int
		if json.Unmarshal(gate["port"], &port) == nil && port > 0 && port < 65536 {
			out.Gate.Port = port
		}
	}
	return out, nil
}

// field keeps the default in *dst unless the stored value has the right type.
func field[T any](fields map[string]json.RawMessage, key string, dst *T) {
	raw, ok := fields[key]
	if !ok {
		return
	}
	var v T
	if json.Unmarshal(raw, &v) == nil && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		*dst = v
	}
}

// canonicalArray re-encodes a JSON array with sorted keys and exact numbers,
// or returns nil when raw is not an array.
func canonicalArray(raw json.RawMessage) json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var list []any
	if len(raw) == 0 || dec.Decode(&list) != nil || list == nil {
		return nil
	}
	out, err := json.Marshal(list)
	if err != nil {
		return nil
	}
	return out
}
