package fill

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Seed is a time-based one-time code secret with its parameters (RFC 6238).
type Seed struct {
	Key []byte
	// Algorithm is SHA1, SHA256 or SHA512.
	Algorithm string
	// Digits is 6 to 8.
	Digits int
	// Period is the step in seconds.
	Period  int
	Issuer  string
	Account string
}

const (
	minKeyBytes = 10
	maxKeyBytes = 256
	maxPeriod   = 3600
)

// ParseSeed reads a bare base32 secret (spaces and missing padding allowed)
// or an otpauth://totp/ URI. A bare secret uses SHA1, six digits and thirty
// seconds, as authenticator apps do.
func ParseSeed(s string) (Seed, error) {
	s = strings.TrimSpace(s)
	seed := Seed{Algorithm: "SHA1", Digits: 6, Period: 30}
	if !strings.HasPrefix(strings.ToLower(s), "otpauth:") {
		key, err := decodeKey(s)
		if err != nil {
			return Seed{}, err
		}
		seed.Key = key
		return seed, nil
	}

	u, err := url.Parse(s)
	if err != nil || !strings.EqualFold(u.Scheme, "otpauth") {
		return Seed{}, errors.New("The one-time code link is not a valid otpauth address.")
	}
	if !strings.EqualFold(u.Host, "totp") {
		return Seed{}, errors.New("Only time-based (totp) one-time codes are supported.")
	}
	label := strings.TrimPrefix(u.Path, "/")
	if issuer, account, ok := strings.Cut(label, ":"); ok {
		seed.Issuer, seed.Account = strings.TrimSpace(issuer), strings.TrimSpace(account)
	} else {
		seed.Account = strings.TrimSpace(label)
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return Seed{}, errors.New("The one-time code link has a malformed query.")
	}
	for name, values := range query {
		if len(values) > 1 {
			return Seed{}, fmt.Errorf("The one-time code link gives %s more than once.", name)
		}
	}
	if seed.Key, err = decodeKey(query.Get("secret")); err != nil {
		return Seed{}, err
	}
	if issuer := query.Get("issuer"); issuer != "" {
		seed.Issuer = issuer
	}
	if algorithm := query.Get("algorithm"); algorithm != "" {
		seed.Algorithm = strings.ToUpper(algorithm)
	}
	if digits := query.Get("digits"); digits != "" {
		if seed.Digits, err = strconv.Atoi(digits); err != nil {
			return Seed{}, errors.New("The one-time code link has a digit count that is not a number.")
		}
	}
	if period := query.Get("period"); period != "" {
		if seed.Period, err = strconv.Atoi(period); err != nil {
			return Seed{}, errors.New("The one-time code link has a period that is not a number.")
		}
	}
	if err := seed.check(); err != nil {
		return Seed{}, err
	}
	return seed, nil
}

func decodeKey(text string) ([]byte, error) {
	text = strings.ToUpper(strings.Join(strings.Fields(text), ""))
	text = strings.TrimRight(text, "=")
	if text == "" {
		return nil, errors.New("The one-time code secret is empty.")
	}
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(text)
	if err != nil {
		return nil, errors.New("The one-time code secret is not valid base32.")
	}
	if len(key) < minKeyBytes || len(key) > maxKeyBytes {
		return nil, fmt.Errorf("The one-time code secret is %d bytes; it must be %d to %d.", len(key), minKeyBytes, maxKeyBytes)
	}
	return key, nil
}

func (s Seed) check() error {
	if _, err := s.hash(); err != nil {
		return err
	}
	if s.Digits < 6 || s.Digits > 8 {
		return fmt.Errorf("A one-time code has 6 to 8 digits, not %d.", s.Digits)
	}
	if s.Period < 1 || s.Period > maxPeriod {
		return fmt.Errorf("A one-time code period is 1 to %d seconds, not %d.", maxPeriod, s.Period)
	}
	if len(s.Key) == 0 {
		return errors.New("The one-time code secret is empty.")
	}
	return nil
}

func (s Seed) hash() (func() hash.Hash, error) {
	switch s.Algorithm {
	case "SHA1":
		return sha1.New, nil
	case "SHA256":
		return sha256.New, nil
	case "SHA512":
		return sha512.New, nil
	}
	return nil, fmt.Errorf("The one-time code algorithm %q is not SHA1, SHA256 or SHA512.", s.Algorithm)
}

// Code is the one-time code for the time step containing at.
func Code(seed Seed, at time.Time) (string, error) {
	if err := seed.check(); err != nil {
		return "", err
	}
	unix := at.Unix()
	if unix < 0 {
		return "", errors.New("A one-time code cannot be made for a time before 1970.")
	}
	newHash, _ := seed.hash()
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(unix)/uint64(seed.Period))
	mac := hmac.New(newHash, seed.Key)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	modulus := uint32(1)
	for range seed.Digits {
		modulus *= 10
	}
	return fmt.Sprintf("%0*d", seed.Digits, value%modulus), nil
}
