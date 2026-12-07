package route

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"

	"ryoku/oni/internal/gate/catalog"
)

// answerBytes bounds a decider's answer.
const answerBytes = 64 << 10

// DeciderEndpoint is where a decider is reached: the provider it is sent as
// (so Kura attaches its key and the dial checks apply) and the model it
// asks. Base, when set, is asked for the address at each decision, as for a
// local server whose port changes when it restarts; empty means it is not
// running.
type DeciderEndpoint struct {
	Doer     Doer
	Provider catalog.Provider
	Base     func() string
	Model    string
	// Label names the decider in the ledger's reason.
	Label string
	// OnThisComputer is a decider on loopback, which may be asked for a
	// request that must stay local.
	OnThisComputer bool
}

func (e DeciderEndpoint) Name() string { return e.Label }

func (e DeciderEndpoint) Remote() bool { return !e.OnThisComputer }

// post sends body to path under the endpoint and reads a JSON answer into
// out. A refusal is told by its status alone: the body may echo the state.
func (e DeciderEndpoint) post(ctx context.Context, path string, body any, out any) error {
	base := e.Provider.BaseURL
	if e.Base != nil {
		base = e.Base()
	}
	if base == "" {
		return errors.New("the decider is not running")
	}
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	p := e.Provider
	p.BaseURL = base
	resp, err := e.Doer.Do(ctx, p, req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the decider answered %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, answerBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > answerBytes {
		return errors.New("the decider's answer is too large")
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("the decider's answer is not JSON: %w", err)
	}
	return nil
}

// SystemOne asks a System One endpoint (POST /v1/systemone): TypeSafe's
// hosted decision models, or a llama-server serving a native decision model
// such as Julia-1 or Laya. One request asks two questions about the last
// message: how hard it is, on five levels, and what kind of work it is.
type SystemOne struct {
	DeciderEndpoint
}

// difficultyLevels are the levels of the difficulty question, easiest
// first; the first two make a light request, the third a standard one, the
// last two a strong one.
var difficultyLevels = []string{
	"Trivial: a greeting, a short fact, a title or a one-line rewrite",
	"Routine: an everyday question, a small edit or a simple command",
	"Moderate: real code or configuration work, a multi-step explanation",
	"Hard: debugging, design, planning or comparing options",
	"Frontier: research-grade reasoning, proofs or large architecture",
}

var levelTiers = []string{Light, Light, Standard, Strong, Strong}

// kinds are the options of the kind question.
var kinds = map[string]string{
	"chat":      "Everyday talk, advice or a question about the world",
	"coding":    "Writing, fixing or explaining code, commands, configuration or builds",
	"system":    "The computer itself: disks, services, packages, settings, networks, logs",
	"reasoning": "A judgement to reason out: comparing, planning, weighing, long documents",
	"writing":   "Writing, rewriting, summarising or translating text",
}

// systemOneRequest is the body of POST /v1/systemone.
type systemOneRequest struct {
	Model     string                       `json:"model,omitempty"`
	State     string                       `json:"state"`
	Questions map[string]systemOneQuestion `json:"questions"`
}

type systemOneQuestion struct {
	Type         string `json:"type"`
	Instructions string `json:"instructions"`
	Criteria     any    `json:"criteria"`
}

// systemOneAnswer is one answer of the response.
type systemOneAnswer struct {
	Type          string             `json:"type"`
	Choice        string             `json:"choice"`
	Score         *float64           `json:"score"`
	Confidence    *float64           `json:"confidence"`
	Probabilities map[string]float64 `json:"probabilities"`
}

func (s SystemOne) Decide(ctx context.Context, f Features) (Need, error) {
	body := systemOneRequest{
		Model: s.Model,
		State: f.Text,
		Questions: map[string]systemOneQuestion{
			"difficulty": {Type: "score", Instructions: "How much skill does answering this request need?", Criteria: difficultyLevels},
			"kind":       {Type: "choice", Instructions: "What kind of work does this request ask for?", Criteria: kinds},
		},
	}
	var answer struct {
		Answers map[string]systemOneAnswer `json:"answers"`
	}
	if err := s.post(ctx, "/v1/systemone", body, &answer); err != nil {
		return Need{}, err
	}
	difficulty, ok := answer.Answers["difficulty"]
	if !ok || difficulty.Type != "score" {
		return Need{}, errors.New("the decider's answer has no difficulty score")
	}
	tier, conf, err := tierOfLevels(difficulty)
	if err != nil {
		return Need{}, err
	}
	reason := fmt.Sprintf("difficulty %.1f of 4", *difficulty.Score)
	if kind := answer.Answers["kind"]; kind.Type == "choice" && kinds[kind.Choice] != "" {
		reason = kind.Choice + ", " + reason
		// code and system work is never light: a small model breaks it
		if tier == Light && (kind.Choice == "coding" || kind.Choice == "system") && kind.Confidence != nil && *kind.Confidence >= DefaultFloor {
			tier = Standard
		}
	}
	return Need{Tier: tier, Conf: conf, Reason: reason}, nil
}

// tierOfLevels groups the probabilities of the five difficulty levels by
// class and picks the most likely class; its probability is the
// confidence. An answer without probabilities is read by its score and the
// confidence it gives.
func tierOfLevels(a systemOneAnswer) (string, float64, error) {
	if a.Score == nil || math.IsNaN(*a.Score) || *a.Score < 0 || *a.Score > float64(len(difficultyLevels)-1) {
		return "", 0, errors.New("the decider's difficulty score is out of range")
	}
	if len(a.Probabilities) == 0 {
		if a.Confidence == nil {
			return "", 0, errors.New("the decider gave no probabilities or confidence")
		}
		return levelTiers[int(math.Round(*a.Score))], *a.Confidence, nil
	}
	mass := map[string]float64{}
	sum := 0.0
	for i, tier := range levelTiers {
		p, ok := a.Probabilities[fmt.Sprint(i)]
		if !ok || p < 0 || p > 1 {
			return "", 0, errors.New("the decider's probabilities do not match the questions")
		}
		mass[tier] += p
		sum += p
	}
	if math.Abs(sum-1) > 0.05 {
		return "", 0, errors.New("the decider's probabilities do not add up")
	}
	best := Standard
	for _, tier := range []string{Light, Strong} {
		if mass[tier] > mass[best] {
			best = tier
		}
	}
	return best, mass[best], nil
}
