// Command standin plays ryoni-app --prompt for the end-to-end tests: it
// answers the keeper's passphrase prompt on fd 3 from a script file in the
// home folder and records every question it was asked, so a test can drive
// Kura's prompt without a window. It is built as ryoni-app beside onid in a
// throwaway home only.
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"ryoku/oni/wire"
)

// scriptName and logName live in $HOME. The script is a JSON array of
// answers; the n-th question ever asked gets the n-th answer, and a question
// past the end is cancelled.
const (
	scriptName = "prompt-script.json"
	logName    = "prompt-log.jsonl"
)

type question struct {
	Kind      string   `json:"kind"`
	Title     string   `json:"title"`
	Lines     []string `json:"lines"`
	Requester string   `json:"requester"`
	Item      string   `json:"item"`
	Target    string   `json:"target"`
	Choices   []string `json:"choices"`
	Attempt   int      `json:"attempt"`
}

type answer struct {
	Passphrase string `json:"passphrase,omitempty"`
	Choice     string `json:"choice,omitempty"`
	Cancel     bool   `json:"cancel,omitempty"`
}

// entry is one line of the log: the question and the keeper's reply to the
// answer, with the passphrase left out.
type entry struct {
	Question question        `json:"question"`
	Answered string          `json:"answered"`
	Verdict  json.RawMessage `json:"verdict,omitempty"`
}

func main() {
	if len(os.Args) != 2 || os.Args[1] != "--prompt" || os.Getenv("ONI_PROMPT_FD") != "3" {
		fmt.Fprintln(os.Stderr, "standin: only ryoni-app --prompt with ONI_PROMPT_FD=3 is played here.")
		os.Exit(2)
	}
	if err := serve(); err != nil {
		fmt.Fprintln(os.Stderr, "standin:", err)
		os.Exit(1)
	}
}

func serve() error {
	home := os.Getenv("HOME")
	f := os.NewFile(3, "prompt channel")
	conn, err := net.FileConn(f)
	f.Close()
	if err != nil {
		return err
	}
	defer conn.Close()
	var script []answer
	if data, err := os.ReadFile(filepath.Join(home, scriptName)); err == nil {
		if err := json.Unmarshal(data, &script); err != nil {
			return err
		}
	}
	// The keeper asks once; after a refusal with tries left it waits for
	// another answer on the same channel, with no new question.
	frame, err := wire.ReadFrame(conn)
	if err != nil {
		return nil
	}
	var q question
	if frame.Type != wire.FrameMessage || json.Unmarshal(frame.Payload, &q) != nil {
		return fmt.Errorf("the keeper sent a frame that is not a question")
	}
	for {
		n, err := asked(home)
		if err != nil {
			return err
		}
		a := answer{Cancel: true}
		if n < len(script) {
			a = script[n]
		}
		data, _ := json.Marshal(a)
		if err := wire.WriteFrame(conn, wire.FrameMessage, data); err != nil {
			return err
		}
		e := entry{Question: q, Answered: describe(a)}
		if !a.Cancel {
			if reply, err := wire.ReadFrame(conn); err == nil && reply.Type == wire.FrameMessage {
				e.Verdict = append(json.RawMessage(nil), reply.Payload...)
			}
		}
		if err := record(home, e); err != nil {
			return err
		}
		if a.Cancel || a.Choice == "deny" || verdictOK(e.Verdict) || !moreTries(e.Verdict) {
			return nil
		}
	}
}

func describe(a answer) string {
	if a.Cancel {
		return "cancel"
	}
	return "passphrase:" + strconv.Itoa(len(a.Passphrase)) + " choice:" + a.Choice
}

func verdictOK(v json.RawMessage) bool {
	var r struct {
		OK bool `json:"ok"`
	}
	return json.Unmarshal(v, &r) == nil && r.OK
}

func moreTries(v json.RawMessage) bool {
	var r struct {
		Left int `json:"left"`
	}
	return json.Unmarshal(v, &r) == nil && r.Left > 0
}

// asked counts the questions answered so far, across every start.
func asked(home string) (int, error) {
	data, err := os.ReadFile(filepath.Join(home, logName))
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return strings.Count(string(data), "\n"), nil
}

func record(home string, e entry) error {
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(home, logName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}
