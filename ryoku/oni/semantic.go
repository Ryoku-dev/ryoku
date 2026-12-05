package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

const (
	knowledgeEmbeddingModel      = "ryoku-oni-v1"
	knowledgeEmbeddingDimensions = 256
	knowledgeIndexBytes          = 12 << 20
	knowledgeIndexEntries        = 4096
)

type knowledgeEmbedding struct {
	Model  string    `json:"model"`
	Values []float64 `json:"values"`
}

type semanticIndex struct {
	Format     int             `json:"format"`
	Model      string          `json:"model"`
	Dimensions int             `json:"dimensions"`
	SourceHash string          `json:"source_hash"`
	Entries    []semanticEntry `json:"entries"`
}

func knowledgeMatchBetter(a, b knowledgeMatch) bool {
	if a.score != b.score {
		return a.score > b.score
	}
	if a.hit.Title != b.hit.Title {
		return a.hit.Title < b.hit.Title
	}
	return a.hit.Text < b.hit.Text
}

type semanticEntry struct {
	Source  string    `json:"source"`
	Heading string    `json:"heading"`
	Text    string    `json:"text"`
	Vector  []float64 `json:"vector"`
}

func knowledgeVectorNorm(values []float64) float64 {
	if len(values) != knowledgeEmbeddingDimensions {
		return 0
	}
	var norm float64
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0
		}
		norm = math.Hypot(norm, v)
	}
	if math.IsInf(norm, 0) {
		return 0
	}
	return norm
}

// readSemanticSources refuses partial trees: a hash of a truncated tree cannot
// establish that an index describes the wiki currently being searched.
func readSemanticSources(dir *os.File, prefix string, depth int, sources map[string][]byte, total *int) bool {
	if depth > 4 {
		return false
	}
	entries, err := dir.ReadDir(knowledgeFileLimit + 1)
	if err != nil && err != io.EOF || len(entries) > knowledgeFileLimit {
		return false
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			// A symlinked markdown file is not part of the searchable wiki.
			continue
		}
		name := entry.Name()
		path := filepath.ToSlash(filepath.Join(prefix, name))
		if len([]rune(path)) > 200 {
			return false
		}
		if entry.IsDir() {
			fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
			if err != nil {
				return false
			}
			child := os.NewFile(uintptr(fd), path)
			ok := readSemanticSources(child, path, depth+1, sources, total)
			child.Close()
			if !ok {
				return false
			}
			continue
		}
		if !strings.EqualFold(filepath.Ext(name), ".md") {
			continue
		}
		if len(sources) >= knowledgeFileLimit {
			return false
		}
		fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		if err != nil {
			return false
		}
		file := os.NewFile(uintptr(fd), path)
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() > knowledgeFileBytes {
			file.Close()
			return false
		}
		data, err := io.ReadAll(io.LimitReader(file, knowledgeFileBytes+1))
		file.Close()
		if err != nil || len(data) > knowledgeFileBytes || *total+len(data) > knowledgeBytesLimit {
			return false
		}
		*total += len(data)
		sources[path] = data
	}
	return true
}

func semanticSourceHash(sources map[string][]byte) string {
	paths := make([]string, 0, len(sources))
	for path := range sources {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	h := sha256.New()
	var size [8]byte
	for _, path := range paths {
		binary.BigEndian.PutUint64(size[:], uint64(len(path)))
		h.Write(size[:])
		h.Write([]byte(path))
		binary.BigEndian.PutUint64(size[:], uint64(len(sources[path])))
		h.Write(size[:])
		h.Write(sources[path])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func semanticKnowledgeMatches(root string, terms map[string]struct{}, query *knowledgeEmbedding, lexical []knowledgeMatch) ([]knowledgeMatch, bool) {
	queryNorm := knowledgeVectorNorm(query.Values)
	if query.Model != knowledgeEmbeddingModel || queryNorm == 0 {
		return nil, false
	}
	rootDir, err := openKnowledgeDir(root)
	if err != nil {
		return nil, false
	}
	defer rootDir.Close()
	fd, err := syscall.Openat(int(rootDir.Fd()), "semantic-index.json", syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, false
	}
	file := os.NewFile(uintptr(fd), "semantic-index.json")
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > knowledgeIndexBytes {
		file.Close()
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(file, knowledgeIndexBytes+1))
	file.Close()
	if err != nil || len(data) > knowledgeIndexBytes {
		return nil, false
	}
	var index semanticIndex
	if json.Unmarshal(data, &index) != nil || index.Format != 1 || index.Model != knowledgeEmbeddingModel || index.Dimensions != knowledgeEmbeddingDimensions || len(index.Entries) == 0 || len(index.Entries) > knowledgeIndexEntries {
		return nil, false
	}
	wiki, err := openKnowledgeDir(filepath.Join(root, "wiki"))
	if err != nil {
		return nil, false
	}
	sources := make(map[string][]byte)
	total := 0
	ok := readSemanticSources(wiki, "", 0, sources, &total)
	wiki.Close()
	if !ok || semanticSourceHash(sources) != index.SourceHash {
		return nil, false
	}

	matches := make([]knowledgeMatch, 0, len(lexical)+knowledgeHitLimit)
	for _, match := range lexical {
		match.score *= 100
		matches = append(matches, match)
	}
	for _, entry := range index.Entries {
		source, exists := sources[entry.Source]
		norm := knowledgeVectorNorm(entry.Vector)
		if !exists || norm == 0 || len(entry.Heading) > 1024 || len(entry.Text) == 0 || len(entry.Text) > knowledgeFileBytes || !semanticEntryInSource(entry, source) {
			return nil, false
		}
		var similarity float64
		for i, v := range entry.Vector {
			similarity += (v / norm) * (query.Values[i] / queryNorm)
		}
		bodyScore := knowledgeScore(entry.Text, terms)
		if similarity <= 0 && bodyScore == 0 {
			continue
		}
		score := (bodyScore*(knowledgeTermLimit+1)+knowledgeScore(entry.Heading, terms))*100 + int(math.Max(0, similarity)*6500)
		suffix := "\nSource: wiki/" + truncateKnowledge(entry.Source, 200)
		match := knowledgeMatch{hit: knowledgeHit{Title: truncateKnowledge(entry.Heading, 160), Text: truncateKnowledge(entry.Text, knowledgeTextLimit-len([]rune(suffix))) + suffix}, score: score}
		if len(matches) < knowledgeHitLimit*2 {
			matches = append(matches, match)
			continue
		}
		worst := 0
		for i := 1; i < len(matches); i++ {
			if knowledgeMatchBetter(matches[worst], matches[i]) {
				worst = i
			}
		}
		if knowledgeMatchBetter(match, matches[worst]) {
			matches[worst] = match
		}
	}
	return matches, true
}
