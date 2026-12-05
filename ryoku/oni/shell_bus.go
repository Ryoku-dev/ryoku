package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
)

// shellBusCall uses the desktop's existing per-user bus; a caller cannot choose
// which process the daemon starts or provide it an environment.
func shellBusCall(ctx context.Context, client, method string, args any) (json.RawMessage, error) {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if base == "" {
		return nil, errors.New("desktop socket unavailable")
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(base, "ryoku-shell.sock"))
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if _, err := fmt.Fprintf(conn, "bus {\"v\":1,\"client\":%q,\"pid\":%d}\n", client, os.Getpid()); err != nil {
		return nil, err
	}
	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 4096), maxOutput)
	read := func(v any) error {
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return err
			}
			return io.ErrUnexpectedEOF
		}
		return json.Unmarshal(scanner.Bytes(), v)
	}
	var hello struct {
		Op      string `json:"op"`
		Version int    `json:"v"`
	}
	if err := read(&hello); err != nil {
		return nil, err
	}
	if hello.Op != "hello" || hello.Version != 1 {
		return nil, errors.New("invalid shell bus handshake")
	}
	if err := json.NewEncoder(conn).Encode(struct {
		Op     string `json:"op"`
		ID     int    `json:"id"`
		Method string `json:"method"`
		Args   any    `json:"args"`
	}{"call", 1, method, args}); err != nil {
		return nil, err
	}
	var reply struct {
		Op     string          `json:"op"`
		ID     int             `json:"id"`
		OK     bool            `json:"ok"`
		Error  string          `json:"error"`
		Result json.RawMessage `json:"result"`
	}
	if err := read(&reply); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	if reply.Op != "reply" || reply.ID != 1 {
		return nil, errors.New("invalid shell bus reply")
	}
	if !reply.OK {
		if reply.Error == "" {
			return nil, errors.New("request was not accepted")
		}
		return nil, errors.New(reply.Error)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return reply.Result, nil
}
