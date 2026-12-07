package main

import (
	"errors"
	"io"
	"slices"
	"unicode/utf8"
)

// chatToolUsage is `ryoni tool chat`, the verbs a harness running in an Oni
// chat uses to start, follow and read other chats.
const chatToolUsage = "tool chat new [--title T] [--harness H] [--mode read-only|ask|auto] -- <task|-> | list | read <id> [--since SEQ] [--limit N] | send <id> -- <text|-> | wait <id> [--timeout SECONDS] | stop <id>"

// maxChatToolText leaves room in a tool request for the rest of its argv.
const maxChatToolText = 48 << 10

// chatToolArgs prepares `ryoni tool chat <verb>` on the client side: a task
// or message given as "-" after "--" is read from standard input, so a long
// one needs no quoting. onid checks everything else.
func chatToolArgs(c *cli, args []string) ([]string, error) {
	if len(args) < 2 {
		return nil, usagef(chatToolUsage, "Name a chat verb: new, list, read, send, wait or stop.")
	}
	if !slices.Contains([]string{"new", "list", "read", "send", "wait", "stop"}, args[1]) {
		return nil, usagef(chatToolUsage, "%q is not a chat verb.", args[1])
	}
	n := len(args)
	if n < 4 || args[n-1] != "-" || args[n-2] != "--" {
		return args, nil
	}
	data, err := io.ReadAll(io.LimitReader(c.stdin, maxChatToolText+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxChatToolText {
		return nil, errors.New("The text on standard input is larger than 48 KiB.")
	}
	if !utf8.Valid(data) {
		return nil, errors.New("The text on standard input is not valid UTF-8.")
	}
	return append(slices.Clone(args[:n-1]), string(data)), nil
}
