package main

// The inspector reads an upload with its own ZIP parser and cross-checks every
// local file header against the archive's file list (policy.py archive,
// zip_layout, zip_extra). archive/zip reads only the file list, so an archive it
// accepts can still hide bytes, disagree between its two views, or carry extra
// fields the inspector refuses. This walks the exact upload bytes both ways.

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"hash/crc32"
	"io"
	"regexp"
	"sort"
)

var submissionNamePattern = regexp.MustCompile(`^(?:design\.json|[a-z0-9][a-z0-9_-]{0,31}\.(?:png|jpg|jpeg|webp|gif))$`)

type submissionEntry struct {
	name              []byte
	flags, method     uint16
	crc, csize, usize uint32
	extra, comment    []byte
	external, offset  uint32
	dataStart         int64
}

// submissionClamp slices like Python does: out-of-range bounds shorten, never panic.
func submissionClamp(raw []byte, from, to int64) []byte {
	n := int64(len(raw))
	from, to = max(0, min(from, n)), max(0, min(to, n))
	if to < from {
		return nil
	}
	return raw[from:to]
}

// zip_extra(): only the one extended timestamp Go's own pack writer adds.
func submissionExtraOK(extra []byte) bool {
	return len(extra) == 0 || (len(extra) == 9 && bytes.HasPrefix(extra, []byte{0x55, 0x54, 0x05, 0x00, 0x01}))
}

