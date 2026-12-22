package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// A .ryocard v2 file: header (magic, version, nonce, key commitment) then AES-256-GCM over the zip
// and the author's signature. The key lives only in the QR text, so the file alone reads as noise.
const (
	cardfileDomain  = "ryoku-card-file-v2"
	cardfileMagic   = "RYOCARD2"
	cardfileVersion = 2
	cardfileHeader  = len(cardfileMagic) + 1 + 12 + 32
)

var cardfileMaxSealed int64 = 256 << 20

// cardCheck is one row of the report the receiver sees: state is pass, warn or fail.
type cardCheck struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	State  string `json:"state"`
	Detail string `json:"detail"`
}

func cardfileKeys(key, nonce []byte) (enc, commit []byte, err error) {
	enc, err = hkdf.Key(sha256.New, key, nil, "ryocard-enc", 32)
	if err != nil {
		return nil, nil, err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("ryocard-commit"))
	mac.Write(nonce)
	return enc, mac.Sum(nil), nil
}

// cardfileSealRaw seals plaintext under key and nonce. Callers use a fresh random key and nonce for every file.
func cardfileSealRaw(plain, key, nonce []byte) []byte {
	enc, commit, e := cardfileKeys(key, nonce)
	if e != nil {
		panic(e)
	}
	header := append(append(append([]byte(cardfileMagic), cardfileVersion), nonce...), commit...)
	block, _ := aes.NewCipher(enc)
	gcm, _ := cipher.NewGCM(block)
	return gcm.Seal(bytes.Clone(header), nonce, plain, header)
}

func cardfileQR(key, sealed, pub []byte) string {
	sum := sha256.Sum256(sealed)
	enc := base64.RawURLEncoding.EncodeToString
	return "ryocard:2:" + enc(key) + ":" + enc(sum[:]) + ":" + enc(pub)
}

// cardfileSeal signs the zip with the device key and seals it. It returns the file and the QR text.
func cardfileSeal(zipb, seed []byte) (sealed []byte, qr string, err error) {
	if len(seed) != ed25519.SeedSize {
		return nil, "", errors.New("invalid device key")
	}
	key, nonce := make([]byte, 32), make([]byte, 12)
	if _, err = rand.Read(key); err != nil {
		return nil, "", err
	}
	if _, err = rand.Read(nonce); err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(zipb)
	plain := append(bytes.Clone(zipb), signDomain(seed, cardfileDomain, sum[:])...)
	sealed = cardfileSealRaw(plain, key, nonce)
	return sealed, cardfileQR(key, sealed, badgeDevicePublic(seed)), nil
}

func cardfileParseQR(text string) (key, hash, pub []byte, err error) {
	text = strings.TrimSpace(text)
	parts := strings.Split(text, ":")
	if len(text) > 400 || len(parts) != 5 || parts[0] != "ryocard" {
		return nil, nil, nil, errors.New("not a ryocard QR text")
	}
	if parts[1] != "2" {
		return nil, nil, nil, fmt.Errorf("QR text is version %q, this Ryoku reads version 2", parts[1])
	}
	var out [3][]byte
	for i := range out {
		out[i], err = base64.RawURLEncoding.Strict().DecodeString(parts[2+i])
		if err != nil || len(out[i]) != 32 {
			return nil, nil, nil, errors.New("QR text has a damaged key field")
		}
	}
	return out[0], out[1], out[2], nil
}

// cardfileOpenStages checks the QR, the header, the file hash, the key commitment, the AEAD and the
// signature in that order. It stops at the first failure and returns the zip and author key only on success.
func cardfileOpenStages(sealed []byte, qrText string) (rows []cardCheck, zipb, author []byte) {
	row := func(id, title, state, detail string) { rows = append(rows, cardCheck{id, title, state, detail}) }
	fail := func(id, title, detail string) ([]cardCheck, []byte, []byte) {
		row(id, title, "fail", detail)
		return rows, nil, nil
	}
	if int64(len(sealed)) > cardfileMaxSealed {
		return fail("limits", "File size", fmt.Sprintf("The file is larger than the %d MiB limit.", cardfileMaxSealed>>20))
	}
	key, wantHash, pub, e := cardfileParseQR(qrText)
	if e != nil {
		return fail("qr", "QR text", e.Error())
	}
	row("qr", "QR text", "pass", "The QR text is well formed.")
	if len(sealed) < cardfileHeader+16 || string(sealed[:8]) != cardfileMagic || sealed[8] != cardfileVersion {
		return fail("header", "File header", "This is not a Ryoku card file of this version.")
	}
	row("header", "File header", "pass", "Ryoku card file, version 2.")
	sum := sha256.Sum256(sealed)
	if subtle.ConstantTimeCompare(sum[:], wantHash) != 1 {
		return fail("hash", "File matches the QR", "The file is not the one this QR text was made for.")
	}
	row("hash", "File matches the QR", "pass", "The file's fingerprint equals the one in the QR text.")
	header, nonce := sealed[:cardfileHeader], sealed[9:21]
	enc, commit, e := cardfileKeys(key, nonce)
	if e != nil || !hmac.Equal(commit, sealed[21:cardfileHeader]) {
		return fail("commit", "Key matches the file", "The key in the QR text is not the key this file was sealed with.")
	}
	row("commit", "Key matches the file", "pass", "The key is bound to this file.")
	block, _ := aes.NewCipher(enc)
	gcm, _ := cipher.NewGCM(block)
	plain, e := gcm.Open(nil, nonce, sealed[cardfileHeader:], header)
	if e != nil || len(plain) < ed25519.SignatureSize {
		return fail("decrypt", "File opens", "The file was changed or damaged and cannot be opened.")
	}
	row("decrypt", "File opens", "pass", "The file opened and was not changed.")
	zipb, sig := plain[:len(plain)-ed25519.SignatureSize], plain[len(plain)-ed25519.SignatureSize:]
	zsum := sha256.Sum256(zipb)
	if !verifyDomain(pub, cardfileDomain, zsum[:], sig) {
		return fail("signature", "Author signature", "The signature does not match the author key in the QR text.")
	}
	row("signature", "Author signature", "pass", "The card was signed by the author key in the QR text.")
	return rows, zipb, pub
}

// cardfileOpenPayload returns the zip and the author key, or the first failure.
func cardfileOpenPayload(sealed []byte, qrText string) (zipb, author []byte, err error) {
	rows, zipb, author := cardfileOpenStages(sealed, qrText)
	if zipb == nil {
		return nil, nil, errors.New(rows[len(rows)-1].Detail)
	}
	return zipb, author, nil
}
