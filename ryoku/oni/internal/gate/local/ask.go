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

// ask reads GET {address}/models, the OpenAI listing Ollama and llama-server
// both serve, then asks each model what it can do. A server that does not
// answer is not running, which is never an error.
func (p *Probe) ask(ctx context.Context, id, address string) (bool, []catalog.Model) {
	ctx, cancel := context.WithTimeout(ctx, askBudget)
	defer cancel()
	base := strings.TrimRight(address, "/")
	root := strings.TrimSuffix(base, "/v1")
	var listing llamaListing
	if id == catalog.OllamaLocal {
		if !p.getJSON(ctx, http.MethodGet, base+"/models", nil, &listing) {
			return false, nil
		}
	} else if !p.getJSON(ctx, http.MethodGet, root+"/models", nil, &listing) &&
		!p.getJSON(ctx, http.MethodGet, base+"/models", nil, &listing) {
		return false, nil
	}
	var loaded map[string]int
	if id == catalog.OllamaLocal {
		loaded = p.ollamaLoaded(ctx, root)
	}
	models := make([]catalog.Model, 0, len(listing.Data))
	for _, entry := range listing.Data {
		modelID := strings.TrimSpace(entry.ID)
		// an embedding model is listed beside the chat models and answers no chat
		if modelID == "" || strings.Contains(strings.ToLower(modelID), "embed") || slices.ContainsFunc(models, func(m catalog.Model) bool { return m.ID == modelID }) {
			continue
		}
		entry.ID = modelID
		m := llamaModel(entry)
		if id == catalog.OllamaLocal {
			var show ollamaShow
			body, _ := json.Marshal(map[string]string{"model": modelID})
			if p.getJSON(ctx, http.MethodPost, root+"/api/show", body, &show) {
				applyOllama(&m, show, loaded[modelID])
			}
		} else {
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
		}
		m.Light = m.Params == 0 || m.Params <= catalog.LightParams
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

// ollamaLoaded is the window of each model Ollama has loaded now, by name.
func (p *Probe) ollamaLoaded(ctx context.Context, root string) map[string]int {
	var ps struct {
		Models []struct {
			Name          string `json:"name"`
			Model         string `json:"model"`
			ContextLength int    `json:"context_length"`
		} `json:"models"`
	}
	if !p.getJSON(ctx, http.MethodGet, root+"/api/ps", nil, &ps) {
		return nil
	}
	loaded := make(map[string]int, len(ps.Models))
	for _, m := range ps.Models {
		if m.ContextLength > 0 {
			loaded[m.Name] = m.ContextLength
			loaded[m.Model] = m.ContextLength
		}
	}
	return loaded
}

// modelName reads a model's id as a name: llama-server may give the model
// file's path, Ollama a tag that is usually latest.
func modelName(id string) string {
	name := strings.TrimSuffix(path.Base(id), ".gguf")
	return strings.TrimSuffix(name, ":latest")
}
