package keeper

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"ryoku/oni/internal/kura/connect"
	"ryoku/oni/internal/kura/store"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

// useHTTP sends a request with an item attached for a named caller and
// streams the scrubbed answer back: a head event, then O frames.
func (k *Keeper) useHTTP(c opmux.Call) (any, error) {
	var a wire.LinkUseHTTPArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	if a.Role != wire.RoleAgent && a.Role != wire.RoleGate {
		return nil, invalidArgs("A use names its caller as agent or gate.")
	}
	method := strings.ToUpper(a.Method)
	if method == "" {
		method = http.MethodGet
	}
	target, err := httpTarget(method, a.URL)
	if err != nil {
		return nil, err
	}
	k.begin()
	defer k.end()
	who := requesterLabel(a.Requester)
	v, gen, err := k.ensureUnlocked(c.Context(), who, a.Item, "")
	if err != nil {
		return nil, err
	}
	ctx, done := bound(c.Context(), gen)
	defer done()

	kinds := []store.Kind{store.KindKey, store.KindVariable, store.KindLogin}
	if a.Role == wire.RoleGate {
		kinds = []store.Kind{store.KindKey}
	}
	item, err := findItem(v, a.Item, kinds...)
	if err != nil {
		if a.Role == wire.RoleGate {
			return nil, denied("The Gate may use only a key bound to the host it calls.")
		}
		return nil, storeError(err)
	}
	u := &use{
		kind:      useHTTP,
		requester: a.Requester,
		target:    target,
		summary:   target,
		gate:      a.Role == wire.RoleGate,
		options:   []string{wire.VerdictOnce, wire.VerdictSession, wire.VerdictAlways, wire.VerdictDeny},
		bindTo: func(it store.Item) (store.Binding, error) {
			parsed, _ := url.Parse(a.URL)
			host := strings.ToLower(parsed.Host)
			if p := parsed.Port(); (parsed.Scheme == "https" && p == "443") || (parsed.Scheme == "http" && p == "80") {
				host = strings.ToLower(parsed.Hostname())
			}
			attach := defaultAttach(it)
			return store.Binding{Kind: store.BindHost, Host: host, Methods: []string{method}, PathPrefix: "/", Attach: &attach, AllowHTTP: parsed.Scheme == "http"}, nil
		},
	}
	in := involved{item: item}
	if b, ok := store.MatchHost(item, method, a.URL); ok {
		in.binding = &b
	}
	u.items = []involved{in}
	verdict, err := k.decide(ctx, v, u)
	if err != nil {
		if !u.gate {
			k.record(v, u, verdict, outcomeOf(err))
		}
		return nil, useError(ctx, err, nil)
	}
	cred, err := credential(v, u.items[0])
	if err != nil {
		k.record(v, u, verdict, "failed")
		return nil, useError(ctx, err, nil)
	}
	defer clear(cred.Value)
	scrub := textScrubber(credentialSecrets(cred))

	var body io.Reader
	if a.Body {
		body = c.Stdin()
	}
	resp, err := k.client.Do(ctx, cred, connect.Request{Method: method, URL: a.URL, Header: http.Header(a.Header), Body: body})
	if err != nil {
		k.record(v, u, verdict, "failed")
		return nil, useError(ctx, err, scrub)
	}
	defer resp.Body.Close()
	if err := c.Event(wire.EventHead, wire.HeadEvent{Status: resp.Status, Header: resp.Header}); err != nil {
		k.record(v, u, verdict, "failed")
		return nil, useError(ctx, err, scrub)
	}
	n, err := io.Copy(c.Stdout(), resp.Body)
	if err != nil {
		k.record(v, u, verdict, "failed")
		return nil, useError(ctx, err, scrub)
	}
	k.record(v, u, verdict, "status "+strconv.Itoa(resp.Status))
	return wire.UseHTTPResult{Status: resp.Status, Bytes: n}, nil
}

// httpTarget is the request as events and prompts name it: the method and
// the URL without its query or fragment, which may carry the caller's own
// secrets.
func httpTarget(method, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", invalidArgs("The address is not an http or https URL.")
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	return shownText(method+" "+u.Scheme+"://"+strings.ToLower(u.Host)+path, 300), nil
}

// defaultAttach is how a value goes on a request to a host the item is not
// yet bound to: as its other hosts take it, else as a bearer token, and a
// login always as basic authentication.
func defaultAttach(item store.Item) store.Attach {
	if item.Kind == store.KindLogin {
		return store.Attach{Type: store.AttachBasic}
	}
	for _, b := range item.Bindings {
		if b.Kind == store.BindHost && b.Attach != nil {
			return *b.Attach
		}
	}
	return store.Attach{Type: store.AttachBearer}
}

// credential fetches the value the approved use sends. A login travels as
// user:password for basic authentication.
func credential(v *store.Vault, in involved) (connect.Credential, error) {
	attach := defaultAttach(in.item)
	cred := connect.Credential{Name: in.item.Name}
	if in.binding != nil {
		if in.binding.Attach != nil {
			attach = *in.binding.Attach
		}
		cred.AllowHTTP, cred.AllowPrivate = in.binding.AllowHTTP, in.binding.AllowPrivate
	}
	cred.Attach = connect.Attach{Type: attach.Type, Name: attach.Name, Prefix: attach.Prefix}
	if in.item.Kind == store.KindLogin {
		login, err := v.Login(in.item.Name)
		if err != nil {
			return connect.Credential{}, err
		}
		defer login.Wipe()
		if login.Item.ID != in.item.ID {
			return connect.Credential{}, store.ErrNotFound
		}
		value := make([]byte, 0, len(login.Username)+1+len(login.Password))
		value = append(append(append(value, login.Username...), ':'), login.Password...)
		cred.Value = value
		return cred, nil
	}
	secret, err := secretOf(v, in.item)
	if err != nil {
		return connect.Credential{}, err
	}
	cred.Value = secret
	return cred, nil
}

// credentialSecrets is every form of the credential an error may repeat:
// the whole value, and the secret part that travels alone for basic
// (the password) and cloudflare (the token).
func credentialSecrets(cred connect.Credential) []connect.Secret {
	secrets := []connect.Secret{{Name: cred.Name, Value: cred.Value}}
	switch cred.Attach.Type {
	case store.AttachBasic, store.AttachCloudflare:
		if i := bytes.IndexByte(cred.Value, ':'); i >= 0 {
			secrets = append(secrets, connect.Secret{Name: cred.Name, Value: cred.Value[i+1:]})
		}
	}
	return secrets
}
