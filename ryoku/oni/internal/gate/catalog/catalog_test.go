package catalog

import (
	"context"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
)

// The shipped table loads, every provider speaks a protocol Oni knows, and
// Anthropic and OpenAI are reached in their own protocols at the addresses
// the codecs append their paths to.
func TestBuiltinTable(t *testing.T) {
	table, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	if n := len(table.Providers()); n != 45 {
		t.Fatalf("%d built-in providers, want 45", n)
	}
	for _, p := range table.Providers() {
		if p.Custom || p.Local() {
			t.Fatalf("%s is marked custom or local", p.ID)
		}
		want := proto.Chat
		switch p.ID {
		case "anthropic":
			want = proto.Anthropic
		case "openai":
			want = proto.Responses
		}
		if p.Protocol != want {
			t.Fatalf("%s speaks %q, want %q", p.ID, p.Protocol, want)
		}
	}
	anthropic, _ := table.Find("Anthropic ")
	if anthropic.BaseURL != "https://api.anthropic.com" || anthropic.Auth != AuthHeader || anthropic.AuthHeader != "x-api-key" || anthropic.Listing.Shape != ShapeAnthropic {
		t.Fatalf("anthropic = %+v", anthropic)
	}
	openai, _ := table.Find("openai")
	if openai.BaseURL != "https://api.openai.com/v1" || openai.Auth != AuthBearer {
		t.Fatalf("openai = %+v", openai)
	}
	cohere, _ := table.Find("cohere")
	if !cohere.PlainSchemas {
		t.Fatal("cohere refuses optional schema keywords but is not marked")
	}
	openrouter, _ := table.Find("openrouter")
	if openrouter.ExtraHeaders["X-Title"] != "Oni" {
		t.Fatalf("openrouter headers = %v", openrouter.ExtraHeaders)
	}
	for _, gone := range []string{"kilo", "vercel", "ember"} {
		if _, ok := table.Find(gone); ok {
			t.Fatalf("%s is still in the table", gone)
		}
	}
	names := table.Providers()
	for i := 1; i < len(names); i++ {
		if names[i-1].Name > names[i].Name {
			t.Fatalf("the table is not sorted by name: %s before %s", names[i-1].Name, names[i].Name)
		}
	}
}

