package store

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"io"
	"slices"

	"golang.org/x/crypto/chacha20poly1305"
)

// body is what the seal protects. Stored values are kept out of the JSON:
// they sit in a byte area after it, so the encoder's pooled buffers, which
// nobody can wipe, never hold one.
type body struct {
	Items    []*record `json:"items"`
	Sets     []Set     `json:"sets"`
	Grants   []Grant   `json:"grants"`
	Options  Options   `json:"options"`
	Events   []Event   `json:"events"`
	EventSeq uint64    `json:"eventSeq"`
}

// record is one item: its listing and where each of its values lies in the
// value area.
type record struct {
	Item   Item            `json:"item"`
	Fields map[string]span `json:"fields"`
	values map[string][]byte
}

type span struct {
	At  int `json:"at"`
	Len int `json:"len"`
}

func newBody() *body {
	return &body{Items: []*record{}, Sets: []Set{}, Grants: []Grant{}, Events: []Event{}, Options: defaultOptions()}
}

// clone copies the body so a change can be built on the copy and dropped if
// writing it fails. Value bytes are shared, never changed in place.
func (b *body) clone() *body {
	next := *b
	next.Items = make([]*record, len(b.Items))
	for i, r := range b.Items {
		copied := *r
		copied.Item = cloneItem(r.Item)
		copied.values = make(map[string][]byte, len(r.values))
		for field, value := range r.values {
			copied.values[field] = value
		}
		next.Items[i] = &copied
	}
	next.Sets = slices.Clone(b.Sets)
	next.Grants = slices.Clone(b.Grants)
	next.Events = slices.Clone(b.Events)
	return &next
}

// held lists every value slice by its first byte, so a change can wipe the
// values it replaced without touching the ones it kept.
func (b *body) held() map[*byte]bool {
	held := map[*byte]bool{}
	for _, r := range b.Items {
		for _, value := range r.values {
			if len(value) > 0 {
				held[&value[0]] = true
			}
		}
	}
	return held
}

// wipeExcept zeroes every value of b that keep does not also hold.
func (b *body) wipeExcept(keep map[*byte]bool) {
	for _, r := range b.Items {
		for _, value := range r.values {
			if len(value) > 0 && !keep[&value[0]] {
				clear(value)
			}
		}
	}
}

// encode lays out the plaintext: JSON length, JSON, value area. The caller
// wipes the result.
func (b *body) encode() ([]byte, error) {
	total := 0
	for _, r := range b.Items {
		for _, value := range r.values {
			total += len(value)
		}
	}
	at := 0
	for _, r := range b.Items {
		r.Fields = make(map[string]span, len(r.values))
		for _, field := range sortedFields(r.values) {
			r.Fields[field] = span{At: at, Len: len(r.values[field])}
			at += len(r.values[field])
		}
	}
	meta, err := json.Marshal(b)
	if err != nil {
		return nil, err
	}
	plain := make([]byte, 4+len(meta)+total)
	binary.BigEndian.PutUint32(plain, uint32(len(meta)))
	copy(plain[4:], meta)
	area := plain[4+len(meta):]
	for _, r := range b.Items {
		for field, s := range r.Fields {
			copy(area[s.At:], r.values[field])
		}
	}
	return plain, nil
}

func sortedFields(values map[string][]byte) []string {
	fields := make([]string, 0, len(values))
	for field := range values {
		fields = append(fields, field)
	}
	slices.Sort(fields)
	return fields
}

// valueAreaSize is how many bytes of a plaintext encode made are values. A
// malformed plaintext counts whole; decodeBody refuses it anyway.
func valueAreaSize(plain []byte) int {
	if len(plain) < 4 {
		return len(plain)
	}
	if size := int(binary.BigEndian.Uint32(plain)); size <= len(plain)-4 {
		return len(plain) - 4 - size
	}
	return len(plain)
}

// decodeBody reads a plaintext encode made. Each value is copied out with
// place, into the vault's arena, so the caller can wipe the plaintext. The
// values together never take more than the value area, which is what the
// caller sized the arena by.
func decodeBody(plain []byte, place func([]byte) []byte) (*body, error) {
	if len(plain) < 4 {
		return nil, ErrDamaged
	}
	size := int(binary.BigEndian.Uint32(plain))
	if size > len(plain)-4 {
		return nil, ErrDamaged
	}
	area := plain[4+size:]
	b := body{Options: defaultOptions()}
	decoder := json.NewDecoder(bytes.NewReader(plain[4 : 4+size]))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&b); err != nil {
		return nil, ErrDamaged
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, ErrDamaged
	}
	total := 0
	for _, r := range b.Items {
		if r == nil || !fieldsFit(r.Item.Kind, r.Fields) {
			return nil, ErrDamaged
		}
		for _, s := range r.Fields {
			if s.At < 0 || s.Len < 0 || s.At > len(area) || s.Len > len(area)-s.At {
				return nil, ErrDamaged
			}
			total += s.Len
		}
	}
	if total > len(area) {
		return nil, ErrDamaged
	}
	for _, r := range b.Items {
		r.values = make(map[string][]byte, len(r.Fields))
		for field, s := range r.Fields {
			r.values[field] = place(area[s.At : s.At+s.Len])
		}
		r.Fields = nil
	}
	if b.Items == nil {
		b.Items = []*record{}
	}
	if b.Sets == nil {
		b.Sets = []Set{}
	}
	if b.Grants == nil {
		b.Grants = []Grant{}
	}
	if b.Events == nil {
		b.Events = []Event{}
	}
	return &b, nil
}

// fieldsFit reports whether a record holds only the fields its kind has.
func fieldsFit(kind Kind, fields map[string]span) bool {
	for field := range fields {
		if !slices.Contains(kindFields[kind], field) {
			return false
		}
	}
	return len(kindFields[kind]) > 0
}

// sealBody encrypts the plaintext under the data key with the file's prefix
// as associated data. The nonce leads the result.
func sealBody(dataKey, plain, prefix []byte) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(dataKey)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, chacha20poly1305.NonceSizeX, sealedOverhead+len(plain))
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, plain, prefix), nil
}

func openBody(dataKey []byte, img *image) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(dataKey)
	if err != nil {
		return nil, ErrDamaged
	}
	nonce := img.body[:chacha20poly1305.NonceSizeX]
	plain, err := aead.Open(nil, nonce, img.body[chacha20poly1305.NonceSizeX:], img.prefix)
	if err != nil {
		return nil, ErrDamaged
	}
	return plain, nil
}
