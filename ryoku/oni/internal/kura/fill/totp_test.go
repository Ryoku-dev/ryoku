package fill

import (
	"encoding/base32"
	"strings"
	"testing"
	"time"
)

// RFC 6238 appendix B.
func TestCodeMatchesRFC6238Vectors(t *testing.T) {
	keys := map[string]string{
		"SHA1":   "12345678901234567890",
		"SHA256": "12345678901234567890123456789012",
		"SHA512": "1234567890123456789012345678901234567890123456789012345678901234",
	}
	vectors := []struct {
		at   int64
		want map[string]string
	}{
		{59, map[string]string{"SHA1": "94287082", "SHA256": "46119246", "SHA512": "90693936"}},
		{1111111109, map[string]string{"SHA1": "07081804", "SHA256": "68084774", "SHA512": "25091201"}},
		{1111111111, map[string]string{"SHA1": "14050471", "SHA256": "67062674", "SHA512": "99943326"}},
		{1234567890, map[string]string{"SHA1": "89005924", "SHA256": "91819424", "SHA512": "93441116"}},
		{2000000000, map[string]string{"SHA1": "69279037", "SHA256": "90698825", "SHA512": "38618901"}},
		{20000000000, map[string]string{"SHA1": "65353130", "SHA256": "77737706", "SHA512": "47863826"}},
	}
	for _, v := range vectors {
		for algorithm, want := range v.want {
			for _, digits := range []int{8, 6} {
				seed := Seed{Key: []byte(keys[algorithm]), Algorithm: algorithm, Digits: digits, Period: 30}
				got, err := Code(seed, time.Unix(v.at, 0))
				if err != nil {
					t.Fatal(err)
				}
				if expect := want[8-digits:]; got != expect {
					t.Errorf("%s %d digits at %d = %s, want %s", algorithm, digits, v.at, got, expect)
				}
			}
		}
	}
}

func TestCodeUsesPeriodAndRefusesBadSeeds(t *testing.T) {
	seed := Seed{Key: []byte("12345678901234567890"), Algorithm: "SHA1", Digits: 8, Period: 60}
	// With a 60 second step, t=118 falls in the step that t=59 falls in at 30 s.
	got, err := Code(seed, time.Unix(118, 0))
	if err != nil || got != "94287082" {
		t.Fatalf("Code = %q, %v", got, err)
	}
	for _, bad := range []Seed{
		{Key: seed.Key, Algorithm: "MD5", Digits: 6, Period: 30},
		{Key: seed.Key, Algorithm: "SHA1", Digits: 5, Period: 30},
		{Key: seed.Key, Algorithm: "SHA1", Digits: 9, Period: 30},
		{Key: seed.Key, Algorithm: "SHA1", Digits: 6, Period: 0},
		{Algorithm: "SHA1", Digits: 6, Period: 30},
	} {
		if _, err := Code(bad, time.Unix(59, 0)); err == nil {
			t.Errorf("Code accepted %+v", bad)
		}
	}
	if _, err := Code(seed, time.Unix(-1, 0)); err == nil {
		t.Error("Code accepted a time before 1970")
	}
}

func TestParseSeedReadsOtpauthAndBareSecrets(t *testing.T) {
	secret := base32.StdEncoding.EncodeToString([]byte("12345678901234567890123456789012"))
	uri := "otpauth://totp/Example%20Co:alice@example.com?secret=" + strings.TrimRight(secret, "=") +
		"&issuer=Example%20Corp&algorithm=sha256&digits=8&period=60&image=https%3A%2F%2Fx"
	seed, err := ParseSeed(uri)
	if err != nil {
		t.Fatal(err)
	}
	if string(seed.Key) != "12345678901234567890123456789012" || seed.Algorithm != "SHA256" || seed.Digits != 8 ||
		seed.Period != 60 || seed.Issuer != "Example Corp" || seed.Account != "alice@example.com" {
		t.Fatalf("seed = %+v", seed)
	}
	if code, err := Code(seed, time.Unix(118, 0)); err != nil || code != "46119246" {
		t.Fatalf("code = %q, %v", code, err)
	}

	seed, err = ParseSeed("otpauth://totp/Solo:bob?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ")
	if err != nil || seed.Issuer != "Solo" || seed.Account != "bob" || seed.Algorithm != "SHA1" || seed.Digits != 6 || seed.Period != 30 {
		t.Fatalf("label issuer seed = %+v, %v", seed, err)
	}

	seed, err = ParseSeed("  gezd gnbv gy3t qojq gezd gnbv gy3t qojq  ")
	if err != nil || string(seed.Key) != "12345678901234567890" || seed.Algorithm != "SHA1" || seed.Digits != 6 || seed.Period != 30 {
		t.Fatalf("bare seed = %+v, %v", seed, err)
	}
}

func TestParseSeedRefusesMalformed(t *testing.T) {
	good := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	for _, bad := range []string{
		"",
		"not base32 at all!",
		"GEZDGNBV", // five bytes
		"otpauth://hotp/x?secret=" + good + "&counter=1",
		"otpauth://totp/x",
		"otpauth://totp/x?secret=",
		"otpauth://totp/x?secret=" + good + "&algorithm=MD5",
		"otpauth://totp/x?secret=" + good + "&digits=5",
		"otpauth://totp/x?secret=" + good + "&digits=9",
		"otpauth://totp/x?secret=" + good + "&digits=six",
		"otpauth://totp/x?secret=" + good + "&period=0",
		"otpauth://totp/x?secret=" + good + "&period=-30",
		"otpauth://totp/x?secret=" + good + "&secret=" + good,
		"otpauth://totp/x?secret=" + good + "&period=%zz",
	} {
		if seed, err := ParseSeed(bad); err == nil {
			t.Errorf("ParseSeed(%q) = %+v", bad, seed)
		}
	}
}
