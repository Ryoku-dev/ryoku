package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
)

type oniAccount struct{ origin, token string }

func oniCurrentAccount(ctx context.Context) (oniAccount, error) {
	origin, token, err := cardAccountAccess(ctx)
	if err != nil {
		return oniAccount{}, err
	}
	return oniAccount{origin: origin, token: token}, nil
}

func oniSetupCommand(args []string, input io.Reader, output io.Writer) error {
	if len(args) != 1 {
		return errors.New("oni needs status, action or route")
	}
	if args[0] == "action" {
		return oniActionCommand(input, output)
	}
	if args[0] == "route" {
		return oniRouteCommand(input, output)
	}
	if args[0] != "status" {
		return errors.New("Unknown Oni command")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	account, err := oniCurrentAccount(ctx)
	if err != nil {
		state := "account"
		if errors.Is(err, cardAccountUnavailable) || strings.HasPrefix(err.Error(), "Account request refused (HTTP 5") || strings.Contains(err.Error(), "Account service returned unreadable data") {
			state = "unavailable"
		}
		return json.NewEncoder(output).Encode(map[string]any{"state": state})
	}
	status, err := oniFetchStatus(ctx, cardAccountHTTP, account)
	if err != nil {
		return json.NewEncoder(output).Encode(map[string]any{"state": "unavailable"})
	}
	return json.NewEncoder(output).Encode(status)
}