// submissionArchive returns the files and their archive order, or the first
// finding; policy.py stops at the first archive failure too.
func submissionArchive(raw []byte) (map[string][]byte, []string, *submissionFinding) {
	fail := func(file, reason string) (map[string][]byte, []string, *submissionFinding) {
		f := submissionFail(file, "", reason)
		return nil, nil, &f
	}
	le := binary.LittleEndian
	n := int64(len(raw))
	if n == 0 || n > submissionArchiveLimit {
		return fail("", "archive wire budget")
	}
	if n < 22 || !bytes.HasPrefix(raw, []byte("PK\x03\x04")) || !bytes.Equal(raw[n-22:n-18], []byte("PK\x05\x06")) {
		return fail("", "ZIP prefix/comment/trailer")
	}
	end := raw[n-22:]
	disk, centralDisk, count, total := le.Uint16(end[4:]), le.Uint16(end[6:]), le.Uint16(end[8:]), le.Uint16(end[10:])
	size, central, comment := int64(le.Uint32(end[12:])), int64(le.Uint32(end[16:])), le.Uint16(end[20:])
	if central+size > n-22 {
		return fail("", "ZIP structure")
	}
	// Python's zipfile parses the file list first; a damaged one is its exception.
	var entries []submissionEntry
	for at := central; at < central+size; {
		if at+46 > central+size || !bytes.Equal(raw[at:at+4], []byte("PK\x01\x02")) {
			return fail("", "ZIP structure")
		}
		h := raw[at : at+46]
		e := submissionEntry{flags: le.Uint16(h[8:]), method: le.Uint16(h[10:]), crc: le.Uint32(h[16:]), csize: le.Uint32(h[20:]), usize: le.Uint32(h[24:]), external: le.Uint32(h[38:]), offset: le.Uint32(h[42:])}
		nameEnd := at + 46 + int64(le.Uint16(h[28:]))
		extraEnd := nameEnd + int64(le.Uint16(h[30:]))
		commentEnd := extraEnd + int64(le.Uint16(h[32:]))
		if commentEnd > central+size {
			return fail("", "ZIP structure")
		}
		e.name, e.extra, e.comment = raw[at+46:nameEnd], raw[nameEnd:extraEnd], raw[extraEnd:commentEnd]
		entries = append(entries, e)
		at = commentEnd
	}
	if len(entries) < 1 || len(entries) > submissionEntryCount {
		return fail("", "ZIP count/comment")
	}
	if disk != 0 || centralDisk != 0 || count != total || int(count) != len(entries) || comment != 0 || central+size != n-22 {
		return fail("", "ZIP central layout")
	}
	// zip_layout(): in offset order, every byte before the file list belongs to
	// exactly one file's header, data and trailing size record.
	order := make([]*submissionEntry, len(entries))
	for i := range entries {
		order[i] = &entries[i]
	}
	sort.SliceStable(order, func(a, b int) bool { return order[a].offset < order[b].offset })
	var position int64
	for _, e := range order {
		name := string(e.name)
		if int64(e.offset) != position || !bytes.HasPrefix(raw[position:], []byte("PK\x03\x04")) {
			return fail(name, "ZIP hidden entry/gap")
		}
		if position+30 > n {
			return fail(name, "ZIP local header")
		}
		local := raw[position : position+30]
		nameStart := position + 30
		nameEnd := nameStart + int64(le.Uint16(local[26:]))
		extraEnd := nameEnd + int64(le.Uint16(local[28:]))
		if !bytes.Equal(submissionClamp(raw, nameStart, nameEnd), e.name) || !submissionASCII(e.name) || le.Uint16(local[6:]) != e.flags || le.Uint16(local[8:]) != e.method {
			return fail(name, "ZIP local/central mismatch")
		}
		if !submissionExtraOK(submissionClamp(raw, nameEnd, extraEnd)) {
			return fail(name, "ZIP extra field")
		}
		e.dataStart = extraEnd
		position = extraEnd + int64(e.csize)
		if position > central {
			return fail(name, "ZIP overlapping data")
		}
		if e.flags&8 != 0 {
			if bytes.HasPrefix(raw[position:], []byte("PK\x07\x08")) {
				position += 4
			}
			if position+12 > central || le.Uint32(raw[position:]) != e.crc || le.Uint32(raw[position+4:]) != e.csize || le.Uint32(raw[position+8:]) != e.usize {
				return fail(name, "ZIP descriptor")
			}
			position += 12
		} else if le.Uint32(local[14:]) != e.crc || le.Uint32(local[18:]) != e.csize || le.Uint32(local[22:]) != e.usize {
			return fail(name, "ZIP local size/CRC mismatch")
		}
	}
	if position != central {
		return fail("", "ZIP hidden local data")
	}
	files := map[string][]byte{}
	names := make([]string, 0, len(entries))
	var unpacked int64
	for i := range entries {
		e := &entries[i]
		name := string(e.name)
		if !submissionNamePattern.MatchString(name) || files[name] != nil {
			return fail(name, "ZIP name/duplicate")
		}
		mode := e.external >> 16 & 0o170000
		if mode != 0 && mode != 0o100000 {
			return fail(name, "ZIP nonregular file")
		}
		if e.flags&^0x808 != 0 || (e.method != 0 && e.method != 8) || len(e.comment) > 0 {
			return fail(name, "ZIP feature")
		}
		if !submissionExtraOK(e.extra) {
			return fail(name, "ZIP extra field")
		}
		if e.usize == 0 || e.usize > submissionEntryLimit || uint64(e.usize) > uint64(max(1, e.csize))*submissionRatioLimit {
			return fail(name, "ZIP ratio/entry budget")
		}
		unpacked += int64(e.usize)
		if unpacked > submissionEntryLimit {
			return fail(name, "ZIP decompressed budget")
		}
		data, reason := submissionEntryData(raw[e.dataStart:e.dataStart+int64(e.csize)], e)
		if reason != "" {
			return fail(name, reason)
		}
		files[name] = data
		names = append(names, name)
	}
	return files, names, nil
}

// A stored file's compressed and unpacked sizes must agree: Python would read
// only the stated size and leave the rest hidden inside the entry.
func submissionEntryData(stored []byte, e *submissionEntry) ([]byte, string) {
	data := stored
	if e.method == 8 {
		r := flate.NewReader(bytes.NewReader(stored))
		got, err := io.ReadAll(io.LimitReader(r, int64(e.usize)+1))
		r.Close()
		if err != nil {
			return nil, "ZIP data"
		}
		data = got
	}
	if len(data) != int(e.usize) {
		return nil, "ZIP length"
	}
	if crc32.ChecksumIEEE(data) != e.crc {
		return nil, "ZIP data"
	}
	return data, ""
}

func submissionASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}
