package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"ryoku/oni/wire"
)

const httpUsage = "http [--auth ITEM] [-X METHOD] [-H 'Name: value']... [--data @file|-|text] URL"

// httpFailed is curl's status for an answer outside 2xx and 3xx, so scripts
// written for curl -f read ryoni the same way.
const httpFailed = exitCode(22)

// httpRequest is a parsed http command line.
type httpRequest struct {
	args    wire.UseHTTPArgs
	data    string
	hasData bool
}

func parseHTTP(args []string) (httpRequest, error) {
	req := httpRequest{args: wire.UseHTTPArgs{Header: map[string][]string{}}}
	value := func(i int, flag string) (string, error) {
		if i+1 >= len(args) {
			return "", usagef(httpUsage, "%s needs a value.", flag)
		}
		return args[i+1], nil
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--auth", "-X", "--request", "-H", "--header", "--data", "-d":
			v, err := value(i, a)
			if err != nil {
				return req, err
			}
			i++
			switch a {
			case "--auth":
				req.args.Item = v
			case "-X", "--request":
				req.args.Method = strings.ToUpper(v)
			case "-H", "--header":
				name, val, ok := strings.Cut(v, ":")
				name = strings.TrimSpace(name)
				if !ok || name == "" {
					return req, usagef(httpUsage, "The header %q is not written as 'Name: value'.", v)
				}
				key := http.CanonicalHeaderKey(name)
				req.args.Header[key] = append(req.args.Header[key], strings.TrimSpace(val))
			default:
				req.data, req.hasData = v, true
			}
			continue
		}
		if strings.HasPrefix(a, "-") {
			return req, usagef(httpUsage, "%q is not an http option.", a)
		}
		if req.args.URL != "" {
			return req, usagef(httpUsage, "Name one URL.")
		}
		req.args.URL = a
	}
	if req.args.URL == "" {
		return req, usagef(httpUsage, "Name the URL to send the request to.")
	}
	if req.args.Method == "" {
		req.args.Method = http.MethodGet
		if req.hasData {
			req.args.Method = http.MethodPost
		}
	}
	if len(req.args.Header) == 0 {
		req.args.Header = nil
	}
	req.args.Body = req.hasData
	return req, nil
}

// body opens what --data names: a file, stdin or the text itself.
func (r httpRequest) body(stdin io.Reader) (io.ReadCloser, error) {
	switch {
	case r.data == "-":
		return io.NopCloser(stdin), nil
	case strings.HasPrefix(r.data, "@"):
		f, err := os.Open(r.data[1:])
		if err != nil {
			return nil, fmt.Errorf("Could not open the request body %s: %w", r.data[1:], err)
		}
		return f, nil
	}
	return io.NopCloser(strings.NewReader(r.data)), nil
}

// httpVerb sends a request through Kura, which attaches the stored
// credential: the body goes to stdout and the status line to stderr.
func httpVerb(c *cli, args []string) error {
	req, err := parseHTTP(args)
	if err != nil {
		return err
	}
	var body io.ReadCloser
	if req.hasData {
		if body, err = req.body(c.stdin); err != nil {
			return err
		}
		defer body.Close()
	}
	conn, err := c.dial(wire.SideAgent, wire.Meta{})
	if err != nil {
		return err
	}
	defer conn.Close()
	s := conn.Stream(c.ctx, wire.OpUseHTTP, req.args)
	defer s.Close()
	if body != nil {
		go func() {
			in := s.Input()
			if _, err := io.Copy(in, body); err != nil {
				_ = s.Cancel()
				return
			}
			_ = in.Close()
		}()
	}
	status := 0
	for {
		part, err := s.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		switch {
		case part.Event == wire.EventHead:
			var head wire.HeadEvent
			if err := wire.DecodeArgs(part.Data, &head); err != nil {
				return err
			}
			status = head.Status
			c.statusLine(status)
		case part.Stdout != nil:
			if _, err := c.stdout.Write(part.Stdout); err != nil {
				return err
			}
		case part.Stderr != nil:
			if _, err := c.stderr.Write(part.Stderr); err != nil {
				return err
			}
		}
	}
	var result wire.UseHTTPResult
	if err := s.Result(&result); err != nil {
		return err
	}
	if status == 0 {
		status = result.Status
		c.statusLine(status)
	}
	if status < 200 || status >= 400 {
		return httpFailed
	}
	return nil
}

func (c *cli) statusLine(status int) {
	fmt.Fprintf(c.stderr, "HTTP %d %s\n", status, http.StatusText(status))
}
