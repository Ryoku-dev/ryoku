package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type oniTextRequest struct {
	Action   string            `json:"action"`
	Language string            `json:"language,omitempty"`
	Text     string            `json:"text,omitempty"`
	Context  string            `json:"context,omitempty"`
	Mode     string            `json:"mode,omitempty"`
	Subject  string            `json:"subject,omitempty"`
	Controls []oniGuideControl `json:"controls,omitempty"`
	History  []string          `json:"history,omitempty"`
	Image    *oniImage         `json:"image,omitempty"`
}

type oniImage struct {
	MIME string `json:"mime"`
	Data string `json:"data"`
}

type oniGuideControl struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func oniActionCommand(input io.Reader, output io.Writer) error {
	raw, err := io.ReadAll(io.LimitReader(input, 2_800_001))
	if err != nil || len(raw) > 2_800_000 {
		return errors.New("Selection is too large")
	}
	defer clear(raw)
	var selection oniTextRequest
	if json.Unmarshal(raw, &selection) != nil {
		return errors.New("Could not read the action")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	account, err := oniCurrentAccount(ctx)
	if err != nil {
		if errors.Is(err, cardAccountUnavailable) {
			return errors.New("Could not connect to your account")
		}
		return errors.New("Connect your Ryoku Account")
	}
	client := *cardAccountHTTP
	client.Timeout = 90 * time.Second
	result, err := oniRunTextAction(ctx, &client, account.origin, account.token, selection)
	if err != nil {
		return err
	}
	return json.NewEncoder(output).Encode(map[string]string{"result": result})
}

func oniRunTextAction(ctx context.Context, client *http.Client, origin, token string, input oniTextRequest) (string, error) {
	if input.Action == "describe_image" {
		if input.Text != "" || input.Language != "" {
			return "", errors.New("Select a valid image")
		}
		switch input.Mode {
		case "", "describe", "read_text":
			if input.Subject != "" {
				return "", errors.New("Choose an image action")
			}
		case "count_objects", "ask_image", "guide_screen":
			input.Subject = strings.TrimSpace(input.Subject)
			max := 100
			if input.Mode != "count_objects" {
				max = 500
			}
			if input.Subject == "" || len(input.Subject) > max || !utf8.ValidString(input.Subject) || strings.IndexFunc(input.Subject, unicode.IsControl) >= 0 {
				return "", errors.New("Enter what to ask or count")
			}
		default:
			return "", errors.New("Choose an image action")
		}
		if input.Mode == "guide_screen" {
			if len(input.Controls) == 0 || len(input.Controls) > 40 {
				return "", errors.New("No accessible controls to guide")
			}
			if len(input.History) > 4 {
				return "", errors.New("Guide history is too large")
			}
			for _, step := range input.History {
				if len(step) > 400 || !utf8.ValidString(step) || strings.IndexFunc(step, unicode.IsControl) >= 0 {
					return "", errors.New("Guide history is too large")
				}
			}
			seen := make(map[string]bool, len(input.Controls))
			for _, control := range input.Controls {
				if control.ID == "" || len(control.ID) > 3 || seen[control.ID] || strings.TrimSpace(control.Label) == "" ||
					len(control.Label) > 120 || !utf8.ValidString(control.Label) || strings.IndexFunc(control.Label, unicode.IsControl) >= 0 {
					return "", errors.New("No accessible controls to guide")
				}
				seen[control.ID] = true
			}
		} else if len(input.Controls) != 0 || len(input.History) != 0 {
			return "", errors.New("Choose an image action")
		}
		image, err := oniPrepareImage(input.Image)
		if err != nil {
			return "", err
		}
		input.Image = image
	} else if input.Image != nil || input.Mode != "" || input.Subject != "" || len(input.Controls) != 0 || len(input.History) != 0 || len(input.Text) > 12000 || !utf8.ValidString(input.Text) || strings.TrimSpace(input.Text) == "" {
		return "", errors.New("Select some text (up to 12,000 bytes)")
	}
	if input.Action == "machine" {
		if len(input.Text) > 2000 || len(input.Context) > 8000 || !utf8.ValidString(input.Context) || input.Language != "" {
			return "", errors.New("Machine request is too large or invalid")
		}
	} else if input.Context != "" {
		return "", errors.New("Choose an available action")
	}
	switch input.Action {
	case "translate":
		if len(input.Language) == 0 || len(input.Language) > 64 || !utf8.ValidString(input.Language) {
			return "", errors.New("Choose a target language")
		}
		for _, r := range input.Language {
			if !unicode.IsLetter(r) && r != ' ' && r != '-' {
				return "", errors.New("Choose a target language")
			}
		}
	case "rewrite", "grammar", "continue", "describe_image", "machine":
	default:
		return "", errors.New("Choose an available action")
	}
	body, err := json.Marshal(input)
	if err != nil {
		return "", errors.New("Could not prepare the request")
	}
	defer clear(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+"/v1/oni/actions", bytes.NewReader(body))
	if err != nil {
		return "", errors.New("Could not connect to Oni")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	safe := *client
	safe.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := safe.Do(req)
	if err != nil {
		return "", errors.New("Could not connect to Oni")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusBadRequest:
		if input.Mode == "guide_screen" {
			var denial struct {
				Error struct {
					Reason string `json:"reason"`
				} `json:"error"`
			}
			if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&denial) == nil && denial.Error.Reason == "guide_restricted" {
				return "", errors.New("Oni cannot guide sensitive or destructive actions")
			}
		}
		return "", fmt.Errorf("Oni request failed (HTTP %d)", res.StatusCode)
	case http.StatusUnauthorized:
		return "", errors.New("Connect your Ryoku Account")
	case http.StatusForbidden:
		var denial struct {
			Error struct {
				Reason string `json:"reason"`
			} `json:"error"`
		}
		if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&denial) == nil {
			switch denial.Error.Reason {
			case "consent_required":
				return "", errors.New("Review and accept the current terms in your Ryoku Account")
			case "account_on_hold":
				return "", errors.New("Oni access is on hold; contact Ryoku support")
			}
		}
		return "", errors.New("Your account does not have Oni access")
	case http.StatusTooManyRequests:
		return "", errors.New("Oni usage limit reached for this billing period")
	case http.StatusOK:
		var response struct {
			Result string `json:"result"`
		}
		if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&response) != nil || strings.TrimSpace(response.Result) == "" {
			return "", errors.New("Oni returned no readable text")
		}
		return response.Result, nil
	default:
		return "", fmt.Errorf("Oni request failed (HTTP %d)", res.StatusCode)
	}
}
