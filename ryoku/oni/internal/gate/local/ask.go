package local

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"

	"ryoku/oni/internal/gate/catalog"
)

// ask reads GET /models, the listing llama-server serves at its root and
// under /v1, then asks each loaded model what it can do. A model whose
// listing says it produces no text (a decision or speech model) answers no
// chat and is left out. A server that does not answer is not running, which
// is never an error.
func (p *Probe) ask(ctx context.Context, address string) (bool, []catalog.Model) {
	ctx, cancel := context.WithTimeout(ctx, askBudget)
	defer cancel()
	base := strings.TrimRight(address, "/")
	root := strings.TrimSuffix(base, "/v1")
	var listing llamaListing
	if !p.getJSON(ctx, http.MethodGet, root+"/models", nil, &listing) &&
		!p.getJSON(ctx, http.MethodGet, base+"/models", nil, &listing) {
		return false, nil
	}
	models := make([]catalog.Model, 0, len(listing.Data))
	for _, entry := range listing.Data {
		modelID := strings.TrimSpace(entry.ID)
		// an embedding model is listed beside the chat models and answers no chat
		if modelID == "" || strings.Contains(strings.ToLower(modelID), "embed") || !entry.text() ||
			slices.ContainsFunc(models, func(m catalog.Model) bool { return m.ID == modelID }) {
			continue
		}
		entry.ID = modelID
		m := llamaModel(entry)
		// a router lists models it has not loaded, and asking one for its
		// props would load it
		props := root + "/props"
		if entry.Status != nil {
			props += "?model=" + url.QueryEscape(modelID) + "&autoload=false"
		}
		var answer llamaProps
		if (entry.Status == nil || entry.Status.Value == "loaded") && p.getJSON(ctx, http.MethodGet, props, nil, &answer) {
			applyProps(&m, answer, entry.Architecture != nil)
		}
		models = append(models, m)
	}
	return true, models
}

// getJSON asks a local server for JSON and reads it into out; false is a
// server that did not answer, refused, or said something else.
func (p *Probe) getJSON(ctx context.Context, method, endpoint string, body []byte, out any) bool {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return false
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out) == nil
}

// modelName reads a model's id as a name: llama-server may give the model
// file's path.
func modelName(id string) string {
	return strings.TrimSuffix(path.Base(id), ".gguf")
}
