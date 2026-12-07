// Command crx3 packs an unpacked Chromium extension into a signed CRX3 file,
// and checks one. Standard library only, so the release machine needs nothing
// but Go. The extension id is derived from the signing key, so the key that
// signs must be the one whose public half is the manifest's "key".
//
//	crx3 -key ryoku-browser-crx.pem -dir dist/chromium -out ryoku.crx
//	crx3 -verify ryoku.crx          prints the extension id
//	crx3 -key ryoku-browser-crx.pem -id
package main

import (
	"archive/zip"
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const signedDataPrefix = "CRX3 SignedData\x00"

func main() {
	keyPath := flag.String("key", "", "PEM RSA private key")
	dir := flag.String("dir", "", "unpacked extension directory")
	out := flag.String("out", "", "CRX file to write")
	verify := flag.String("verify", "", "CRX file to check; prints its extension id")
	printID := flag.Bool("id", false, "print the extension id of -key")
	flag.Parse()
	if err := run(*keyPath, *dir, *out, *verify, *printID); err != nil {
		fmt.Fprintln(os.Stderr, "crx3:", err)
		os.Exit(1)
	}
}

func run(keyPath, dir, out, verify string, printID bool) error {
	if verify != "" {
		b, err := os.ReadFile(verify)
		if err != nil {
			return err
		}
		id, _, err := Verify(b)
		if err != nil {
			return err
		}
		fmt.Println(id)
		return nil
	}
	if keyPath == "" {
		return errors.New("-key is required")
	}
	key, err := LoadKey(keyPath)
	if err != nil {
		return err
	}
	if printID {
		pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
		if err != nil {
			return err
		}
		fmt.Println(ID(pub))
		return nil
	}
	if dir == "" || out == "" {
		return errors.New("-dir and -out are required")
	}
	archive, err := ZipDir(dir)
	if err != nil {
		return err
	}
	crx, err := Pack(key, archive)
	if err != nil {
		return err
	}
	tmp := out + ".tmp"
	if err := os.WriteFile(tmp, crx, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, out)
}

// LoadKey reads a PKCS#8 or PKCS#1 RSA private key.
func LoadKey(path string) (*rsa.PrivateKey, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return nil, errors.New("no PEM block in " + path)
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("not an RSA key")
	}
	return rk, nil
}

// ID is Chromium's extension id for a DER SubjectPublicKeyInfo: the first
// 16 bytes of its SHA-256, each nibble written as a letter a..p.
func ID(pub []byte) string {
	sum := sha256.Sum256(pub)
	out := make([]byte, 32)
	for i, b := range sum[:16] {
		out[2*i] = 'a' + b>>4
		out[2*i+1] = 'a' + b&0xf
	}
	return string(out)
}

// ZipDir zips a directory with sorted names and a fixed time, so the same
// tree always gives the same bytes.
func ZipDir(dir string) ([]byte, error) {
	var names []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			names = append(names, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	when := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, name := range names {
		body, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			return nil, err
		}
		f, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: when})
		if err != nil {
			return nil, err
		}
		if _, err := f.Write(body); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Pack signs a zip archive into a CRX3 file.
func Pack(key *rsa.PrivateKey, archive []byte) ([]byte, error) {
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(pub)
	signedData := field(1, sum[:16]) // SignedData.crx_id
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest(signedData, archive))
	if err != nil {
		return nil, err
	}
	proof := append(field(1, pub), field(2, sig)...) // AsymmetricKeyProof
	header := append(field(2, proof), field(10000, signedData)...)
	var buf bytes.Buffer
	buf.WriteString("Cr24")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(3))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(len(header)))
	buf.Write(header)
	buf.Write(archive)
	return buf.Bytes(), nil
}

func digest(signedData, archive []byte) []byte {
	h := sha256.New()
	h.Write([]byte(signedDataPrefix))
	var n [4]byte
	binary.LittleEndian.PutUint32(n[:], uint32(len(signedData)))
	h.Write(n[:])
	h.Write(signedData)
	h.Write(archive)
	return h.Sum(nil)
}

// Verify checks a CRX3: a SHA-256 RSA proof whose key matches the declared
// id must sign the archive. It returns the id and the archive.
func Verify(crx []byte) (string, []byte, error) {
	if len(crx) < 12 || string(crx[:4]) != "Cr24" || binary.LittleEndian.Uint32(crx[4:8]) != 3 {
		return "", nil, errors.New("not a CRX3 file")
	}
	n := int(binary.LittleEndian.Uint32(crx[8:12]))
	if 12+n > len(crx) {
		return "", nil, errors.New("truncated header")
	}
	header, archive := crx[12:12+n], crx[12+n:]
	fields, err := parse(header)
	if err != nil {
		return "", nil, err
	}
	var signedData []byte
	var proofs [][]byte
	for _, f := range fields {
		switch f.num {
		case 2:
			proofs = append(proofs, f.val)
		case 10000:
			signedData = f.val
		}
	}
	sd, err := parse(signedData)
	if err != nil {
		return "", nil, err
	}
	var crxID []byte
	for _, f := range sd {
		if f.num == 1 {
			crxID = f.val
		}
	}
	if len(crxID) != 16 {
		return "", nil, errors.New("no crx id")
	}
	d := digest(signedData, archive)
	for _, p := range proofs {
		pf, err := parse(p)
		if err != nil {
			continue
		}
		var pub, sig []byte
		for _, f := range pf {
			switch f.num {
			case 1:
				pub = f.val
			case 2:
				sig = f.val
			}
		}
		sum := sha256.Sum256(pub)
		if !bytes.Equal(sum[:16], crxID) {
			continue
		}
		k, err := x509.ParsePKIXPublicKey(pub)
		if err != nil {
			continue
		}
		rk, ok := k.(*rsa.PublicKey)
		if !ok {
			continue
		}
		if rsa.VerifyPKCS1v15(rk, crypto.SHA256, d, sig) == nil {
			return ID(pub), archive, nil
		}
	}
	return "", nil, errors.New("no valid signature by the key that names the id")
}

// field encodes one length-delimited protobuf field.
func field(num uint64, val []byte) []byte {
	b := binary.AppendUvarint(nil, num<<3|2)
	b = binary.AppendUvarint(b, uint64(len(val)))
	return append(b, val...)
}

type pbField struct {
	num uint64
	val []byte
}

// parse reads length-delimited fields; other wire types are refused, as a
// CRX header holds none.
func parse(b []byte) ([]pbField, error) {
	var out []pbField
	for len(b) > 0 {
		tag, n := binary.Uvarint(b)
		if n <= 0 || tag&7 != 2 {
			return nil, errors.New("bad protobuf field")
		}
		b = b[n:]
		l, n := binary.Uvarint(b)
		if n <= 0 || uint64(len(b)-n) < l {
			return nil, errors.New("bad protobuf length")
		}
		out = append(out, pbField{tag >> 3, b[n : n+int(l)]})
		b = b[n+int(l):]
	}
	return out, nil
}
