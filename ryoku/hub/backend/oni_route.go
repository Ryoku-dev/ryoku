package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

const oniRouteTextLimit = 12000
const oniRouteJSONLimit = 6*oniRouteTextLimit + 1024

type oniRouteResult struct {
	Area      string             `json:"area"`
	Intent    string             `json:"intent"`
	Embedding *oniRouteEmbedding `json:"embedding,omitempty"`
}

type oniRouteEmbedding struct {
	Model  string    `json:"model"`
	Values []float64 `json:"values"`
}

// oniRouteFields accepts only one object of unique string fields, with no trailing data.
func oniRouteFields(raw []byte, allowed map[string]bool) (map[string]string, error) {
	if !utf8.Valid(raw) {
		return nil, errors.New("Invalid Oni route data")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	start, err := dec.Token()
	if err != nil || start != json.Delim('{') {
		return nil, errors.New("Invalid Oni route data")
	}
	fields := make(map[string]string, len(allowed))
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		if err != nil || !ok || !allowed[name] {
			return nil, errors.New("Invalid Oni route data")
		}
		if _, exists := fields[name]; exists {
			return nil, errors.New("Invalid Oni route data")
		}
		var value string
		if err := dec.Decode(&value); err != nil {
			return nil, errors.New("Invalid Oni route data")
		}
		fields[name] = value
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim('}') {
		return nil, errors.New("Invalid Oni route data")
	}
	if _, err = dec.Token(); err != io.EOF {
		return nil, errors.New("Invalid Oni route data")
	}
	return fields, nil
}

// oniRouteObject rejects duplicate and unknown keys, including inside embeddings.
func oniRouteObject(raw []byte, allowed map[string]bool) (map[string]json.RawMessage, error) {
	if !utf8.Valid(raw) {
		return nil, errors.New("Invalid Oni route data")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	start, err := dec.Token()
	if err != nil || start != json.Delim('{') {
		return nil, errors.New("Invalid Oni route data")
	}
	fields := make(map[string]json.RawMessage, len(allowed))
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		if err != nil || !ok || !allowed[name] {
			return nil, errors.New("Invalid Oni route data")
		}
		if _, exists := fields[name]; exists {
			return nil, errors.New("Invalid Oni route data")
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, errors.New("Invalid Oni route data")
		}
		fields[name] = value
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim('}') {
		return nil, errors.New("Invalid Oni route data")
	}
	if _, err = dec.Token(); err != io.EOF {
		return nil, errors.New("Invalid Oni route data")
	}
	return fields, nil
}

func parseOniRouteResult(raw []byte) (oniRouteResult, error) {
	var result oniRouteResult
	invalid := errors.New("Oni route unavailable")
	fields, err := oniRouteObject(raw, map[string]bool{"area": true, "intent": true, "embedding": true})
	if err != nil || len(fields) < 2 || json.Unmarshal(fields["area"], &result.Area) != nil ||
		json.Unmarshal(fields["intent"], &result.Intent) != nil {
		return result, invalid
	}
	if rawEmbedding, ok := fields["embedding"]; ok {
		parts, err := oniRouteObject(rawEmbedding, map[string]bool{"model": true, "values": true})
		if err != nil || len(parts) != 2 {
			return oniRouteResult{}, invalid
		}
		var embedding oniRouteEmbedding
		if json.Unmarshal(parts["model"], &embedding.Model) != nil || embedding.Model != "ryoku-oni-v1" ||
			json.Unmarshal(parts["values"], &embedding.Values) != nil || len(embedding.Values) != 256 {
			return oniRouteResult{}, invalid
		}
		var nonzero bool
		for _, value := range embedding.Values {
			if value != 0 {
				nonzero = true
			}
		}
		if !nonzero {
			return oniRouteResult{}, invalid
		}
		result.Embedding = &embedding
	}
	return result, nil
}

func oniRouteCommand(input io.Reader, output io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	return oniRouteCommandContext(ctx, input, output)
}

func oniRouteCommandContext(ctx context.Context, input io.Reader, output io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	raw, err := func() ([]byte, error) {
		if closer, ok := input.(io.Closer); ok {
			closed := make(chan struct{})
			stop := context.AfterFunc(ctx, func() {
				_ = closer.Close()
				close(closed)
			})
			defer func() {
				if !stop() {
					<-closed
				}
			}()
		}
		return io.ReadAll(io.LimitReader(input, oniRouteJSONLimit+1))
	}()
	if ctx.Err() != nil {
		clear(raw)
		return ctx.Err()
	}
	if err != nil || len(raw) > oniRouteJSONLimit {
		return errors.New("Invalid Oni route request")
	}
	defer clear(raw)
	fields, err := oniRouteFields(raw, map[string]bool{"text": true, "purpose": true})
	text := fields["text"]
	purpose, hasPurpose := fields["purpose"]
	if err != nil || len(text) > oniRouteTextLimit || strings.TrimSpace(text) == "" ||
		(hasPurpose && purpose != "corpus") {
		return errors.New("Invalid Oni route request")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	account, err := oniCurrentAccount(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return err
	}
	result, err := oniRoute(ctx, cardAccountHTTP, account, text, purpose)
	if err != nil {
		return err
	}
	return json.NewEncoder(output).Encode(result)
}

func oniRoute(ctx context.Context, client *http.Client, account oniAccount, text, purpose string) (oniRouteResult, error) {
	var result oniRouteResult
	if !utf8.ValidString(text) || len(text) > oniRouteTextLimit || strings.TrimSpace(text) == "" ||
		(purpose != "" && purpose != "corpus") {
		return result, errors.New("Invalid Oni route request")
	}
	payload := map[string]string{"text": text}
	if purpose != "" {
		payload["purpose"] = purpose
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return result, errors.New("Invalid Oni route request")
	}
	defer clear(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, account.origin+"/v1/oni/route", bytes.NewReader(body))
	if err != nil {
		return result, errors.New("Oni route unavailable")
	}
	req.Header.Set("Authorization", "Bearer "+account.token)
	req.Header.Set("Content-Type", "application/json")
	safe := *client
	// The enclosing context bounds this call; the account client's shorter
	// timeout must not cut off the classification service's own deadline.
	safe.Timeout = 0
	safe.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := safe.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		return result, errors.New("Oni route unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return result, errors.New("Oni route unavailable")
	}
	const responseLimit = 16 * 1024
	raw, err := io.ReadAll(io.LimitReader(res.Body, responseLimit+1))
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if err != nil || len(raw) > responseLimit {
		return result, errors.New("Oni route unavailable")
	}
	result, err = parseOniRouteResult(raw)
	if err != nil {
		return oniRouteResult{}, err
	}
	switch result.Area {
	case "applications", "browser", "system", "desktop", "ryoku", "other":
	default:
		return oniRouteResult{}, errors.New("Oni route unavailable")
	}
	switch result.Intent {
	case "query", "open", "change":
	default:
		return oniRouteResult{}, errors.New("Oni route unavailable")
	}
	return result, nil
}
