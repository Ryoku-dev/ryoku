package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"unicode/utf8"

	"ryoku/oni/client"
	"ryoku/oni/wire"
)

// maxTextInput bounds the {"text": ...} object context and ask read.
const maxTextInput = 64 << 10

// dial connects to side as this invocation: its harness session from
// ONI_SESSION and its working directory, plus whatever meta the verb adds.
func (c *cli) dial(side wire.Side, meta wire.Meta) (*client.Conn, error) {
	if side == wire.SideAdmin {
		if err := adminReachable(); err != nil {
			return nil, err
		}
	}
	conn, err := client.Dial(c.ctx, side)
	if err != nil {
		return nil, err
	}
	conn.SetSession(os.Getenv("ONI_SESSION"))
	if meta.Cwd == "" {
		meta.Cwd, _ = os.Getwd()
	}
	conn.SetMeta(&meta)
	return conn, nil
}

// adminReachable refuses at once, without asking the shell to start
// anything, when this runs inside a harness session whose shield leaves out
// the admin socket: nothing there can reach it, so waiting would only end
// in a confusing failure.
func adminReachable() error {
	if os.Getenv("ONI_SESSION") == "" {
		return nil
	}
	path, err := client.SocketPath(wire.SideAdmin)
	if err != nil {
		return nil
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var agent []string
	for _, v := range verbs {
		if v.kind == agentVerb {
			agent = append(agent, v.name)
		}
	}
	return errors.New("This command is for the person at the desktop. Inside a shielded session only the agent commands work: " + strings.Join(agent, ", ") + ".")
}

// call sends one request on a fresh connection and decodes its result.
func (c *cli) call(side wire.Side, op string, args, result any) error {
	conn, err := c.dial(side, wire.Meta{})
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Call(c.ctx, op, args, result)
}

// show sends one request and prints its result, typed as T, as one line.
func show[T any](c *cli, side wire.Side, op string, args any) error {
	var out T
	if err := c.call(side, op, args, &out); err != nil {
		return err
	}
	return c.print(out)
}

// print writes v as one JSON line, the shape every caller of ryoni reads.
func (c *cli) print(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = c.stdout.Write(append(data, '\n'))
	return err
}

// readText reads the {"text": ...} object context and ask take on stdin.
func readText(r io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxTextInput+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxTextInput {
		return "", errors.New("The input is larger than 64 KiB.")
	}
	if !utf8.Valid(data) {
		return "", errors.New("The input is not valid UTF-8.")
	}
	var input struct {
		Text string `json:"text"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF {
		return "", errors.New(`The input must be one JSON object such as {"text": "..."}.`)
	}
	if strings.TrimSpace(input.Text) == "" {
		return "", errors.New("The input has no text.")
	}
	return input.Text, nil
}

// noArgs refuses words a verb does not take.
func noArgs(args []string, usage string) error {
	if len(args) != 0 {
		return usagef(usage, "%q is not something this verb takes.", args[0])
	}
	return nil
}
