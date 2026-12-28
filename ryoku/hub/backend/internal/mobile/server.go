package mobile

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

func (s Service) identity() (tls.Certificate, error) {
	path := filepath.Join(s.Dir, "identity.pem")
	if data, err := os.ReadFile(path); err == nil {
		return tls.X509KeyPair(data, data)
	} else if !errors.Is(err, os.ErrNotExist) {
		return tls.Certificate{}, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(now.UnixNano()), Subject: pkix.Name{CommonName: "Ryoku Hub"},
		NotBefore: now.Add(-24 * time.Hour), NotAfter: now.AddDate(10, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	private, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, err
	}
	data := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	data = append(data, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: private})...)
	if err := s.Write(path, data, 0600); err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(data, data)
}

func (s Service) serve(address string) error {
	lock, err := s.acquire()
	if err != nil {
		return err
	}
	defer lock.Close()
	cert, err := s.identity()
	if err != nil {
		return err
	}
	var listener net.Listener
	port := 47618
	if address != "" {
		host, _, err := net.SplitHostPort(address)
		if err != nil || host != "127.0.0.1" {
			return errors.New("explicit listener must be on loopback")
		}
		listener, err = net.Listen("tcp4", address)
		if err != nil {
			return err
		}
		defer listener.Close()
		port = listener.Addr().(*net.TCPAddr).Port
	}
	err = s.change(func(st *state) error {
		st.Invite, st.Expires = "", 0
		st.Captures = nil
		for id := range st.Tunes {
			s.clearTune(st, id)
		}
		st.Pin, st.Port = hash(string(cert.Certificate[0])), port
		st.Networks, st.Loopback = []networkAddress{}, listener != nil
		return nil
	})
	if err != nil {
		return err
	}
	s.view = &screenBridge{Service: s, open: openScreen}
	if controls, err := s.view.listen(); err == nil {
		defer controls.Close()
	} else {
		log.Printf("Ryoku Hub screen picker: %v", err)
	}
	srv := &http.Server{
		ConnContext: connectionContext,
		Handler:     s.handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second,
		ReadTimeout: 10 * time.Minute, WriteTimeout: 10 * time.Minute, MaxHeaderBytes: 16 << 10,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
		ErrorLog:  log.New(io.Discard, "", 0),
	}
	stop := make(chan struct{})
	defer close(stop)
	go s.expireOffers(stop)
	if listener != nil {
		return srv.ServeTLS(listener, "", "")
	}
	return s.listenNetworks(srv)
}

