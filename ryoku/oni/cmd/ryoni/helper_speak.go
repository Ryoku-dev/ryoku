package main

import (
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"

	"ryoku/oni/wire"
)

const helperSpeakUsage = "helper speak [--voice=ID] [--speed=N] [--no-wait] [--json] [text...] | helper speak stop [run] | " +
	"helper voices | helper voice add <path> | helper voice remove <id>"

// helperSpeakVerb is read aloud: args start at speak, voices or voice.
func helperSpeakVerb(c *cli, args []string) error {
	if len(args) == 0 {
		return usagef(helperSpeakUsage, "Name a read-aloud verb.")
	}
	verb, rest := args[0], args[1:]
	switch verb {
	case "speak":
		if len(rest) > 0 && rest[0] == "stop" {
			if len(rest) > 2 {
				return usagef(helperSpeakUsage, "helper speak stop takes at most one run id.")
			}
			stop := wire.HelperSpeakStopArgs{}
			if len(rest) == 2 {
				stop.Run = rest[1]
			}
			return c.call(wire.SideAdmin, wire.OpHelperSpeakStop, stop, nil)
		}
		return helperSpeak(c, rest)
	case "voices":
		if err := noArgs(rest, helperSpeakUsage); err != nil {
			return err
		}
		return show[wire.HelperVoicesResult](c, wire.SideAdmin, wire.OpHelperVoices, wire.Empty{})
	case "voice":
		switch {
		case len(rest) == 2 && rest[0] == "add":
			return show[wire.HelperVoice](c, wire.SideAdmin, wire.OpHelperVoiceAdd, wire.HelperVoiceAddArgs{Path: rest[1]})
		case len(rest) == 2 && rest[0] == "remove":
			return c.call(wire.SideAdmin, wire.OpHelperVoiceRemove, wire.HelperVoiceRemoveArgs{ID: rest[1]}, nil)
		}
		return usagef(helperSpeakUsage, "Say helper voice add <path>, or helper voice remove <id>.")
	}
	return usagef(helperSpeakUsage, "%q is not a read-aloud verb.", verb)
}

// helperSpeak reads a text aloud and, unless told not to wait, prints each
// event as one JSON line until the reading ends: exit 0 when it read to the
// end, 3 when stopped, 1 when it failed. A signal stops the reading.
func helperSpeak(c *cli, args []string) error {
	var a wire.HelperSpeakArgs
	wait, fromJSON := true, false
	var words []string
	for _, arg := range args {
		name, value, hasValue := strings.Cut(arg, "=")
		switch {
		case arg == "--no-wait":
			wait = false
		case arg == "--json":
			fromJSON = true
		case hasValue && name == "--voice":
			a.Voice = value
		case hasValue && name == "--speed":
			f, err := strconv.ParseFloat(value, 64)
			if err != nil {
				return usagef(helperSpeakUsage, "%q is not a speed.", value)
			}
			a.Speed = f
		case strings.HasPrefix(arg, "--"):
			return usagef(helperSpeakUsage, "%q is not a helper speak option.", arg)
		default:
			words = append(words, arg)
		}
	}
	switch {
	case fromJSON:
		if len(words) > 0 {
			return usagef(helperSpeakUsage, "With --json the text comes on stdin, not as words.")
		}
		voice, speed := a.Voice, a.Speed
		if err := readObject(c.stdin, wire.HelperSpeakTextMax+4<<10, &a, `{"text": "...", "voice": "piper:en_US-ljspeech-medium"}`); err != nil {
			return err
		}
		if voice != "" {
			a.Voice = voice
		}
		if speed != 0 {
			a.Speed = speed
		}
	case len(words) > 0:
		a.Text = strings.Join(words, " ")
	default:
		data, err := io.ReadAll(io.LimitReader(c.stdin, wire.HelperSpeakTextMax+1))
		if err != nil {
			return err
		}
		if len(data) > wire.HelperSpeakTextMax {
			return errors.New("The text is too long to read aloud in one go.")
		}
		a.Text = string(data)
	}
	if strings.TrimSpace(a.Text) == "" {
		return usagef(helperSpeakUsage, "Give the text to read, as words or on stdin.")
	}
	if !wait {
		a.Wait = false
		return show[wire.HelperSpeakResult](c, wire.SideAdmin, wire.OpHelperSpeak, a)
	}
	a.Wait = true
	conn, err := c.dial(wire.SideAdmin, wire.Meta{})
	if err != nil {
		return err
	}
	defer conn.Close()
	s := conn.Stream(c.ctx, wire.OpHelperSpeak, a)
	defer s.Close()
	var last wire.HelperSpeakEvent
	for {
		part, err := s.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if part.Event != wire.TopicHelperSpeak {
			continue
		}
		var ev wire.HelperSpeakEvent
		if json.Unmarshal(part.Data, &ev) != nil {
			continue
		}
		last = ev
		if err := c.print(ev); err != nil {
			return err
		}
	}
	if err := s.Result(nil); err != nil {
		return err
	}
	switch {
	case last.Kind == wire.HelperSpeakDone && last.Stopped:
		return exitCode(helperCancelledExit)
	case last.Kind == wire.HelperSpeakDone:
		return nil
	case last.Error != "":
		return errors.New(last.Error)
	}
	return errors.New("The reading ended before it finished.")
}
