package control

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ryoku/oni/internal/hostrule"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

// Item states the Gate reads from KeyState.
const (
	keyStored  = "stored"
	keyLocked  = "locked"
	keyMissing = "missing"
	keyUnbound = "unbound"
)

// registerKura hangs the Kura ops of both sides on the mux. Every use and
// every name list goes to the keeper with the caller as the kernel and the
// session table name it; nothing the client says about itself is passed on.
func (d *daemon) registerKura() {
	k := d.keeper
	d.mux.Handle(wire.OpKuraState, func(c opmux.Call) (any, error) {
		if err := c.Decode(&wire.Empty{}); err != nil {
			return nil, err
		}
		if err := k.ensure(c.Context()); err != nil {
			return nil, err
		}
		var st wire.KuraState
		if err := k.linkCall(c.Context(), wire.OpLinkState, wire.Empty{}, &st); err != nil {
			return nil, err
		}
		return k.stamp(st), nil
	})
	d.mux.Handle(wire.OpKuraLock, func(c opmux.Call) (any, error) {
		if err := c.Decode(&wire.Empty{}); err != nil {
			return nil, err
		}
		if _, ok := k.running(); !ok {
			return k.known(), nil
		}
		var st wire.KuraState
		if err := k.linkCall(c.Context(), wire.OpLinkLock, wire.Empty{}, &st); err != nil {
			return nil, err
		}
		return k.stamp(st), nil
	})
	d.mux.Handle(wire.OpKuraUnlockPrompt, func(c opmux.Call) (any, error) {
		if err := c.Decode(&wire.Empty{}); err != nil {
			return nil, err
		}
		if err := k.ensure(c.Context()); err != nil {
			return nil, err
		}
		var st wire.KuraState
		args := wire.LinkUnlockPromptArgs{Requester: c.Requester(), Reason: "Unlock Kura so Oni can use your stored items."}
		if err := k.linkCall(c.Context(), wire.OpLinkUnlockPrompt, args, &st); err != nil {
			return nil, err
		}
		return k.stamp(st), nil
	})
	d.mux.Handle(wire.OpKuraNames, func(c opmux.Call) (any, error) {
		if err := c.Decode(&wire.Empty{}); err != nil {
			return nil, err
		}
		if err := k.ensure(c.Context()); err != nil {
			return nil, err
		}
		var out wire.KuraNamesResult
		if err := k.linkCall(c.Context(), wire.OpLinkNames, wire.Empty{}, &out); err != nil {
			return nil, err
		}
		return out, nil
	})
	d.mux.Handle(wire.OpUseHTTP, func(c opmux.Call) (any, error) {
		var args wire.UseHTTPArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		if err := d.botUses(c.Requester(), "http", args.Item); err != nil {
			return nil, err
		}
		link := wire.LinkUseHTTPArgs{
			Item: args.Item, Method: args.Method, URL: args.URL, Header: args.Header, Body: args.Body,
			Role: wire.RoleAgent, Requester: c.Requester(),
		}
		var out wire.UseHTTPResult
		return out, k.relay(c, wire.OpLinkUseHTTP, link, args.Body, &out)
	})
	d.mux.Handle(wire.OpUseRun, func(c opmux.Call) (any, error) {
		var args wire.UseRunArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		if c.Requester().Bot != "" && (args.Set != "" || args.EnvText != "") {
			return nil, wire.NewError(wire.CodeDenied, "A bot names each Kura item it runs with; sets and env files are not for bots.")
		}
		items := make([]string, 0, len(args.Env))
		for _, e := range args.Env {
			items = append(items, cmpItem(e))
		}
		if err := d.botUses(c.Requester(), "run", items...); err != nil {
			return nil, err
		}
		cl := c.(*call)
		link := wire.LinkUseRunArgs{
			Env: args.Env, Set: args.Set, EnvText: args.EnvText, Argv: args.Argv,
			CallerEnv: c.Meta().Env, Requester: c.Requester(),
		}
		if cl.who.Shielded {
			if cl.session == nil || cl.session.Shield == nil {
				return nil, wire.NewError(wire.CodeDenied, "A program inside the Shield must run under its harness session, so Kura did not run it.")
			}
			profile := *cl.session.Shield
			link.Shield = &profile
		}
		cwd, err := callerDir(cl)
		if err != nil {
			return nil, err
		}
		link.Cwd = cwd
		if args.TTY {
			link.TTY = &wire.TTY{Cols: 80, Rows: 24}
			if t := c.Meta().TTY; t != nil {
				link.TTY = t
			}
		}
		var out wire.UseRunResult
		return out, k.relay(c, wire.OpLinkUseRun, link, true, &out)
	})
	d.mux.Handle(wire.OpUseFill, func(c opmux.Call) (any, error) {
		var args wire.UseFillArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		if err := d.botUses(c.Requester(), "fill", args.Login); err != nil {
			return nil, err
		}
		link := wire.LinkUseFillArgs{Login: args.Login, Field: args.Field, Requester: c.Requester()}
		return wire.Empty{}, k.relay(c, wire.OpLinkUseFill, link, false, nil)
	})
}