func send(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func fail(w http.ResponseWriter, status int, message string) {
	send(w, status, map[string]string{"error": message})
}

// failCode carries the machine-readable reason of the contract, so a phone can
// tell "unlock the desktop" from "this feature is off" without reading English.
func failCode(w http.ResponseWriter, status int, message, code string) {
	body := map[string]string{"error": message}
	// A refusal that means nothing beyond "not for this phone" carries no code, so the phone
	// does not throw away what it saved.
	if code != "" {
		body["code"] = code
	}
	send(w, status, body)
}

func decode(w http.ResponseWriter, r *http.Request, limit int64, dst any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if decoder.Decode(dst) != nil || decoder.Decode(new(any)) != io.EOF {
		fail(w, 400, "Invalid request")
		return false
	}
	return true
}

func (st *state) authorized(r *http.Request) string {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if ok && len(token) == 43 {
		for id, digest := range st.Keys {
			if validID(id) && match(token, digest) {
				return id
			}
		}
	}
	return ""
}

type endpoint func(http.ResponseWriter, *http.Request, state, string)

func (s Service) stillAllowed(r *http.Request, allowed func(permissions) bool) bool {
	st, err := s.read()
	id := st.authorized(r)
	return err == nil && id != "" && allowed(st.forPhone(id)) && s.unlocked(r.Context())
}

func lockedAccess(p permissions) permissions {
	locked := permissions{}
	if p.Controls && p.LockedControls {
		locked = permissions{Controls: true, Music: p.Music, phoneGrants: phoneGrants{LockedControls: true}}
	}
	// Ryoni while locked is its own grant: it opens no control, no media and no screen.
	if p.Ryoni && p.RyoniLocked {
		locked.Ryoni, locked.Reviews, locked.RyoniLocked = true, p.Reviews, true
	}
	return locked
}

// ryoniStillAllowed is stillAllowed for the routes that may answer while locked.
func (s Service) ryoniStillAllowed(r *http.Request, allowed func(permissions) bool) bool {
	p, _ := s.controlAccess(r)
	return allowed(p)
}

// Read grants after the lock query so revocation during that query takes effect.
func (s Service) controlAccess(r *http.Request) (permissions, bool) {
	mode := s.output(r.Context(), "ryoku-shell", "lock", "status")
	if mode != "unlocked" && mode != "locked" {
		return permissions{}, false
	}
	st, err := s.read()
	if err != nil || r.Context().Err() != nil {
		return permissions{}, false
	}
	id := st.authorized(r)
	if id == "" {
		return permissions{}, false
	}
	p := st.forPhone(id)
	if mode == "locked" {
		return lockedAccess(p), true
	}
	return p, false
}

func (s Service) lockActionAllowed(r *http.Request, allowed func(permissions) bool, eligible bool) bool {
	if !eligible {
		return s.stillAllowed(r, allowed)
	}
	p, _ := s.controlAccess(r)
	return allowed(p)
}

func clipboard(p permissions) bool { return p.Clipboard }
func files(p permissions) bool     { return p.Files }
func controls(p permissions) bool  { return p.Controls }

func preview(p permissions) bool { return p.Preview }

func (s Service) handler() http.Handler {
	s.monitor = &desktopMonitor{marker: secret()}
	if s.view == nil {
		s.view = &screenBridge{Service: s, open: openScreen}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/pair", s.redeem)
	secureRoute := func(route string, right access, fn endpoint) {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			st, err := s.read()
			if err != nil {
				fail(w, 503, offUnavailable)
				return
			}
			id := st.authorized(r)
			st.permissions = st.forPhone(id)
			switch {
			case id == "":
				fail(w, 401, "Pair this phone again")
			case !right.may(st.permissions):
				// A Ryoni phone hears which right went away: denied makes it drop the chats it
				// saved, approvals and the bots list do not.
				refused := right.gone(st.permissions)
				failCode(w, 403, refused.off, refused.code)
			default:
				fn(w, r, st, id)
			}
		})
	}
	secure := func(route string, allowed func(permissions) bool, fn endpoint) {
		secureRoute(route, plain(allowed), fn)
	}
	unlocked := func(fn endpoint) endpoint {
		return func(w http.ResponseWriter, r *http.Request, st state, id string) {
			if !s.unlocked(r.Context()) {
				fail(w, 403, "Unlock your desktop first")
				return
			}
			fn(w, r, st, id)
		}
	}
	all := func(permissions) bool { return true }
	secure("GET /v1/status", all, s.status)
	secure("GET /v1/events", all, s.events)
	secure("GET /v1/wallpaper", preview, unlocked(s.wallpaper))
	secure("DELETE /v1/pair", all, func(w http.ResponseWriter, _ *http.Request, _ state, id string) {
		if s.revoke(id) != nil {
			fail(w, 500, "Could not remove this phone")
			return
		}
		send(w, 200, struct{}{})
	})
	secure("GET /v1/clipboard", clipboard, unlocked(s.readClip))
	secure("POST /v1/clipboard", clipboard, unlocked(s.writeClip))
	secure("POST /v1/control", controls, s.control)
	desk := &deskBridge{Service: s}
	secure("GET /v1/desk", controls, unlocked(desk.list))
	secure("POST /v1/desk/open", controls, unlocked(desk.open))
	secure("POST /v1/desk/commands", controls, unlocked(desk.create))
	secure("DELETE /v1/desk/commands/{id}", controls, unlocked(desk.remove))
	secure("POST /v1/tune/{id}", canPlayTune, unlocked(s.pauseTune))
	ryoni := func(fn endpoint) endpoint {
		return func(w http.ResponseWriter, r *http.Request, st state, id string) {
			if s.unlocked(r.Context()) {
				fn(w, r, st, id)
				return
			}
			// Grants read after the lock query, so taking one away during that
			// query still stops the request. An unknown state is refused too.
			p, _ := s.controlAccess(r)
			if !p.Ryoni || !p.RyoniLocked {
				failCode(w, 403, "Unlock your desktop first", "locked")
				return
			}
			fn(w, r, st, id)
		}
	}
	s.kitRoutes(secureRoute, unlocked, ryoni)
	remoteMirror := &mirrorBridge{Service: s}
	secure("GET /v1/mirror/status", mirrorEnabled, unlocked(remoteMirror.mirrorStatus))
	secure("POST /v1/mirror/start", mirrorEnabled, unlocked(remoteMirror.mirrorStart))
	secure("GET /v1/mirror/cast", mirrorEnabled, unlocked(remoteMirror.cast))
	secure("POST /v1/mirror/cast", mirrorEnabled, unlocked(remoteMirror.cast))
	collection := binderBridge{Service: s, slot: make(chan struct{}, 1)}
	secure("GET /v1/binder", binderEnabled, unlocked(collection.handle))
	secure("GET /v1/binder/{id}", binderEnabled, unlocked(collection.handle))
	secure("POST /v1/binder", binderEnabled, unlocked(collection.handle))
	view := s.view
	secure("GET /v1/screen", screens, unlocked(view.stream))
	input := newInputBridge(s)
	input.direct = view.active
	secure("POST /v1/input", inputEnabled, input.handle)
	secure("GET /v1/update/{digest}", updates, unlocked(s.fetchAPK))
	tunes := newMusicBridge(s)
	musicAccess := func(allowed func(permissions) bool, fn endpoint) endpoint {
		return func(w http.ResponseWriter, r *http.Request, st state, id string) {
			if !lockedMusicRoute(r) {
				unlocked(fn)(w, r, st, id)
				return
			}
			p, _ := s.controlAccess(r)
			if !allowed(p) {
				fail(w, 403, "Unlock your desktop first")
				return
			}
			fn(w, r, st, id)
		}
	}
	secure("GET /v1/music/now", music, musicAccess(music, tunes.now))
	secure("GET /v1/music/levels", music, tunes.levels)
	secure("GET /v1/music/art/{id}", music, musicAccess(music, tunes.art))
	secure("GET /v1/music/{section}", music, musicAccess(music, tunes.browse))
	secure("POST /v1/music/continue", musicControls, unlocked(tunes.resume))
	secure("GET /v1/music/download/{id}", musicFiles, unlocked(tunes.download))
	secure("POST /v1/music/play", musicControls, musicAccess(musicControls, tunes.play))
	secure("POST /v1/music/control", musicControls, musicAccess(musicControls, tunes.control))
	secure("POST /v1/capture/{id}", files, unlocked(s.capture))
	secure("DELETE /v1/capture/{id}", files, unlocked(s.capture))
	secure("POST /v1/files", files, unlocked(s.receive))
	secure("GET /v1/files/{id}", files, unlocked(s.pickup))
	secure("DELETE /v1/files/{id}", files, unlocked(s.pickup))
	slots := make(chan struct{}, 8)
	polls := make(chan struct{}, 16)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Header.Get("Origin") != "" || !localPeer(r) {
			fail(w, 403, "Local network only")
			return
		}
		pool := slots
		if r.URL.Path == "/v1/events" {
			pool = polls
		}
		select {
		case pool <- struct{}{}:
			defer func() { <-pool }()
		default:
			fail(w, 429, "Desktop is busy")
			return
		}
		if r.Method == http.MethodPost && r.URL.Path != "/v1/files" && !strings.HasPrefix(r.URL.Path, "/v1/capture/") {
			_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(10 * time.Second))
		}
		mux.ServeHTTP(w, r)
	})
}

