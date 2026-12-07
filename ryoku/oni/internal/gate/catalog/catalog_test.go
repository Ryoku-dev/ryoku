package catalog

import (
	"context"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
)

// A custom provider gets safe defaults: chat, bearer, and a tier that is
// paid for a host on the internet and free for one on this computer or a
// private network, until the person says otherwise; an Anthropic endpoint
// lists its models in Anthropic's shape. Nothing else is in the table.
func TestCustomProviderDefaults(t *testing.T) {
	table, err := Build([]Provider{
		{ID: " Mine ", BaseURL: "https://llm.example.com/v1/", Models: []Model{{ID: "m", Name: "M"}}},
		{ID: "lan", Name: "LAN box", BaseURL: "http://192.168.1.4:8000/v1", Auth: AuthNone, Protocol: proto.Anthropic, AllowPrivate: true},
		{ID: "box", BaseURL: "http://127.0.0.1:8000/v1", Tier: TierCredits, AllowPrivate: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	mine, ok := table.Find("mine")
	if !ok || !mine.Custom || mine.Name != "mine" || mine.Protocol != proto.Chat || mine.Auth != AuthBearer || mine.Keyless || mine.Tier != TierPaid || mine.BaseURL != "https://llm.example.com/v1" {
		t.Fatalf("mine = %+v", mine)
	}
	lan, _ := table.Find("lan")
	if !lan.Keyless || lan.Protocol != proto.Anthropic || lan.Tier != TierFree || lan.Listing.Shape != ShapeAnthropic {
		t.Fatalf("lan = %+v", lan)
	}
	if box, _ := table.Find("box"); box.Tier != TierCredits {
		t.Fatalf("the person's tier was not kept: %+v", box)
	}
	if len(table.Providers()) != 3 {
		t.Fatalf("%d providers after adding three", len(table.Providers()))
	}
	if empty, err := Build(nil); err != nil || len(empty.Providers()) != 0 {
		t.Fatalf("an empty list built %v, %v", empty.Providers(), err)
	}
}

// A custom provider is refused, with a sentence that says what to change,
// when it would clash with another or could not be reached.
func TestCustomProviderRefusals(t *testing.T) {
	for _, c := range []struct {
		p    Provider
		want string
	}{
		{Provider{ID: LlamaCpp, BaseURL: "https://x.test"}, "belongs to a local llama.cpp server"},
		{Provider{ID: "llamacpp-9931", BaseURL: "https://x.test"}, "belongs to a local llama.cpp server"},
		{Provider{ID: "tier", BaseURL: "https://x.test", Tier: TierLocal}, "use free, credits or paid"},
		{Provider{ID: "keyless", BaseURL: "https://x.test", Auth: AuthNone, Tier: TierPaid}, "cannot be paid"},
		{Provider{ID: "class", BaseURL: "https://x.test", Settings: map[string]ModelSetting{"m": {Class: "huge"}}}, "not light, standard or strong"},
		{Provider{ID: "tools", BaseURL: "https://x.test", Settings: map[string]ModelSetting{"m": {Tools: "maybe"}}}, "not yes or no"},
		{Provider{ID: "id", BaseURL: "https://x.test", Settings: map[string]ModelSetting{" m": {Class: ClassLight}}}, "cannot be a model id"},
		{Provider{ID: "a b", BaseURL: "https://x.test"}, "cannot be a provider id"},
		{Provider{ID: "ftp", BaseURL: "ftp://x.test"}, "http or https address"},
		{Provider{ID: "user", BaseURL: "https://me:pw@x.test"}, "http or https address"},
		{Provider{ID: "hdr", BaseURL: "https://x.test", Auth: AuthHeader}, "names no valid header"},
		{Provider{ID: "proto", BaseURL: "https://x.test", Protocol: "grpc"}, "speaks \"grpc\""},
		{Provider{ID: "shape", BaseURL: "https://x.test", Listing: Listing{Shape: "xml"}}, "cannot read"},
		{Provider{ID: "dialect", BaseURL: "https://x.test", Models: []Model{{ID: "m", Name: "M", ToolDialect: "smoke"}}}, "writes tool calls as"},
		{Provider{ID: "twice", BaseURL: "https://x.test", Models: []Model{{ID: "m", Name: "M"}, {ID: "m", Name: "M"}}}, "names the model m twice"},
	} {
		_, err := Build([]Provider{c.p})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%s: %v, want it to say %q", c.p.ID, err, c.want)
		}
	}
	twice := Provider{ID: "same", BaseURL: "https://x.test"}
	if _, err := Build([]Provider{twice, twice}); err == nil || !strings.Contains(err.Error(), "Two providers have the id same") {
		t.Fatalf("a repeated id: %v", err)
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
		_, err := Build([]Provider{c.p})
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
		if _, err := Build([]Provider{ok}); err != nil {
			t.Errorf("%s was refused: %v", ok.ID, err)
		}
		if ok.AllowPrivate {
			ok.AllowPrivate = false
			if _, err := Build([]Provider{ok}); err == nil || !strings.Contains(err.Error(), "private network") {
				t.Errorf("%s without allowPrivate: %v", ok.ID, err)
			}
		}
	}
	for _, host := range []string{"localhost", "100.72.1.9"} {
		if _, err := Build([]Provider{{ID: "near", BaseURL: "http://" + host + ":8000/v1"}}); err == nil || !strings.Contains(err.Error(), "private network") {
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
	found := ContextWithProvider(context.Background(), Provider{ID: LlamaCpp, AllowPrivate: true})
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
		{found, "10.0.0.2:443", false},
		{context.Background(), "10.0.0.2:443", false},
		{context.Background(), "203.0.113.7:443", true},
	} {
		err := DialControl(c.ctx, "tcp", c.address, nil)
		if (err == nil) != c.ok {
			t.Errorf("%s: %v, want allowed %v", c.address, err, c.ok)
		}
	}
}

// A model's class comes from the person's setting, then its parameter
// count (the server's or the one in its id), then what the listing says,
// then the words of its id, and is standard when nothing says.
func TestClassOf(t *testing.T) {
	for _, c := range []struct {
		m       Model
		setting string
		class   string
		by      string
	}{
		{Model{ID: "qwen3-1.7b", Params: 30_000_000_000}, ClassLight, ClassLight, ClassBySetting},
		{Model{ID: "anything", Params: 1_700_000_000}, "", ClassLight, ClassBySize},
		{Model{ID: "anything", Params: 4_500_000_000}, "", ClassLight, ClassBySize},
		{Model{ID: "anything", Params: 8_000_000_000}, "", ClassStandard, ClassBySize},
		{Model{ID: "anything", Params: 32_000_000_000}, "", ClassStrong, ClassBySize},
		{Model{ID: "Qwen2.5-Coder-1.5B-Instruct", Reasoning: true}, "", ClassLight, ClassBySize},
		{Model{ID: "llama-3.1-8b-instant"}, "", ClassStandard, ClassBySize},
		{Model{ID: "qwen3-30b-a3b"}, "", ClassStrong, ClassBySize},
		{Model{ID: "gemma-3-270m"}, "", ClassLight, ClassBySize},
		{Model{ID: "deepseek-chat", Reasoning: true}, "", ClassStrong, ClassByListing},
		{Model{ID: "tiny-window", Context: 4096}, "", ClassLight, ClassByListing},
		{Model{ID: "gpt-4o-mini"}, "", ClassLight, ClassByName},
		{Model{ID: "o4-mini"}, "", ClassLight, ClassByName},
		{Model{ID: "claude-haiku-4-5"}, "", ClassLight, ClassByName},
		{Model{ID: "gemini-2.5-flash"}, "", ClassLight, ClassByName},
		{Model{ID: "claude-opus-4-5"}, "", ClassStrong, ClassByName},
		{Model{ID: "gemini-2.5-pro"}, "", ClassStrong, ClassByName},
		{Model{ID: "kimi-k2-thinking"}, "", ClassStrong, ClassByName},
		{Model{ID: "minimax-m2"}, "", ClassStandard, ClassByDefault},
		{Model{ID: "gemma-3n-e2b-it"}, "", ClassStandard, ClassByDefault},
		{Model{ID: "claude-sonnet-4-5"}, "", ClassStandard, ClassByDefault},
		{Model{ID: "v3-model"}, "huge", ClassStandard, ClassByDefault},
	} {
		class, by := ClassOf(&c.m, c.setting)
		if class != c.class || by != c.by {
			t.Errorf("%s (setting %q): %s by %s, want %s by %s", c.m.ID, c.setting, class, by, c.class, c.by)
		}
	}
}

// Settling a provider adds the models only the person's settings name,
// applies their tools settings and gives every model a class; the
// provider's own slice is left as it was.
func TestSettleAppliesTheSettings(t *testing.T) {
	saved := []Model{{ID: "big-70b", Name: "Big", ToolsUnknown: true}, {ID: "chat", Name: "Chat", Tools: true}}
	p := Provider{ID: "mine", Custom: true, Models: saved, Settings: map[string]ModelSetting{
		"big-70b":  {Tools: ToolsYes},
		"chat":     {Class: ClassLight, Tools: ToolsNo},
		"unlisted": {Class: ClassStrong},
	}}
	got := Settle(p)
	if len(got.Models) != 3 || len(p.Models) != 2 || p.Models[0].Class != "" {
		t.Fatalf("models %+v, saved %+v", got.Models, p.Models)
	}
	big, chat, unlisted := got.Models[0], got.Models[1], got.Models[2]
	if big.Class != ClassStrong || !big.Tools || big.ToolsUnknown || big.ToolsBy != ToolsBySetting {
		t.Fatalf("big = %+v", big)
	}
	if chat.Class != ClassLight || chat.ClassBy != ClassBySetting || chat.Tools || chat.ToolsBy != ToolsBySetting {
		t.Fatalf("chat = %+v", chat)
	}
	if unlisted.ID != "unlisted" || !unlisted.Named || unlisted.Class != ClassStrong || !unlisted.ToolsUnknown {
		t.Fatalf("unlisted = %+v", unlisted)
	}
	p.Custom = false
	if found := Settle(p); len(found.Models) != 2 {
		t.Fatalf("a found server got models its settings name: %+v", found.Models)
	}
}
