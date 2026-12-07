package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"ryoku/oni/wire"
)

func TestCall(t *testing.T) {
	runtimeDir(t)
	var mu sync.Mutex
	var seen []*wire.Request
	serve(t, wire.SideAgent, requests(func(c *wire.Conn, req *wire.Request) wire.Message {
		mu.Lock()
		seen = append(seen, req)
		mu.Unlock()
		switch req.Op {
		case wire.OpAsk:
			var args wire.Text
			if err := wire.DecodeArgs(req.Args, &args); err != nil {
				return wire.FailReply(req.ID, err)
			}
			return ok(req.ID, wire.Text{Text: "answer to " + args.Text})
		}
		return wire.FailReply(req.ID, wire.NewError(wire.CodeNotFound, "Nothing was saved under that id."))
	}))

	conn, err := Dial(t.Context(), wire.SideAgent)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetSession("s1")
	conn.SetMeta(&wire.Meta{Cwd: "/work"})

	var answer wire.Text
	if err := conn.Call(t.Context(), wire.OpAsk, wire.Text{Text: "hi"}, &answer); err != nil {
		t.Fatal(err)
	}
	if answer.Text != "answer to hi" {
		t.Fatalf("got %q", answer.Text)
	}

	err = conn.Call(t.Context(), wire.OpSavedGet, wire.IDArgs{ID: "x"}, &answer)
	var we *wire.Error
	if !errors.As(err, &we) || we.Code != wire.CodeNotFound || we.Message != "Nothing was saved under that id." {
		t.Fatalf("got %v", err)
	}

	// Refused before sending: the server must never see these, and the
	// connection must stay usable.
	if err := conn.Call(t.Context(), wire.OpGateStatus, nil, nil); wire.CodeOf(err) != wire.CodeUnsupported {
		t.Fatalf("admin op on the agent side: got %v", err)
	}
	if err := conn.Call(t.Context(), wire.OpAsk, wire.Text{Text: strings.Repeat("a", wire.DefaultCap)}, nil); wire.CodeOf(err) != wire.CodeTooLarge {
		t.Fatalf("oversized ask: got %v", err)
	}
	if err := conn.Call(t.Context(), wire.OpAsk, wire.Text{Text: "again"}, &answer); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 3 {
		t.Fatalf("server saw %d requests, want 3", len(seen))
	}
	var last uint64
	for i, req := range seen {
		if req.ID <= last || req.Session != "s1" || req.Meta == nil || req.Meta.Cwd != "/work" {
			t.Fatalf("request %d arrived as %+v", i, req)
		}
		last = req.ID
	}
}

func TestStreamOutputAndInput(t *testing.T) {
	runtimeDir(t)
	serve(t, wire.SideAgent, requests(func(c *wire.Conn, req *wire.Request) wire.Message {
		if req.Op != wire.OpUseRun || req.Meta == nil || req.Meta.TTY == nil || req.Meta.TTY.Cols != 80 {
			return wire.FailReply(req.ID, wire.NewError(wire.CodeInvalid, "Unexpected request."))
		}
		_ = c.WriteChunk(wire.FrameOutput, []byte("hello\n"))
		_ = c.WriteChunk(wire.FrameError, []byte("warn\n"))
		var input []byte
		var size wire.TTY
		ended := false
		for !ended || size.Cols == 0 {
			f, err := c.ReadFrame()
			if err != nil {
				return nil
			}
			switch f.Type {
			case wire.FrameInput:
				input = append(input, f.Payload...)
			case wire.FrameInputEnd:
				ended = true
			case wire.FrameMessage:
				m, err := wire.DecodeMessage(f.Payload)
				ev, isEvent := m.(*wire.Event)
				if err != nil || !isEvent || ev.ID != req.ID || ev.Event != wire.EventResize || wire.DecodeArgs(ev.Data, &size) != nil {
					return wire.FailReply(req.ID, wire.NewError(wire.CodeInvalid, "Unexpected message."))
				}
			}
		}
		_ = c.WriteChunk(wire.FrameOutput, input)
		return ok(req.ID, wire.UseRunResult{Exit: size.Cols})
	}))

	conn, err := Dial(t.Context(), wire.SideAgent)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMeta(&wire.Meta{TTY: &wire.TTY{Cols: 80, Rows: 24}})
	s := conn.Stream(t.Context(), wire.OpUseRun, wire.UseRunArgs{Argv: []string{"cat"}})
	input := bytes.Repeat([]byte("stdin "), 30000)
	go func() {
		in := s.Input()
		_, _ = in.Write(input)
		_ = in.Close()
		_ = s.Send(wire.EventResize, wire.TTY{Cols: 100, Rows: 40})
	}()
	var stdout, stderr []byte
	for {
		part, err := s.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		stdout = append(stdout, part.Stdout...)
		stderr = append(stderr, part.Stderr...)
	}
	var res wire.UseRunResult
	if err := s.Result(&res); err != nil {
		t.Fatal(err)
	}
	if res.Exit != 100 {
		t.Fatalf("exit %d: the resize did not arrive", res.Exit)
	}
	if want := append([]byte("hello\n"), input...); !bytes.Equal(stdout, want) {
		t.Fatalf("stdout has %d bytes, want %d", len(stdout), len(want))
	}
	if string(stderr) != "warn\n" {
		t.Fatalf("stderr %q", stderr)
	}
	if _, err := s.Input().Write([]byte("late")); err == nil {
		t.Fatal("input was accepted after the reply")
	}
}

