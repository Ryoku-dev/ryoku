package keeper

import (
	"encoding/json"
	"net"
	"os"

	"ryoku/oni/wire"
)

// promptScript is how a fake prompt window answers, one answer per ask.
type promptScript struct {
	Log     string         `json:"log"`
	Answers []scriptAnswer `json:"answers"`
}

// scriptAnswer is one answer; Close ends the window without one.
type scriptAnswer struct {
	Passphrase string `json:"passphrase,omitempty"`
	Choice     string `json:"choice,omitempty"`
	Cancel     bool   `json:"cancel,omitempty"`
	Close      bool   `json:"close,omitempty"`
}

// promptRecord is what one fake window saw: its environment, its argv,
// every ask and every reply from the keeper, and whether a message broke
// the protocol.
type promptRecord struct {
	Env     []string          `json:"env"`
	Argv    []string          `json:"argv"`
	Asks    []promptAsk       `json:"asks"`
	Replies []json.RawMessage `json:"replies"`
	Broken  bool              `json:"broken"`
}

// fakePrompt is the test binary started as the prompt window. It speaks
// the prompt protocol on fd 3 and appends what it saw to the script's log.
func fakePrompt(scriptPath string) int {
	raw, err := os.ReadFile(scriptPath)
	if err != nil {
		return 2
	}
	var script promptScript
	if err := json.Unmarshal(raw, &script); err != nil {
		return 2
	}
	rec := promptRecord{Env: os.Environ(), Argv: os.Args, Asks: []promptAsk{}, Replies: []json.RawMessage{}}
	defer func() {
		line, _ := json.Marshal(rec)
		f, err := os.OpenFile(script.Log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err == nil {
			f.Write(append(line, '\n'))
			f.Close()
		}
	}()
	file := os.NewFile(3, "prompt")
	conn, err := net.FileConn(file)
	file.Close()
	if err != nil {
		return 2
	}
	defer conn.Close()
	// the question comes once; then each answer gets one reply, read the
	// way the real window reads it, refusing unknown fields
	f, err := wire.ReadFrame(conn)
	if err != nil {
		return 0
	}
	var ask promptAsk
	if json.Unmarshal(f.Payload, &ask) != nil {
		return 2
	}
	rec.Asks = append(rec.Asks, ask)
	for _, answer := range script.Answers {
		if answer.Close {
			return 0
		}
		data, _ := json.Marshal(promptAnswer{Passphrase: answer.Passphrase, Choice: answer.Choice, Cancel: answer.Cancel})
		if wire.WriteFrame(conn, wire.FrameMessage, data) != nil || answer.Cancel {
			return 0
		}
		f, err = wire.ReadFrame(conn)
		if err != nil {
			return 0
		}
		rec.Replies = append(rec.Replies, json.RawMessage(f.Payload))
		var reply struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
			Left    int    `json:"left"`
		}
		if wire.DecodeArgs(f.Payload, &reply) != nil {
			rec.Broken = true
			return 3
		}
		if reply.OK || reply.Left == 0 {
			return 0
		}
	}
	return 0
}