func (s Service) redeem(w http.ResponseWriter, r *http.Request) {
	var req struct{ Code, Name string }
	if !decode(w, r, 2048, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 128 || strings.ContainsAny(req.Name, "<>") ||
		strings.IndexFunc(req.Name, func(c rune) bool { return !unicode.IsPrint(c) }) >= 0 {
		fail(w, 400, "Choose a shorter phone name")
		return
	}
	id, token := newID(), secret()
	invalid := errors.New("pairing expired")
	err := s.change(func(st *state) error {
		if !st.pending() || !match(req.Code, st.Invite) {
			return invalid
		}
		if !s.unlocked(r.Context()) {
			return errors.New("desktop unavailable")
		}
		st.Invite, st.Expires = "", 0
		if previous := st.authorized(r); previous != "" {
			id = previous
			delete(st.Captures, previous)
			s.clearTune(st, previous)
			for i := range st.Devices {
				if st.Devices[i].ID == id {
					st.Devices[i].Name = req.Name
					st.Devices[i].LockedControls = false
				}
			}
		} else {
			st.Devices = append(st.Devices, device{
				ID: id, Name: req.Name,
				phoneGrants: phoneGrants{Mirror: true, Ryoni: true, Reviews: true, RyoniLocked: true},
			})
		}
		st.Keys[id] = hash(token)
		return nil
	})
	if err == invalid {
		fail(w, 401, "Scan a new pairing code")
		return
	}
	if err != nil {
		fail(w, 503, "Could not save this phone")
		return
	}
	send(w, 200, map[string]string{"name": hostname(), "token": token, "id": id})
}
