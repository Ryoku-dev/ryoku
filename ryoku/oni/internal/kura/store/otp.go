package store

import (
	"encoding/base32"
	"net/url"
	"strconv"
	"strings"
)

// One-time code algorithms a login seed may use (RFC 6238).
const (
	OTPSHA1   = "SHA1"
	OTPSHA256 = "SHA256"
	OTPSHA512 = "SHA512"
)

const (
	minSeed       = 10
	maxSeed       = 128
	defaultDigits = 6
	defaultPeriod = 30
	minPeriod     = 10
	maxPeriod     = 300
)

// OTP is how a login's one-time codes are made. The seed itself is a value
// and is not part of it.
type OTP struct {
	Algorithm string `json:"algorithm"`
	Digits    int    `json:"digits"`
	Period    int    `json:"period"`
}

// OTPInput sets a login's one-time code seed: a base32 seed, or an otpauth
// link whose parameters take precedence over the fields here. Zero fields
// mean SHA1, 6 digits and 30 seconds. An empty seed removes the seed.
type OTPInput struct {
	Seed      string
	Algorithm string
	Digits    int
	Period    int
}

// parseSeed reads a seed and its parameters. Its errors never quote the
// seed.
func parseSeed(in OTPInput) ([]byte, OTP, error) {
	params := OTP{Algorithm: strings.ToUpper(strings.ReplaceAll(in.Algorithm, "-", "")), Digits: in.Digits, Period: in.Period}
	text := strings.TrimSpace(in.Seed)
	if strings.HasPrefix(strings.ToLower(text), "otpauth:") {
		var err error
		if text, err = readOTPAuth(text, &params); err != nil {
			return nil, OTP{}, err
		}
	}
	if params.Algorithm == "" {
		params.Algorithm = OTPSHA1
	}
	if params.Digits == 0 {
		params.Digits = defaultDigits
	}
	if params.Period == 0 {
		params.Period = defaultPeriod
	}
	if err := params.check(); err != nil {
		return nil, OTP{}, err
	}
	seed, err := decodeBase32Seed(text)
	if err != nil {
		return nil, OTP{}, err
	}
	return seed, params, nil
}

func (p OTP) check() error {
	switch p.Algorithm {
	case OTPSHA1, OTPSHA256, OTPSHA512:
	default:
		return invalid("A one-time code must use SHA1, SHA256 or SHA512.")
	}
	if p.Digits < 6 || p.Digits > 8 {
		return invalid("A one-time code must have 6 to 8 digits.")
	}
	if p.Period < minPeriod || p.Period > maxPeriod {
		return invalid("A one-time code must last %d to %d seconds.", minPeriod, maxPeriod)
	}
	return nil
}

// readOTPAuth reads an otpauth://totp/ link, sets the parameters it states
// and returns its base32 secret.
func readOTPAuth(link string, params *OTP) (string, error) {
	u, err := url.Parse(link)
	if err != nil || !strings.EqualFold(u.Scheme, "otpauth") {
		return "", invalid("The one-time code link cannot be read.")
	}
	if !strings.EqualFold(u.Host, "totp") {
		return "", invalid("Only time-based one-time codes (otpauth://totp/) are supported.")
	}
	query := u.Query()
	secret := query.Get("secret")
	if secret == "" {
		return "", invalid("The one-time code link has no secret.")
	}
	if alg := query.Get("algorithm"); alg != "" {
		params.Algorithm = strings.ToUpper(strings.ReplaceAll(alg, "-", ""))
	}
	for key, target := range map[string]*int{"digits": &params.Digits, "period": &params.Period} {
		raw := query.Get(key)
		if raw == "" {
			continue
		}
		n, err := strconv.Atoi(raw)
		if err != nil {
			return "", invalid("The one-time code link's %s is not a number.", key)
		}
		*target = n
	}
	return secret, nil
}

func decodeBase32Seed(text string) ([]byte, error) {
	clean := strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' || r == '=' || r == '\t' {
			return -1
		}
		return r
	}, strings.ToUpper(text))
	seed, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(clean)
	if err != nil {
		return nil, invalid("The one-time code seed is not base32 text.")
	}
	if len(seed) < minSeed || len(seed) > maxSeed {
		clear(seed)
		return nil, invalid("The one-time code seed must be %d to %d bytes long.", minSeed, maxSeed)
	}
	return seed, nil
}

func encodeBase32Seed(seed []byte) []byte {
	encoding := base32.StdEncoding.WithPadding(base32.NoPadding)
	out := make([]byte, encoding.EncodedLen(len(seed)))
	encoding.Encode(out, seed)
	return out
}
