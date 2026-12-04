package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

type oniStatus struct {
	Active       *bool    `json:"active"`
	Source       *string  `json:"source"`
	UsedPercent  *float64 `json:"usedPercent"`
	PeriodEndsAt *int64   `json:"periodEndsAt"`
	Requests     *int     `json:"requests"`
	Reason       *string  `json:"reason"`
	State        string   `json:"state"`
}

func oniFetchStatus(ctx context.Context, client *http.Client, account oniAccount) (oniStatus, error) {
	var status oniStatus
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, account.origin+"/v1/oni", nil)
	if err != nil {
		return status, err
	}
	req.Header.Set("Authorization", "Bearer "+account.token)
	safe := *client
	safe.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := safe.Do(req)
	if err != nil {
		return status, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&status) != nil || status.Active == nil || status.Requests == nil || *status.Requests < 0 {
		return oniStatus{}, errors.New("Oni status unavailable")
	}
	if status.UsedPercent != nil && (*status.UsedPercent < 0 || *status.UsedPercent > 100) {
		return oniStatus{}, errors.New("Oni status unavailable")
	}
	if status.Reason != nil && *status.Reason == "limit_reached" {
		status.State = "limit"
	} else if *status.Active && status.Reason != nil && *status.Reason == "account_on_hold" {
		status.State = "account_on_hold"
	} else if *status.Active && status.Reason != nil && *status.Reason == "service_unavailable" {
		status.State = "unavailable"
	} else if *status.Active && status.Reason != nil && *status.Reason == "consent_required" {
		status.State = "consent_required"
	} else if !*status.Active && status.Reason != nil && *status.Reason == "not_entitled" {
		status.State = "not_entitled"
	} else if *status.Active && status.Reason == nil && status.UsedPercent != nil {
		status.State = "ready"
	} else {
		return oniStatus{}, errors.New("Oni status unavailable")
	}
	return status, nil
}