// callerDir is the caller's working directory as the kernel reports it. A
// shielded caller is kept to its session's workspace.
func callerDir(c *call) (string, error) {
	dir, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(c.who.Pid), "cwd"))
	if err != nil || !filepath.IsAbs(dir) {
		return "", wire.NewError(wire.CodeUnavailable, "Oni cannot tell which folder the program runs in.")
	}
	dir = strings.TrimSuffix(dir, " (deleted)")
	if c.session != nil && c.session.Shield != nil {
		ws := c.session.Shield.Workspace
		if dir != ws && !strings.HasPrefix(dir, strings.TrimSuffix(ws, "/")+"/") {
			return ws, nil
		}
	}
	return dir, nil
}

// relay runs one use on the keeper and passes its events and output to the
// caller, and the caller's input and terminal sizes to the keeper.
func (k *keeper) relay(c opmux.Call, op string, args any, input bool, result any) error {
	ctx := c.Context()
	if err := k.ensure(ctx); err != nil {
		return err
	}
	conn, err := k.dial(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	s := conn.Stream(ctx, op, args)
	defer s.Close()
	done := make(chan struct{})
	defer close(done)
	if input {
		go func() {
			in := s.Input()
			if _, err := io.Copy(in, c.Stdin()); err == nil {
				_ = in.Close()
			}
		}()
	}
	if cl, ok := c.(*call); ok {
		go func() {
			for {
				select {
				case <-done:
					return
				case size := <-cl.Resizes():
					_ = s.Send(wire.EventResize, size)
				}
			}
		}()
	}
	for {
		part, err := s.Recv()
		if errors.Is(err, io.EOF) {
			return linkError(ctx, s.Result(result))
		}
		if err != nil {
			return linkError(ctx, err)
		}
		switch {
		case part.Event != "":
			err = c.Event(part.Event, json.RawMessage(part.Data))
		case part.Stdout != nil:
			_, err = c.Stdout().Write(part.Stdout)
		case part.Stderr != nil:
			_, err = c.Stderr().Write(part.Stderr)
		}
		if err != nil {
			return wire.NewError(wire.CodeCancelled, "The caller went away.")
		}
	}
}

// KeyState tells the Gate whether Kura holds item without starting the
// keeper: a stopped or locked keeper says locked, unless Kura unlocks at
// login, when a use will unlock it on the way. An open Kura that holds item
// as a key or a variable says unbound when none of its hosts takes address,
// which the person can fix with one binding; the keeper still decides each
// use, so this only says what the person sees.
func (k *keeper) KeyState(item, address string) string {
	st := k.known()
	if !st.Exists {
		return keyMissing
	}
	if !st.Running || st.Locked {
		if st.AutoUnlock {
			return keyStored
		}
		return keyLocked
	}
	names, ok := k.itemNames()
	if !ok {
		return keyLocked
	}
	entry, ok := names[item]
	if !ok {
		return keyMissing
	}
	if address != "" && !boundTo(entry.Hosts, address) {
		return keyUnbound
	}
	return keyStored
}

// boundTo reports whether a host binding, as kura.names writes it (the host
// and the path prefix together), takes a request to address.
func boundTo(hosts []string, address string) bool {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return false
	}
	target := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if p := u.Port(); p != "" && !(u.Scheme == "https" && p == "443") && !(u.Scheme == "http" && p == "80") {
		target = net.JoinHostPort(target, p)
	}
	path := u.Path
	if path == "" {
		path = "/"
	}
	for _, bound := range hosts {
		host, rest, hasPath := strings.Cut(bound, "/")
		if !hostrule.Allows([]string{host}, target) {
			continue
		}
		prefix := "/" + rest
		if !hasPath || strings.HasSuffix(prefix, "/") && strings.HasPrefix(path, prefix) ||
			path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

// namesFresh is how long a read of the item names stands: a binding added
// in Kura moves no state the keeper publishes, so a read is not kept long.
const namesFresh = 2 * time.Second

// itemNames are the keys and the variables outside a set of an open Kura,
// by the bare name the Gate names them with; a key and such a variable
// never share one.
func (k *keeper) itemNames() (map[string]wire.NameEntry, bool) {
	k.mu.Lock()
	cached, at := k.names, k.namesAt
	k.mu.Unlock()
	if cached != nil && time.Since(at) < namesFresh {
		return cached, true
	}
	ctx, cancel := context.WithTimeout(k.d.ctx, 2*time.Second)
	defer cancel()
	var out wire.KuraNamesResult
	if k.linkCall(ctx, wire.OpLinkNames, wire.Empty{}, &out) != nil || out.Locked {
		return nil, false
	}
	names := make(map[string]wire.NameEntry, len(out.Items))
	for _, it := range out.Items {
		if it.Kind == "key" || it.Kind == "variable" && it.Set == "" {
			names[it.Name] = it
		}
	}
	k.mu.Lock()
	k.names, k.namesAt = names, time.Now()
	k.mu.Unlock()
	return names, true
}

// Do sends a Gate request with item's value attached by the keeper, which
// is started on this first need, and streams the answer back.
func (k *keeper) Do(ctx context.Context, item string, req *http.Request) (*http.Response, error) {
	if err := k.ensure(ctx); err != nil {
		return nil, err
	}
	conn, err := k.dial(ctx)
	if err != nil {
		return nil, err
	}
	body := req.Body != nil && req.Body != http.NoBody
	args := wire.LinkUseHTTPArgs{
		Item: item, Method: req.Method, URL: req.URL.String(), Header: req.Header.Clone(), Body: body,
		Role: wire.RoleGate, Requester: wire.Requester{Exe: "onid", Pid: os.Getpid()},
	}
	s := conn.Stream(ctx, wire.OpLinkUseHTTP, args)
	if body {
		go func() {
			in := s.Input()
			if _, err := io.Copy(in, req.Body); err == nil {
				_ = in.Close()
			}
			_ = req.Body.Close()
		}()
	}
	fail := func(err error) (*http.Response, error) {
		s.Close()
		conn.Close()
		return nil, linkError(ctx, err)
	}
	var head wire.HeadEvent
	for {
		part, err := s.Recv()
		if errors.Is(err, io.EOF) {
			if err := s.Result(nil); err != nil {
				return fail(err)
			}
			return fail(unavailable("Kura ended the request without an answer."))
		}
		if err != nil {
			return fail(err)
		}
		if part.Event == wire.EventHead {
			if err := wire.DecodeArgs(part.Data, &head); err != nil {
				return fail(err)
			}
			break
		}
	}
	pr, pw := io.Pipe()
	go func() {
		defer conn.Close()
		defer s.Close()
		for {
			part, err := s.Recv()
			if errors.Is(err, io.EOF) {
				pw.CloseWithError(s.Result(nil))
				return
			}
			if err != nil {
				pw.CloseWithError(err)
				return
			}
			if part.Stdout != nil {
				if _, err := pw.Write(part.Stdout); err != nil {
					return
				}
			}
		}
	}()
	return &http.Response{
		Status:        strconv.Itoa(head.Status) + " " + http.StatusText(head.Status),
		StatusCode:    head.Status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        http.Header(head.Header),
		Body:          pr,
		ContentLength: -1,
		Request:       req,
	}, nil
}