// A custom provider gets safe defaults: chat, bearer, paid until the user
// says otherwise.
func TestCustomProviderDefaults(t *testing.T) {
	table, err := Merge([]Provider{
		{ID: " Mine ", BaseURL: "https://llm.example.com/v1/", Models: []Model{{ID: "m", Name: "M"}}},
		{ID: "lan", Name: "LAN box", BaseURL: "http://192.168.1.4:8000/v1", Auth: AuthNone, Tier: TierFree, Protocol: proto.Anthropic, AllowPrivate: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	mine, ok := table.Find("mine")
	if !ok || !mine.Custom || mine.Name != "mine" || mine.Protocol != proto.Chat || mine.Auth != AuthBearer || mine.Keyless || mine.Tier != TierPaid || mine.BaseURL != "https://llm.example.com/v1" {
		t.Fatalf("mine = %+v", mine)
	}
	lan, _ := table.Find("lan")
	if !lan.Keyless || lan.Protocol != proto.Anthropic || lan.Tier != TierFree {
		t.Fatalf("lan = %+v", lan)
	}
	if len(table.Providers()) != 47 {
		t.Fatalf("%d providers after adding two", len(table.Providers()))
	}
}

// A custom provider is refused, with a sentence that says what to change,
// when it would clash with another or could not be reached.
func TestCustomProviderRefusals(t *testing.T) {
	for _, c := range []struct {
		p    Provider
		want string
	}{
		{Provider{ID: "groq", BaseURL: "https://x.test"}, "names groq twice"},
		{Provider{ID: LlamaCpp, BaseURL: "https://x.test"}, "belongs to a local provider"},
		{Provider{ID: "a b", BaseURL: "https://x.test"}, "cannot be a provider id"},
		{Provider{ID: "ftp", BaseURL: "ftp://x.test"}, "http or https address"},
		{Provider{ID: "user", BaseURL: "https://me:pw@x.test"}, "http or https address"},
		{Provider{ID: "hdr", BaseURL: "https://x.test", Auth: AuthHeader}, "names no valid header"},
		{Provider{ID: "proto", BaseURL: "https://x.test", Protocol: "grpc"}, "speaks \"grpc\""},
		{Provider{ID: "shape", BaseURL: "https://x.test", Listing: Listing{Shape: "xml"}}, "cannot read"},
		{Provider{ID: "dialect", BaseURL: "https://x.test", Models: []Model{{ID: "m", Name: "M", ToolDialect: "smoke"}}}, "writes tool calls as"},
		{Provider{ID: "twice", BaseURL: "https://x.test", Models: []Model{{ID: "m", Name: "M"}, {ID: "m", Name: "M"}}}, "names the model m twice"},
	} {
		_, err := Merge([]Provider{c.p})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%s: %v, want it to say %q", c.p.ID, err, c.want)
		}
	}
}

// A custom provider may not point at a link-local or cloud metadata
// address, list its models on another host, or set the headers the
// connection and the key own; a server on this computer or the local
// network is a fair custom provider.
func TestCustomProviderAddressesAndHeaders(t *testing.T) {
	base := "https://llm.example.com/v1"
	for _, c := range []struct {
		name string
		p    Provider
		want string
	}{
		{"link-local v4", Provider{BaseURL: "http://169.254.169.254/latest"}, "link-local or cloud metadata"},
		{"link-local v6", Provider{BaseURL: "http://[fe80::1]:8080/v1"}, "link-local or cloud metadata"},
		{"mapped link-local", Provider{BaseURL: "http://[::ffff:169.254.1.1]/v1"}, "link-local or cloud metadata"},
		{"metadata name", Provider{BaseURL: "http://metadata.google.internal/v1"}, "link-local or cloud metadata"},
		{"metadata name with dot", Provider{BaseURL: "http://Metadata.Google.Internal./v1"}, "link-local or cloud metadata"},
		{"aws v6 metadata", Provider{BaseURL: "http://[fd00:ec2::254]/v1"}, "link-local or cloud metadata"},
		{"listing on another host", Provider{BaseURL: base, Listing: Listing{URL: "https://evil.test/models"}}, "same host and port"},
		{"listing on another port", Provider{BaseURL: base, Listing: Listing{URL: "https://llm.example.com:8443/models"}}, "same host and port"},
		{"listing over http", Provider{BaseURL: base, Listing: Listing{URL: "http://llm.example.com/models"}}, "same host and port"},
		{"host header", Provider{BaseURL: base, ExtraHeaders: map[string]string{"Host": "evil.test"}}, "Oni sets itself"},
		{"authorization", Provider{BaseURL: base, ExtraHeaders: map[string]string{"authorization": "Bearer x"}}, "Oni sets itself"},
		{"api key", Provider{BaseURL: base, ExtraHeaders: map[string]string{"X-API-Key": "x"}}, "Oni sets itself"},
		{"cookie", Provider{BaseURL: base, ExtraHeaders: map[string]string{"Cookie": "a=b"}}, "Oni sets itself"},
		{"length", Provider{BaseURL: base, ExtraHeaders: map[string]string{"Content-Length": "1"}}, "Oni sets itself"},
		{"encoding", Provider{BaseURL: base, ExtraHeaders: map[string]string{"Transfer-Encoding": "chunked"}}, "Oni sets itself"},
		{"connection", Provider{BaseURL: base, ExtraHeaders: map[string]string{"Connection": "close"}}, "Oni sets itself"},
		{"upgrade", Provider{BaseURL: base, ExtraHeaders: map[string]string{"Upgrade": "h2c"}}, "Oni sets itself"},
		{"sec", Provider{BaseURL: base, ExtraHeaders: map[string]string{"Sec-Fetch-Site": "same-origin"}}, "Oni sets itself"},
		{"proxy", Provider{BaseURL: base, ExtraHeaders: map[string]string{"Proxy-Connection": "keep-alive"}}, "Oni sets itself"},
		{"bad name", Provider{BaseURL: base, ExtraHeaders: map[string]string{"X Title": "a"}}, "not a valid header name"},
		{"line break", Provider{BaseURL: base, ExtraHeaders: map[string]string{"X-Title": "a\r\nInjected: yes"}}, "control character"},
		{"zero byte", Provider{BaseURL: base, ExtraHeaders: map[string]string{"X-Title": "a\x00"}}, "control character"},
	} {
		c.p.ID = "custom"
		_, err := Merge([]Provider{c.p})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want it to say %q", c.name, err, c.want)
		}
	}
	for _, ok := range []Provider{
		{ID: "loop", BaseURL: "http://127.0.0.1:8000/v1", Listing: Listing{URL: "http://127.0.0.1:8000/v1/models"}, AllowPrivate: true},
		{ID: "loop6", BaseURL: "http://[::1]:8000/v1", AllowPrivate: true},
		{ID: "lan", BaseURL: "http://192.168.1.4:8000/v1", ExtraHeaders: map[string]string{"X-Title": "Oni\tdesk"}, AllowPrivate: true},
		{ID: "ula", BaseURL: "http://[fd12:3456::1]:8000/v1", AllowPrivate: true},
		{ID: "named", BaseURL: "https://llm.example.com", Listing: Listing{URL: "https://LLM.example.com:443/models"}},
	} {
		if _, err := Merge([]Provider{ok}); err != nil {
			t.Errorf("%s was refused: %v", ok.ID, err)
		}
		if ok.AllowPrivate {
			ok.AllowPrivate = false
			if _, err := Merge([]Provider{ok}); err == nil || !strings.Contains(err.Error(), "private network") {
				t.Errorf("%s without allowPrivate: %v", ok.ID, err)
			}
		}
	}
	for _, host := range []string{"localhost", "100.72.1.9"} {
		if _, err := Merge([]Provider{{ID: "near", BaseURL: "http://" + host + ":8000/v1"}}); err == nil || !strings.Contains(err.Error(), "private network") {
			t.Errorf("%s without allowPrivate: %v", host, err)
		}
	}
}

// A provider's name is checked again where it resolved, as it is dialled:
// link-local and metadata addresses never, this computer and private
// networks only for a custom provider saved to reach them.
func TestDialChecksWhereANameResolved(t *testing.T) {
	custom := ContextWithProvider(context.Background(), Provider{ID: "box", Custom: true, AllowPrivate: true})
	plain := ContextWithProvider(context.Background(), Provider{ID: "box", Custom: true})
	builtIn := ContextWithProvider(context.Background(), Provider{ID: "groq", AllowPrivate: true})
	for _, c := range []struct {
		ctx     context.Context
		address string
		ok      bool
	}{
		{custom, "192.168.1.4:8000", true},
		{custom, "[fd12:3456::1]:8000", true},
		{custom, "127.0.0.1:8000", true},
		{custom, "169.254.169.254:80", false},
		{custom, "[fd00:ec2::254]:80", false},
		{custom, "100.100.100.200:80", false},
		{custom, "[::ffff:169.254.169.254]:80", false},
		{plain, "192.168.1.4:8000", false},
		{plain, "100.72.1.9:8000", false},
		{plain, "[::1]:8000", false},
		{plain, "203.0.113.7:443", true},
		{builtIn, "10.0.0.2:443", false},
		{context.Background(), "10.0.0.2:443", false},
		{context.Background(), "203.0.113.7:443", true},
	} {
		err := DialControl(c.ctx, "tcp", c.address, nil)
		if (err == nil) != c.ok {
			t.Errorf("%s: %v, want allowed %v", c.address, err, c.ok)
		}
	}
	table, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	p, _ := table.Find("groq")
	p.AllowPrivate = true
	if err := check(&p, map[string]bool{}); err == nil || !strings.Contains(err.Error(), "built in") {
		t.Fatalf("a built-in provider allowed a private network: %v", err)
	}
}
