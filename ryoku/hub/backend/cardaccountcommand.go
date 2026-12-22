package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

var cardAccountIDPattern = regexp.MustCompile(`^ra_[a-z0-9]{8,64}$`)

func cardAccountStart(ctx context.Context) (any, error) {
	server, e := cardAccountServer()
	if e != nil {
		return nil, e
	}
	unlock, e := cardAccountLock(ctx)
	if e != nil {
		return nil, e
	}
	defer unlock()
	cfg, meta, e := cardAccountDiscover(ctx, server)
	if e != nil {
		return nil, e
	}
	// Check durable keyring availability before asking the user to authorize.
	if e = cardAccountSecret(ctx, server, "store", "availability", map[string]bool{"available": true}, nil); e != nil {
		return nil, e
	}
	if e = cardAccountSecret(ctx, server, "clear", "availability", nil, nil); e != nil {
		return nil, e
	}
	scopes := []string{}
	for _, scope := range strings.Fields(cfg.Auth.Scopes) {
		if !strings.HasPrefix(scope, "ryoku-server-") {
			scopes = append(scopes, scope)
		}
	}
	scopes = append(scopes, cardAccountScope(server))
	var answer struct {
		Device   string `json:"device_code"`
		Code     string `json:"user_code"`
		URI      string `json:"verification_uri"`
		Complete string `json:"verification_uri_complete"`
		Expires  int    `json:"expires_in"`
		Interval int    `json:"interval"`
		Error    string `json:"error"`
	}
	_, e = cardAccountForm(ctx, meta.Device, url.Values{"client_id": {cfg.Auth.ClientID}, "scope": {strings.Join(scopes, " ")}}, &answer)
	if answer.Error == "invalid_scope" {
		return nil, errors.New("This server is not registered for Ryoku sign-in; its server scope must be enabled in Clerk")
	}
	if e != nil {
		return nil, errors.New("The identity provider refused device sign-in")
	}
	uri := answer.Complete
	if uri == "" {
		uri = answer.URI
	}
	u, ue := url.Parse(uri)
	if ue != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Opaque != "" || answer.Device == "" || len(answer.Device) > 4096 || answer.Code == "" || len(answer.Code) > 80 || strings.ContainsAny(answer.Code, "\x00\r\n") || answer.Expires < 1 || answer.Expires > 3600 {
		return nil, errors.New("The identity provider returned an invalid device code")
	}
	if answer.Interval < 1 {
		answer.Interval = 5
	}
	if answer.Interval > 60 {
		return nil, errors.New("The identity provider returned an invalid polling interval")
	}
	now := time.Now().Unix()
	p := cardAccountPending{Server: server, Issuer: meta.Issuer, ClientID: cfg.Auth.ClientID, Endpoint: meta.Token, Revocation: meta.Revocation, Device: answer.Device, UserCode: answer.Code, Verification: uri, Expires: now + int64(answer.Expires), Next: now + int64(answer.Interval), Interval: int64(answer.Interval)}
	if e = cardAccountSecret(ctx, server, "store", "pending", p, nil); e != nil {
		return nil, e
	}
	if e = cardAccountOpen(ctx, uri); e != nil {
		_ = cardAccountSecret(ctx, server, "clear", "pending", nil, nil)
		return nil, e
	}
	return cardAccountFlow(p), nil
}
func cardAccountFlow(p cardAccountPending) any {
	return map[string]any{"state": "pending", "userCode": p.UserCode, "verification": p.Verification, "expiresAt": p.Expires, "nextPollAt": p.Next}
}
func cardAccountPoll(ctx context.Context) (any, error) {
	server, e := cardAccountServer()
	if e != nil {
		return nil, e
	}
	unlock, e := cardAccountLock(ctx)
	if e != nil {
		return nil, e
	}
	defer unlock()
	var p cardAccountPending
	if e = cardAccountSecret(ctx, server, "lookup", "pending", nil, &p); e != nil {
		return nil, errors.New("No Account sign-in is waiting")
	}
	if p.Server != server || !cardAccountEndpoint(p.Endpoint, p.Issuer) || p.Interval < 1 || p.Interval > 60 {
		return nil, errors.New("Invalid pending Account sign-in")
	}
	now := time.Now().Unix()
	if now >= p.Expires {
		_ = cardAccountSecret(ctx, server, "clear", "pending", nil, nil)
		return nil, errors.New("The sign-in code expired; sign in again")
	}
	if now < p.Next {
		return cardAccountFlow(p), nil
	}
	// Persist next time before making the request, including when it fails.
	p.Next = now + p.Interval
	if e = cardAccountSecret(ctx, server, "store", "pending", p, nil); e != nil {
		return nil, e
	}
	var answer cardAccountToken
	status, e := cardAccountForm(ctx, p.Endpoint, url.Values{"client_id": {p.ClientID}, "grant_type": {cardAccountGrant}, "device_code": {p.Device}}, &answer)
	switch answer.Error {
	case "authorization_pending":
		return cardAccountFlow(p), nil
	case "slow_down":
		p.Interval += 5
		if p.Interval > 60 {
			p.Interval = 60
		}
		p.Next = now + p.Interval
		if e = cardAccountSecret(ctx, server, "store", "pending", p, nil); e != nil {
			return nil, e
		}
		return cardAccountFlow(p), nil
	case "access_denied", "expired_token":
		_ = cardAccountSecret(ctx, server, "clear", "pending", nil, nil)
		return nil, errors.New("Account sign-in was denied or expired")
	case "":
	default:
		_ = cardAccountSecret(ctx, server, "clear", "pending", nil, nil)
		return nil, errors.New("Account sign-in was refused")
	}
	if e != nil || status != 200 {
		return nil, errors.New("Account sign-in could not be checked; retry before the code expires")
	}
	if answer.Access == "" || cardAccountTTL(answer.Expires) == 0 {
		return nil, errors.New("Account sign-in returned invalid credentials")
	}
	var identity cardAccountIdentity
	if _, e = cardAccountRequest(ctx, "GET", server+"/v1/account", answer.Access, "", nil, &identity); e != nil {
		return nil, e
	}
	if !cardAccountIDPattern.MatchString(identity.Account.ID) {
		return nil, errors.New("Account service returned an invalid identity")
	}
	record := cardAccountRecord{Server: server, Issuer: p.Issuer, ClientID: p.ClientID, Endpoint: p.Endpoint, Revocation: p.Revocation, Access: answer.Access, Refresh: answer.Refresh, Expires: cardAccountTTL(answer.Expires), AccountID: identity.Account.ID}
	if e = cardAccountSecret(ctx, server, "store", "tokens", record, nil); e != nil {
		return nil, e
	}
	if e = cardAccountSecret(ctx, server, "clear", "pending", nil, nil); e != nil {
		return nil, e
	}
	return map[string]any{"state": "signed_in", "accountID": identity.Account.ID}, nil
}

