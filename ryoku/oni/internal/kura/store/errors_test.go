package store

import (
	"strings"
	"testing"
)

// marker is text a caller sends; no error may carry it back.
const marker = "leakme"

func TestErrorsNeverRepeatTheirInput(t *testing.T) {
	_, v, _ := newStore(t)
	item := putKey(t, v, "LEAKME_KEY", "value")
	if _, err := v.PutSet(Set{Name: marker}); err != nil {
		t.Fatal(err)
	}
	bad := func(b Binding) *[]Binding { return &[]Binding{b} }
	bearer := &Attach{Type: AttachBearer}
	checks := map[string]func() error{
		"CheckName":      func() error { return CheckName(marker + "_name") },
		"CheckSetName":   func() error { return CheckSetName("Leakme Set") },
		"ParseEnv name":  func() error { _, err := ParseEnv("AB=1\n" + marker + "=2"); return err },
		"ParseEnv twice": func() error { _, err := ParseEnv("LEAKME_A=1\nLEAKME_A=2"); return err },
		"ParseEnv quote": func() error { _, err := ParseEnv(`LEAKME_A="` + marker); return err },
		"ParseEnv tail":  func() error { _, err := ParseEnv(`LEAKME_A="x" ` + marker); return err },
		"ParseEnv line":  func() error { _, err := ParseEnv(marker); return err },
		"kind":           func() error { _, err := v.Put(ItemInput{Kind: marker}); return err },
		"provider": func() error {
			_, err := v.Put(ItemInput{Kind: KindKey, Name: new("OTHER_KEY"), Provider: new("Leakme Provider"), Value: []byte("v")})
			return err
		},
		"duplicate key": func() error {
			_, err := v.Put(ItemInput{Kind: KindKey, Name: new("LEAKME_KEY"), Value: []byte("v")})
			return err
		},
		"missing set": func() error {
			_, err := v.Put(ItemInput{Kind: KindVariable, Name: new("SOME_VAR"), Set: new(marker + "-set"), Value: []byte("v")})
			return err
		},
		"duplicate set": func() error { _, err := v.PutSet(Set{Name: marker}); return err },
		"binding kind": func() error {
			_, err := v.Put(ItemInput{ID: item.ID, Kind: KindKey, Bindings: bad(Binding{Kind: marker, Mode: ModeAsk})})
			return err
		},
		"host": func() error {
			_, err := v.Put(ItemInput{ID: item.ID, Kind: KindKey, Bindings: bad(Binding{Kind: BindHost, Host: marker + " host", Mode: ModeAsk, Attach: bearer})})
			return err
		},
		"method": func() error {
			_, err := v.Put(ItemInput{ID: item.ID, Kind: KindKey, Bindings: bad(Binding{Kind: BindHost, Host: "a.example.com", Methods: []string{marker}, Mode: ModeAsk, Attach: bearer})})
			return err
		},
		"attach type": func() error {
			_, err := v.Put(ItemInput{ID: item.ID, Kind: KindKey, Bindings: bad(Binding{Kind: BindHost, Host: "a.example.com", Mode: ModeAsk, Attach: &Attach{Type: marker}})})
			return err
		},
		"header name": func() error {
			_, err := v.Put(ItemInput{ID: item.ID, Kind: KindKey, Bindings: bad(Binding{Kind: BindHost, Host: "a.example.com", Mode: ModeAsk, Attach: &Attach{Type: AttachHeader, Name: marker + " x"}})})
			return err
		},
		"owned header": func() error {
			_, err := v.Put(ItemInput{ID: item.ID, Kind: KindKey, Bindings: bad(Binding{Kind: BindHost, Host: "a.example.com", Mode: ModeAsk, Attach: &Attach{Type: AttachHeader, Name: "Proxy-Leakme"}})})
			return err
		},
		"query name": func() error {
			_, err := v.Put(ItemInput{ID: item.ID, Kind: KindKey, Bindings: bad(Binding{Kind: BindHost, Host: "a.example.com", Mode: ModeAsk, Attach: &Attach{Type: AttachQuery, Name: marker + " q"}})})
			return err
		},
		"program": func() error {
			_, err := v.Put(ItemInput{ID: item.ID, Kind: KindKey, Bindings: bad(Binding{Kind: BindProgram, Program: "/nonexistent/" + marker, Mode: ModeAsk})})
			return err
		},
		"secret": func() error { _, err := v.Secret("LEAKME_NONE"); return err },
		"login":  func() error { _, err := v.Login(marker); return err },
		"reveal": func() error { _, err := v.Reveal(item.ID, marker); return err },
		"import": func() error {
			_, err := v.ImportEnv("", []Pair{{Name: marker, Value: []byte("v"), Line: 3}}, false)
			return err
		},
	}
	for name, check := range checks {
		err := check()
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		if strings.Contains(strings.ToLower(err.Error()), marker) {
			t.Errorf("%s repeats its input: %q", name, err)
		}
	}
}