func TestStreamCancel(t *testing.T) {
	runtimeDir(t)
	serve(t, wire.SideAdmin, requests(func(c *wire.Conn, req *wire.Request) wire.Message {
		step, _ := wire.NewEvent(req.ID, wire.EventStep, wire.Text{Text: "working"})
		if c.WriteMessage(step) != nil {
			return nil
		}
		m, err := c.ReadMessage()
		if cancel, isCancel := m.(*wire.Cancel); err != nil || !isCancel || cancel.ID != req.ID {
			return wire.FailReply(req.ID, wire.NewError(wire.CodeInvalid, "Expected a cancel."))
		}
		return wire.FailReply(req.ID, wire.NewError(wire.CodeCancelled, "The test was cancelled."))
	}))
	conn, err := Dial(t.Context(), wire.SideAdmin)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	ctx, cancel := context.WithCancel(t.Context())
	s := conn.Stream(ctx, wire.OpHarnessTest, wire.IDArgs{ID: "omp"})
	part, err := s.Recv()
	if err != nil || part.Event != wire.EventStep {
		t.Fatalf("first part %+v, %v", part, err)
	}
	cancel()
	if err := s.Wait(nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled by context: got %v", err)
	}

	s = conn.Stream(t.Context(), wire.OpHarnessTest, wire.IDArgs{ID: "omp"})
	if _, err := s.Recv(); err != nil {
		t.Fatal(err)
	}
	if err := s.Cancel(); err != nil {
		t.Fatal(err)
	}
	if err := s.Wait(nil); wire.CodeOf(err) != wire.CodeCancelled {
		t.Fatalf("cancelled by the caller: got %v", err)
	}
}

func TestSubscribe(t *testing.T) {
	runtimeDir(t)
	serve(t, wire.SideAdmin, requests(func(c *wire.Conn, req *wire.Request) wire.Message {
		var args wire.SubscribeArgs
		if req.Op != wire.OpSubscribe || wire.DecodeArgs(req.Args, &args) != nil || len(args.Topics) != 2 {
			return wire.FailReply(req.ID, wire.NewError(wire.CodeInvalid, "Unexpected request."))
		}
		status, _ := wire.NewEvent(req.ID, wire.TopicStatus, wire.Status{On: true})
		kura, _ := wire.NewEvent(req.ID, wire.TopicKura, wire.KuraState{Locked: true})
		_ = c.WriteMessage(status)
		_ = c.WriteMessage(kura)
		if _, err := c.ReadMessage(); err != nil {
			return nil
		}
		return wire.FailReply(req.ID, wire.NewError(wire.CodeCancelled, "Unsubscribed."))
	}))
	conn, err := Dial(t.Context(), wire.SideAdmin)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var topics []string
	var locked bool
	err = conn.Subscribe(ctx, []string{wire.TopicStatus, wire.TopicKura}, func(topic string, data json.RawMessage) {
		topics = append(topics, topic)
		if topic == wire.TopicKura {
			var st wire.KuraState
			locked = wire.DecodeArgs(data, &st) == nil && st.Locked
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if strings.Join(topics, ",") != "status,kura" || !locked {
		t.Fatalf("topics %v, locked %v", topics, locked)
	}
}

func TestCallIsNotRetriedOnceSent(t *testing.T) {
	dir := runtimeDir(t)
	starts := fakeStart(t, dir, func(int64) string { return "ok" })
	var mu sync.Mutex
	got := 0
	serve(t, wire.SideAgent, func(c *wire.Conn) {
		if _, err := c.ReadMessage(); err == nil {
			mu.Lock()
			got++
			mu.Unlock()
		}
	})
	conn, err := Dial(t.Context(), wire.SideAgent)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.Call(t.Context(), wire.OpTool, wire.ToolArgs{Argv: []string{"apps", "open", "x"}}, nil); err == nil {
		t.Fatal("a call whose server hung up succeeded")
	}
	if err := conn.Call(t.Context(), wire.OpTool, wire.ToolArgs{Argv: []string{"x"}}, nil); err == nil {
		t.Fatal("a broken connection took another call")
	}
	mu.Lock()
	defer mu.Unlock()
	if got != 1 || starts.Load() != 0 {
		t.Fatalf("server saw %d requests after %d start requests; want 1 and 0", got, starts.Load())
	}
}