type accountEmberAccess struct {
	Entitlement *bool `json:"entitlement"`
	Available   bool  `json:"available"`
}

func cardAccountStatus(ctx context.Context) (any, error) {
	server, e := cardAccountServer()
	if e != nil {
		return map[string]any{"state": "unconfigured", "message": e.Error()}, nil
	}
	var pending cardAccountPending
	if e = cardAccountSecret(ctx, server, "lookup", "pending", nil, &pending); e == nil && pending.Server == server && pending.Expires > time.Now().Unix() {
		return cardAccountFlow(pending), nil
	} else if e != nil && !os.IsNotExist(e) {
		return nil, e
	}
	server, token, e := cardAccountAccess(ctx)
	if e != nil {
		if errors.Is(e, cardAccountUnavailable) {
			return map[string]any{"state": "unavailable", "message": e.Error()}, nil
		}
		return map[string]any{"state": "signed_out", "server": server, "message": e.Error()}, nil
	}
	var identity cardAccountIdentity
	if e = cardAccountAPI(ctx, server, token, "GET", "/v1/account", nil, &identity); e != nil {
		return nil, e
	}
	// A model service outage must not stop the user seeing their account.
	var ember *accountEmberAccess
	var tools accountEmberAccess
	modelCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if err := cardAccountAPI(modelCtx, server, token, "GET", "/v1/tools", nil, &tools); err == nil && tools.Entitlement != nil {
		ember = &tools
	}
	return map[string]any{"state": "signed_in", "server": server, "accountID": identity.Account.ID, "username": identity.Account.Username, "credits": identity.credits(), "ember": ember}, nil
}
func runCardAccount(args []string) error {
	if len(args) == 0 {
		return errors.New("account needs status|signin|poll|cancel|signout|ember|website")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	var out any
	var e error
	switch args[0] {
	case "status":
		out, e = cardAccountStatus(ctx)
	case "signin":
		out, e = cardAccountStart(ctx)
	case "poll":
		out, e = cardAccountPoll(ctx)
	case "cancel", "signout":
		var server string
		server, e = cardAccountServer()
		if e != nil {
			break
		}
		var unlock func()
		if args[0] == "signout" {
			// before the account lock, the order accountEmberMint takes them in
			if unlock, e = cardAccountNamedLock(ctx, "ember.lock"); e != nil {
				break
			}
			defer unlock()
		}
		unlock, e = cardAccountLock(ctx)
		if e != nil {
			break
		}
		defer unlock()
		e = cardAccountSecret(ctx, server, "clear", "pending", nil, nil)
		if args[0] == "signout" {
			var r cardAccountRecord
			if cardAccountSecret(ctx, server, "lookup", "tokens", nil, &r) == nil && r.Refresh != "" && cardAccountEndpoint(r.Revocation, r.Issuer) {
				revokeCtx, stop := context.WithTimeout(ctx, 3*time.Second)
				_, _ = cardAccountForm(revokeCtx, r.Revocation, url.Values{"token": {r.Refresh}, "client_id": {r.ClientID}, "token_type_hint": {"refresh_token"}}, nil)
				stop()
			}
			e = cardAccountSecret(ctx, server, "clear", "tokens", nil, nil)
			_ = accountEmberDrop(ctx, server)
		}
		out = map[string]any{"state": "signed_out"}
	case "ember":
		out, e = accountEmber(ctx, args[1:])
	case "website":
		var server string
		server, e = cardAccountServer()
		if e != nil {
			break
		}
		var cfg cardAccountConfig
		e = cardAccountAPI(ctx, server, "", "GET", "/v1/config", nil, &cfg)
		if e == nil {
			e = cardAccountOpen(ctx, cfg.AccountURL)
		}
		out = map[string]bool{"opened": e == nil}
	default:
		e = errors.New("Unknown Account command")
	}
	if e != nil {
		return e
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}
