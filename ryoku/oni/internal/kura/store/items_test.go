package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func hostBinding(host string, mode Mode, attach Attach) Binding {
	return Binding{Kind: BindHost, Host: host, Mode: mode, Attach: &attach}
}

func TestPutValidation(t *testing.T) {
	_, v, _ := newStore(t)
	if _, err := v.PutSet(Set{Name: "web"}); err != nil {
		t.Fatal(err)
	}
	bearer := Attach{Type: AttachBearer}
	big := make([]byte, MaxValue+1)
	cases := map[string]ItemInput{
		"unknown kind":            {Kind: "note", Name: new("NOTE_ONE"), Value: []byte("x")},
		"lower-case name":         {Kind: KindKey, Name: new("github_token"), Value: []byte("v")},
		"one-letter name":         {Kind: KindKey, Name: new("A"), Value: []byte("v")},
		"name with dash":          {Kind: KindVariable, Name: new("MY-VAR"), Value: []byte("v")},
		"no name":                 {Kind: KindKey, Value: []byte("v")},
		"key without value":       {Kind: KindKey, Name: new("API_KEY")},
		"empty key":               {Kind: KindKey, Name: new("API_KEY"), Value: []byte("\n")},
		"key with line break":     {Kind: KindKey, Name: new("API_KEY"), Value: []byte("a\nb")},
		"value over 64 KiB":       {Kind: KindVariable, Name: new("BIG_ONE"), Value: big},
		"variable with NUL":       {Kind: KindVariable, Name: new("NUL_VAR"), Value: []byte("a\x00b")},
		"set on a key":            {Kind: KindKey, Name: new("API_KEY"), Set: new("web"), Value: []byte("v")},
		"bad set name":            {Kind: KindVariable, Name: new("SOME_VAR"), Set: new("Web App"), Value: []byte("v")},
		"provider on a variable":  {Kind: KindVariable, Name: new("SOME_VAR"), Provider: new("openai"), Value: []byte("v")},
		"bad provider":            {Kind: KindKey, Name: new("API_KEY"), Provider: new("Open AI"), Value: []byte("v")},
		"password on a key":       {Kind: KindKey, Name: new("API_KEY"), Value: []byte("v"), Password: []byte("p")},
		"value on a login":        {Kind: KindLogin, Name: new("Site"), Value: []byte("v"), Password: []byte("p")},
		"login without password":  {Kind: KindLogin, Name: new("Site"), Username: new("ana")},
		"login label with break":  {Kind: KindLogin, Name: new("Si\nte"), Password: []byte("p")},
		"login label too long":    {Kind: KindLogin, Name: new(strings.Repeat("x", 101)), Password: []byte("p")},
		"password with tab":       {Kind: KindLogin, Name: new("Site"), Password: []byte("pa\tss")},
		"bad otp algorithm":       {Kind: KindLogin, Name: new("Site"), Password: []byte("p"), OTP: &OTPInput{Seed: "JBSWY3DPEHPK3PXP", Algorithm: "MD5"}},
		"otp five digits":         {Kind: KindLogin, Name: new("Site"), Password: []byte("p"), OTP: &OTPInput{Seed: "JBSWY3DPEHPK3PXP", Digits: 5}},
		"otp nine digits":         {Kind: KindLogin, Name: new("Site"), Password: []byte("p"), OTP: &OTPInput{Seed: "otpauth://totp/x?secret=JBSWY3DPEHPK3PXP&digits=9"}},
		"otp hotp link":           {Kind: KindLogin, Name: new("Site"), Password: []byte("p"), OTP: &OTPInput{Seed: "otpauth://hotp/x?secret=JBSWY3DPEHPK3PXP&counter=1"}},
		"otp not base32":          {Kind: KindLogin, Name: new("Site"), Password: []byte("p"), OTP: &OTPInput{Seed: "not-base32-!!"}},
		"otp seed too short":      {Kind: KindLogin, Name: new("Site"), Password: []byte("p"), OTP: &OTPInput{Seed: "JBSWY3DP"}},
		"otp period too short":    {Kind: KindLogin, Name: new("Site"), Password: []byte("p"), OTP: &OTPInput{Seed: "JBSWY3DPEHPK3PXP", Period: 5}},
		"otp link without secret": {Kind: KindLogin, Name: new("Site"), Password: []byte("p"), OTP: &OTPInput{Seed: "otpauth://totp/x?digits=6"}},
		"otp on a key":            {Kind: KindKey, Name: new("API_KEY"), Value: []byte("v"), OTP: &OTPInput{Seed: "JBSWY3DPEHPK3PXP"}},
	}
	bindingCases := map[string]struct {
		kind    Kind
		binding Binding
	}{
		"host without attach":        {KindKey, Binding{Kind: BindHost, Host: "api.example.com", Mode: ModeAllow}},
		"host not a host":            {KindKey, hostBinding("not a host", ModeAllow, bearer)},
		"host with scheme":           {KindKey, hostBinding("https://api.example.com", ModeAllow, bearer)},
		"bare wildcard":              {KindKey, hostBinding("*.com", ModeAllow, bearer)},
		"bad mode":                   {KindKey, hostBinding("api.example.com", "always", bearer)},
		"no mode":                    {KindKey, hostBinding("api.example.com", "", bearer)},
		"trace method":               {KindKey, Binding{Kind: BindHost, Host: "api.example.com", Mode: ModeAsk, Methods: []string{"TRACE"}, Attach: &bearer}},
		"connect method":             {KindKey, Binding{Kind: BindHost, Host: "api.example.com", Mode: ModeAsk, Methods: []string{"connect"}, Attach: &bearer}},
		"relative path prefix":       {KindKey, Binding{Kind: BindHost, Host: "api.example.com", Mode: ModeAsk, PathPrefix: "v1/", Attach: &bearer}},
		"dot segment in prefix":      {KindKey, Binding{Kind: BindHost, Host: "api.example.com", Mode: ModeAsk, PathPrefix: "/v1/../admin", Attach: &bearer}},
		"query in prefix":            {KindKey, Binding{Kind: BindHost, Host: "api.example.com", Mode: ModeAsk, PathPrefix: "/v1?x=1", Attach: &bearer}},
		"unknown attach":             {KindKey, hostBinding("api.example.com", ModeAllow, Attach{Type: "cookie"})},
		"header without name":        {KindKey, hostBinding("api.example.com", ModeAllow, Attach{Type: AttachHeader})},
		"header with space":          {KindKey, hostBinding("api.example.com", ModeAllow, Attach{Type: AttachHeader, Name: "X Key"})},
		"header Host":                {KindKey, hostBinding("api.example.com", ModeAllow, Attach{Type: AttachHeader, Name: "host"})},
		"header Content-Length":      {KindKey, hostBinding("api.example.com", ModeAllow, Attach{Type: AttachHeader, Name: "content-length"})},
		"header Proxy-Authorization": {KindKey, hostBinding("api.example.com", ModeAllow, Attach{Type: AttachHeader, Name: "Proxy-Authorization"})},
		"header prefix break":        {KindKey, hostBinding("api.example.com", ModeAllow, Attach{Type: AttachHeader, Name: "X-Key", Prefix: "a\nb"})},
		"bearer with name":           {KindKey, hostBinding("api.example.com", ModeAllow, Attach{Type: AttachBearer, Name: "X"})},
		"query without name":         {KindKey, hostBinding("api.example.com", ModeAllow, Attach{Type: AttachQuery})},
		"query with prefix":          {KindKey, hostBinding("api.example.com", ModeAllow, Attach{Type: AttachQuery, Name: "key", Prefix: "x"})},
		"login with bearer":          {KindLogin, hostBinding("api.example.com", ModeAllow, bearer)},
		"host binding with path":     {KindKey, Binding{Kind: BindHost, Host: "api.example.com", Mode: ModeAllow, Attach: &bearer, Program: "/usr/bin/gh"}},
		"relative program":           {KindKey, Binding{Kind: BindProgram, Program: "bin/gh", Mode: ModeAllow}},
		"unclean program":            {KindKey, Binding{Kind: BindProgram, Program: "/usr/bin/../bin/sh", Mode: ModeAllow}},
		"missing program":            {KindKey, Binding{Kind: BindProgram, Program: "/nonexistent/program", Mode: ModeAllow}},
		"program is a directory":     {KindKey, Binding{Kind: BindProgram, Program: "/usr/bin", Mode: ModeAllow}},
		"program with host":          {KindKey, Binding{Kind: BindProgram, Program: "/bin/sh", Mode: ModeAllow, Host: "x.example.com"}},
		"program on a login":         {KindLogin, Binding{Kind: BindProgram, Program: "/bin/sh", Mode: ModeAllow}},
		"window on a key":            {KindKey, Binding{Kind: BindWindow, AppID: "firefox", Mode: ModeAsk}},
		"window allow":               {KindLogin, Binding{Kind: BindWindow, AppID: "firefox", Mode: ModeAllow}},
		"window bad app id":          {KindLogin, Binding{Kind: BindWindow, AppID: "fire fox", Mode: ModeAsk}},
		"window title break":         {KindLogin, Binding{Kind: BindWindow, AppID: "firefox", Title: "a\nb", Mode: ModeAsk}},
		"window with host":           {KindLogin, Binding{Kind: BindWindow, AppID: "firefox", Host: "x.example.com", Mode: ModeAsk}},
		"unknown binding":            {KindKey, Binding{Kind: "socket", Mode: ModeAsk}},
	}
	for name, c := range bindingCases {
		in := ItemInput{Kind: c.kind, Bindings: &[]Binding{c.binding}}
		if c.kind == KindLogin {
			in.Name, in.Password = new("Site"), []byte("password")
		} else {
			in.Name, in.Value = new("API_KEY"), []byte("value")
		}
		cases["binding: "+name] = in
	}
	tooMany := make([]Binding, maxBindings+1)
	for i := range tooMany {
		tooMany[i] = hostBinding("h"+strings.Repeat("x", i)+".example.com", ModeAsk, bearer)
	}
	cases["too many bindings"] = ItemInput{Kind: KindKey, Name: new("API_KEY"), Value: []byte("v"), Bindings: &tooMany}
	for name, in := range cases {
		if _, err := v.Put(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	if items, _ := v.Items(ItemFilter{}); len(items) != 0 {
		t.Fatalf("refused puts left %d items", len(items))
	}
	if _, err := v.Put(ItemInput{Kind: KindVariable, Name: new("SOME_VAR"), Set: new("missing"), Value: []byte("v")}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("variable in a missing set: %v", err)
	}
}

func TestBindingsAreNormalised(t *testing.T) {
	_, v, _ := newStore(t)
	item := mustPut(t, v, ItemInput{Kind: KindKey, Name: new("API_KEY"), Value: []byte("value\r\n"), Bindings: &[]Binding{
		{Kind: BindHost, Host: " API.Example.COM ", Mode: ModeAsk, Methods: []string{"get", "GET", "post"}, Attach: &Attach{Type: AttachHeader, Name: "x-api-key"}},
		{Kind: BindHost, Host: "api.example.com", Mode: ModeAsk, Methods: []string{"GET", "POST"}, Attach: &Attach{Type: AttachHeader, Name: "X-Api-Key"}},
	}})
	if len(item.Bindings) != 1 {
		t.Fatalf("a repeated binding was kept: %+v", item.Bindings)
	}
	b := item.Bindings[0]
	if b.Host != "api.example.com" || strings.Join(b.Methods, ",") != "GET,POST" || b.Attach.Name != "X-Api-Key" {
		t.Fatalf("binding not normalised: %+v", b)
	}
	if got := secretValue(t, v, "API_KEY"); got != "value" {
		t.Fatalf("pasted line break kept: %q", got)
	}
	login := mustPut(t, v, ItemInput{Kind: KindLogin, Name: new("Site"), Password: []byte("pw"), Bindings: &[]Binding{{Kind: BindWindow, AppID: "firefox"}}})
	if login.Bindings[0].Mode != ModeAsk {
		t.Fatalf("a window binding without a mode is %q, want ask", login.Bindings[0].Mode)
	}
}

func TestDuplicateNamesPerKind(t *testing.T) {
	_, v, _ := newStore(t)
	for _, set := range []string{"one", "two"} {
		if _, err := v.PutSet(Set{Name: set}); err != nil {
			t.Fatal(err)
		}
	}
	putKey(t, v, "API_KEY", "a-value")
	mustPut(t, v, ItemInput{Kind: KindLogin, Name: new("Site"), Password: []byte("pw")})
	mustPut(t, v, ItemInput{Kind: KindVariable, Name: new("DB_URL"), Set: new("one"), Value: []byte("1")})
	mustPut(t, v, ItemInput{Kind: KindVariable, Name: new("DB_URL"), Set: new("two"), Value: []byte("2")})
	mustPut(t, v, ItemInput{Kind: KindVariable, Name: new("API_KEY"), Set: new("one"), Value: []byte("in a set")})
	mustPut(t, v, ItemInput{Kind: KindVariable, Name: new("LONE_VAR"), Value: []byte("plain")})
	refused := map[string]ItemInput{
		"second key":                    {Kind: KindKey, Name: new("API_KEY"), Value: []byte("b")},
		"second login":                  {Kind: KindLogin, Name: new("Site"), Password: []byte("pw")},
		"same variable in a set":        {Kind: KindVariable, Name: new("DB_URL"), Set: new("one"), Value: []byte("3")},
		"set-less variable named a key": {Kind: KindVariable, Name: new("API_KEY"), Value: []byte("c")},
		"key named a set-less variable": {Kind: KindKey, Name: new("LONE_VAR"), Value: []byte("d")},
		"second set-less variable":      {Kind: KindVariable, Name: new("LONE_VAR"), Value: []byte("e")},
	}
	for name, in := range refused {
		if _, err := v.Put(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	if got := secretValue(t, v, "two/DB_URL"); got != "2" {
		t.Fatalf("set variable %q", got)
	}
	if got := secretValue(t, v, "API_KEY"); got != "a-value" {
		t.Fatalf("bare API_KEY reads %q, want the key", got)
	}
}

func TestPutKeepsWhatItIsNotGiven(t *testing.T) {
	path, v, _ := newStore(t)
	login := mustPut(t, v, ItemInput{Kind: KindLogin, Name: new("Site"), Username: new("ana"), Password: []byte("first-pass"),
		OTP: &OTPInput{Seed: "otpauth://totp/Site:ana?secret=JBSWY3DPEHPK3PXP&algorithm=SHA256&digits=8&period=60"}})
	if login.OTP == nil || *login.OTP != (OTP{Algorithm: OTPSHA256, Digits: 8, Period: 60}) || login.Username != "ana" || !login.HasCode || login.Size != len("first-pass") {
		t.Fatalf("login listing %+v", login)
	}
	listed, _ := v.Items(ItemFilter{Kind: KindLogin})
	if len(listed) != 1 || listed[0].Username != "ana" {
		t.Fatalf("the username is not listed: %+v", listed)
	}
	bindings := []Binding{{Kind: BindWindow, AppID: "firefox", Title: "Site", Mode: ModeAsk}, {Kind: BindHost, Host: "site.example.com", Mode: ModeAsk, Attach: &Attach{Type: AttachBasic}}}
	bound := mustPut(t, v, ItemInput{ID: login.ID, Kind: KindLogin, Bindings: &bindings})
	ids := []string{bound.Bindings[0].ID, bound.Bindings[1].ID}
	if !bindingIDRule.MatchString(ids[0]) || ids[0] == ids[1] {
		t.Fatalf("binding ids %q", ids)
	}
	got, err := v.Login("Site")
	if err != nil || string(got.Password) != "first-pass" || string(got.Username) != "ana" || len(got.Seed) != 10 {
		t.Fatalf("a binding change lost values: %v", err)
	}
	seed, err := v.Reveal(login.ID, FieldCode)
	if err != nil || string(seed) != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("seed reveal %q %v", seed, err)
	}
	if name, err := v.Reveal(login.ID, FieldUsername); err != nil || string(name) != "ana" {
		t.Fatalf("username reveal %q %v", name, err)
	}
	// a binding sent back as listed keeps its id
	again := mustPut(t, v, ItemInput{ID: login.ID, Kind: KindLogin, Bindings: &bound.Bindings})
	if again.Bindings[0].ID != ids[0] || again.Bindings[1].ID != ids[1] {
		t.Fatalf("re-saved bindings changed ids: %+v", again.Bindings)
	}
	if _, err := v.SetBindingMode(login.ID, ids[0], ModeAllow); !errors.Is(err, ErrInvalid) {
		t.Fatalf("window binding set to allow: %v", err)
	}
	moded, err := v.SetBindingMode(login.ID, ids[1], ModeAllow)
	if err != nil || moded.Bindings[1].Mode != ModeAllow {
		t.Fatalf("SetBindingMode: %+v %v", moded.Bindings, err)
	}
	if _, err := v.SetBindingMode(login.ID, "b-0000000000000000", ModeAllow); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown binding: %v", err)
	}
	updated := mustPut(t, v, ItemInput{ID: login.ID, Kind: KindLogin, Username: new(""), OTP: &OTPInput{}})
	if updated.Username != "" || updated.HasCode || updated.OTP != nil || len(updated.Bindings) != 2 {
		t.Fatalf("clearing username and seed: %+v", updated)
	}
	if _, err := v.Reveal(login.ID, FieldUsername); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cleared username still reveals: %v", err)
	}
	if _, err := v.Put(ItemInput{ID: login.ID, Kind: KindKey, Value: []byte("x")}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("kind change: %v", err)
	}
	if _, err := v.Put(ItemInput{ID: "i-0000000000000000", Kind: KindKey, Value: []byte("x")}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
	if err := v.Remove(login.ID); err != nil {
		t.Fatal(err)
	}
	_ = v.Lock()
	v = unlock(t, path)
	if _, err := v.Login("Site"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("removed login: %v", err)
	}
}

func TestMatchHost(t *testing.T) {
	bearer := Attach{Type: AttachBearer}
	item := Item{Bindings: []Binding{
		{Kind: BindHost, Host: "api.example.com", Mode: ModeAsk, Attach: &bearer},
		{Kind: BindHost, Host: "api.example.com", Mode: ModeAllow, Methods: []string{"GET"}, PathPrefix: "/v1", Attach: &bearer},
		{Kind: BindHost, Host: "*.files.example.com", Mode: ModeAllow, Attach: &bearer},
		{Kind: BindHost, Host: "local.example.com:8443", Mode: ModeAllow, Attach: &bearer},
		{Kind: BindHost, Host: "plain.example.com", Mode: ModeAllow, AllowHTTP: true, Attach: &bearer},
		{Kind: BindProgram, Program: "/usr/bin/gh", Mode: ModeAllow},
	}}
	cases := []struct {
		method, url string
		match       bool
		mode        Mode
	}{
		{"GET", "https://api.example.com/v1/users", true, ModeAllow},
		{"get", "https://API.example.com:443/v1", true, ModeAllow},
		{"POST", "https://api.example.com/v1/users", true, ModeAsk},
		{"GET", "https://api.example.com/v10", true, ModeAsk},
		{"GET", "https://api.example.com/v1/../admin", false, ""},
		{"GET", "https://api.example.com/v1%2F..%2Fadmin", false, ""},
		{"GET", "https://api.example.com/v1%2Fadmin", true, ModeAsk},
		{"GET", "https://api.example.com.evil.net/v1", false, ""},
		{"GET", "https://evilapi.example.com/v1", false, ""},
		{"GET", "http://api.example.com/v1", false, ""},
		{"GET", "https://user:pw@api.example.com/v1", false, ""},
		{"TRACE", "https://api.example.com/v1", false, ""},
		{"CONNECT", "https://api.example.com/v1", false, ""},
		{"GET", "https://a.files.example.com/x", true, ModeAllow},
		{"GET", "https://files.example.com/x", false, ""},
		{"GET", "https://local.example.com:8443/", true, ModeAllow},
		{"GET", "https://local.example.com/", false, ""},
		{"GET", "http://plain.example.com/", true, ModeAllow},
		{"GET", "ftp://api.example.com/", false, ""},
		{"GET", "https://[::1]/", false, ""},
		{"GET", "not a url", false, ""},
	}
	for _, c := range cases {
		b, ok := MatchHost(item, c.method, c.url)
		if ok != c.match || (ok && b.Mode != c.mode) {
			t.Errorf("%s %s: matched %v mode %q, want %v %q", c.method, c.url, ok, b.Mode, c.match, c.mode)
		}
	}
	b, _ := MatchHost(item, "GET", "https://api.example.com/v1")
	b.Attach.Type = "changed"
	if item.Bindings[1].Attach.Type != AttachBearer {
		t.Fatal("a matched binding shares memory with the item")
	}
}

func TestMatchProgramAndWindow(t *testing.T) {
	item := Item{Bindings: []Binding{
		{Kind: BindProgram, Program: "/usr/bin/gh", Mode: ModeAsk},
		{Kind: BindWindow, AppID: "firefox", Title: "GitHub", Mode: ModeAsk},
		{Kind: BindWindow, AppID: "org.gnome.Terminal", Mode: ModeAsk},
	}}
	for path, want := range map[string]bool{"/usr/bin/gh": true, "/usr/bin/../bin/gh": true, "/usr/local/bin/gh": false, "gh": false} {
		if _, ok := MatchProgram(item, path); ok != want {
			t.Errorf("program %s: %v, want %v", path, ok, want)
		}
	}
	windows := []struct {
		app, title string
		want       bool
	}{
		{"firefox", "Sign in to github - Mozilla Firefox", true},
		{"firefox", "Example Domain", false},
		{"Firefox", "GitHub", false},
		{"org.gnome.Terminal", "anything", true},
		{"chromium", "GitHub", false},
	}
	for _, w := range windows {
		if _, ok := MatchWindow(item, w.app, w.title); ok != w.want {
			t.Errorf("window %s %q: %v, want %v", w.app, w.title, ok, w.want)
		}
	}
}

func TestProgramPinning(t *testing.T) {
	_, v, _ := newStore(t)
	dir := t.TempDir()
	program := filepath.Join(dir, "tool")
	content := []byte("#!/bin/sh\necho hi\n")
	if err := os.WriteFile(program, content, 0o555); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "tool-link")
	if err := os.Symlink(program, link); err != nil {
		t.Fatal(err)
	}
	notExec := filepath.Join(dir, "data")
	if err := os.WriteFile(notExec, content, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	bindings := []Binding{{Kind: BindProgram, Program: program, Mode: ModeAllow}, {Kind: BindProgram, Program: link, Mode: ModeAsk}}
	if unix.Access("/bin/sh", unix.W_OK) != nil && unix.Access("/bin", unix.W_OK) != nil && unix.Access("/", unix.W_OK) != nil {
		bindings = append(bindings, Binding{Kind: BindProgram, Program: "/bin/sh", Mode: ModeAllow, Pinned: true, SHA256: "forged"})
	}
	item := mustPut(t, v, ItemInput{Kind: KindKey, Name: new("TOOL_KEY"), Value: []byte("v"), Bindings: &bindings})
	for _, b := range item.Bindings[:2] {
		if !b.Pinned || b.SHA256 != hex.EncodeToString(sum[:]) {
			t.Errorf("%s in a writable directory: pinned %v %s", b.Program, b.Pinned, b.SHA256)
		}
	}
	if len(item.Bindings) == 3 && (item.Bindings[2].Pinned || item.Bindings[2].SHA256 != "") {
		t.Errorf("a system program was pinned, or a forged pin kept: %+v", item.Bindings[2])
	}
	if _, err := v.Put(ItemInput{ID: item.ID, Kind: KindKey, Bindings: &[]Binding{{Kind: BindProgram, Program: notExec, Mode: ModeAllow}}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("non-executable file: %v", err)
	}
}

func TestSets(t *testing.T) {
	path, v, _ := newStore(t)
	refused := map[string]Set{
		"bad name":          {Name: "Web App"},
		"relative path":     {Name: "web", Path: "code/web"},
		"unclean path":      {Name: "web", Path: "/home/ana/code/../web"},
		"path with a break": {Name: "web", Path: "/home/ana/a\nb"},
	}
	for name, in := range refused {
		if _, err := v.PutSet(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	web, err := v.PutSet(Set{Name: "web", Path: "/home/ana/code/web"})
	if err != nil || web.ID == "" || web.Path != "/home/ana/code/web" {
		t.Fatalf("new set %+v %v", web, err)
	}
	if _, err := v.PutSet(Set{Name: "web"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a second set named web: %v", err)
	}
	if _, err := v.PutSet(Set{ID: "s-0000000000000000", Name: "other"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown set id: %v", err)
	}
	item := mustPut(t, v, ItemInput{Kind: KindVariable, Name: new("PORT"), Set: new("web"), Value: []byte("8080")})
	renamed, err := v.PutSet(Set{ID: web.ID, Name: "site", Path: "/srv/site"})
	if err != nil || renamed.Name != "site" || renamed.Items != 1 || renamed.Path != "/srv/site" {
		t.Fatalf("rename %+v %v", renamed, err)
	}
	if got := secretValue(t, v, "site/PORT"); got != "8080" {
		t.Fatalf("variable after the set's rename: %q", got)
	}
	if err := v.RemoveSet(web.ID); !errors.Is(err, ErrInvalid) {
		t.Fatalf("removing a set that holds variables: %v", err)
	}
	_ = v.Lock()
	v = unlock(t, path)
	sets, _ := v.Sets()
	if len(sets) != 1 || sets[0].Items != 1 || sets[0].Path != "/srv/site" || sets[0].ID != web.ID {
		t.Fatalf("sets after reopen %+v", sets)
	}
	if err := v.Remove(item.ID); err != nil {
		t.Fatal(err)
	}
	if err := v.RemoveSet(web.ID); err != nil {
		t.Fatal(err)
	}
	if sets, _ := v.Sets(); len(sets) != 0 {
		t.Fatalf("%d sets left", len(sets))
	}
}

func TestImportEnv(t *testing.T) {
	_, v, _ := newStore(t)
	putKey(t, v, "API_KEY", "a-key")
	pairs, err := ParseEnv("PORT=8080\nHOST=localhost\n")
	if err != nil {
		t.Fatal(err)
	}
	result, err := v.ImportEnv("web", pairs, false)
	if err != nil || result.Added != 2 || result.Updated != 0 || result.Skipped != 0 || len(result.Names) != 2 {
		t.Fatalf("first import %+v %v", result, err)
	}
	if sets, _ := v.Sets(); len(sets) != 1 || sets[0].Name != "web" || sets[0].Items != 2 {
		t.Fatalf("the import did not make its set: %+v", sets)
	}
	again, _ := ParseEnv("PORT=9090\nDEBUG=1\n")
	result, err = v.ImportEnv("web", again, false)
	if err != nil || result.Added != 1 || result.Skipped != 1 || secretValue(t, v, "web/PORT") != "8080" {
		t.Fatalf("import without overwrite %+v %v", result, err)
	}
	result, err = v.ImportEnv("web", again, true)
	if err != nil || result.Updated != 2 || secretValue(t, v, "web/PORT") != "9090" {
		t.Fatalf("import with overwrite %+v %v", result, err)
	}
	clash, _ := ParseEnv("NEW_ONE=1\nAPI_KEY=2\n")
	if _, err := v.ImportEnv("", clash, true); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a set-less import over a key's name: %v", err)
	}
	if _, err := v.Secret("NEW_ONE"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a refused import stored part of itself: %v", err)
	}
}

func TestGrants(t *testing.T) {
	_, v, _ := newStore(t)
	item := putKey(t, v, "API_KEY", "value")
	now := time.Now()
	v.now = func() time.Time { return now }
	if _, err := v.AddGrant(GrantInput{ItemID: "i-0000000000000000", Kind: "http", Requester: "claude", Target: "api.example.com"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("grant on a missing item: %v", err)
	}
	if _, err := v.AddGrant(GrantInput{ItemID: item.ID, Kind: "http", Requester: "claude\n", Target: "api.example.com"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("grant with a line break: %v", err)
	}
	if _, err := v.AddGrant(GrantInput{ItemID: item.ID, Requester: "claude", Target: "api.example.com"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("grant without a kind: %v", err)
	}
	session, err := v.AddGrant(GrantInput{ItemID: item.ID, Kind: "http", Requester: "claude", Target: "api.example.com", Session: "s1"})
	if err != nil || session.Scope != ScopeSession || session.Item != "API_KEY" {
		t.Fatalf("session grant %+v %v", session, err)
	}
	until := now.Add(time.Hour)
	timed, err := v.AddGrant(GrantInput{ItemID: item.ID, Kind: "http", Requester: "codex", Target: "api.example.com", Expires: &until})
	if err != nil || timed.Scope != ScopeAlways {
		t.Fatalf("timed grant %+v %v", timed, err)
	}
	if _, ok, _ := v.FindGrant(item.ID, "http", "claude", "api.example.com", "s2"); ok {
		t.Fatal("a session grant covered another session")
	}
	if _, ok, _ := v.FindGrant(item.ID, "http", "claude", "api.example.com", "s1"); !ok {
		t.Fatal("a session grant did not cover its session")
	}
	if _, ok, _ := v.FindGrant(item.ID, "run", "claude", "api.example.com", "s1"); ok {
		t.Fatal("an http grant covered a run")
	}
	if _, ok, _ := v.FindGrant(item.ID, "http", "codex", "api.example.com", "any"); !ok {
		t.Fatal("a live grant did not cover its use")
	}
	now = now.Add(2 * time.Hour)
	if _, ok, _ := v.FindGrant(item.ID, "http", "codex", "api.example.com", "any"); ok {
		t.Fatal("an expired grant still covers")
	}
	if err := v.EndSession("s1"); err != nil {
		t.Fatal(err)
	}
	if grants, _ := v.Grants(""); len(grants) != 0 {
		t.Fatalf("%d grants left after the session ended", len(grants))
	}
	again, _ := v.AddGrant(GrantInput{ItemID: item.ID, Kind: "fill", Requester: "pi", Target: "x"})
	if err := v.RevokeGrant(session.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoking an ended grant: %v", err)
	}
	if err := v.Remove(item.ID); err != nil {
		t.Fatal(err)
	}
	if err := v.RevokeGrant(again.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a grant outlived its item: %v", err)
	}
}

func TestOptions(t *testing.T) {
	path, v, _ := newStore(t)
	if o, _ := v.Options(); o != (Options{LockOnScreen: true, LockOnSuspend: true, IdleMinutes: 0}) {
		t.Fatalf("a new store's options %+v", o)
	}
	for _, bad := range []int{-1, maxIdleMinutes + 1} {
		if err := v.SetOptions(Options{IdleMinutes: bad}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("idle %d: %v", bad, err)
		}
	}
	chosen := Options{LockOnScreen: false, LockOnSuspend: true, IdleMinutes: 30}
	if err := v.SetOptions(chosen); err != nil {
		t.Fatal(err)
	}
	_ = v.Lock()
	v = unlock(t, path)
	if o, _ := v.Options(); o != chosen {
		t.Fatalf("options after reopen %+v", o)
	}
}

func TestOlderBodyReadsWithOptionDefaults(t *testing.T) {
	for name, meta := range map[string]string{
		"options without the lock switches": `{"items":[],"sets":[],"grants":[],"options":{"idleMinutes":15},"events":[],"eventSeq":0}`,
		"no options at all":                 `{"items":[],"sets":[],"grants":[],"events":[],"eventSeq":0}`,
	} {
		plain := binary.BigEndian.AppendUint32(nil, uint32(len(meta)))
		b, err := decodeBody(append(plain, meta...), bytes.Clone)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !b.Options.LockOnScreen || !b.Options.LockOnSuspend {
			t.Errorf("%s: %+v, want both lock switches on", name, b.Options)
		}
	}
}
