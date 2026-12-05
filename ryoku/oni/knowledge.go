package main

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"unicode"
)

var shippedKnowledgeRoot = "/usr/share/ryoku/vault"

type knowledgeHit struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

const (
	knowledgeQueryLimit = 2048
	knowledgeTermLimit  = 64
	knowledgeHitLimit   = 4
	knowledgeTextLimit  = 600
	knowledgeFileLimit  = 128
	knowledgeBytesLimit = 1 << 20
	knowledgeFileBytes  = 128 << 10
)

type knowledgeMatch struct {
	hit   knowledgeHit
	score int
}

// searchKnowledge reads only the shipped wiki, never the user vault or memory.
// It opens each path component without following symbolic links.
func searchKnowledge(query string) ([]knowledgeHit, error) {
	return searchKnowledgeSemantic(query, nil)
}

func searchKnowledgeSemantic(query string, embedding *knowledgeEmbedding) ([]knowledgeHit, error) {
	terms := knowledgeTerms(query)
	hits := make([]knowledgeHit, 0)
	if len(terms) == 0 && (embedding == nil || len(embedding.Values) == 0) {
		return hits, nil
	}
	roots := []string{shippedKnowledgeRoot}
	if root := os.Getenv("RYOKU_VAULT_SHARE"); root != "" {
		roots = []string{root}
	} else {
		if repo := os.Getenv("RYOKU_REPO"); repo != "" {
			roots = append([]string{filepath.Join(repo, "ryoku", "vault")}, roots...)
		}
		if repo := recordedKnowledgeRepo(); repo != "" && repo != os.Getenv("RYOKU_REPO") {
			roots = append(roots[:len(roots)-1], filepath.Join(repo, "ryoku", "vault"), roots[len(roots)-1])
		}
	}
	for _, root := range roots {
		wiki, err := openKnowledgeDir(filepath.Join(root, "wiki"))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.ENOTDIR) {
				continue
			}
			return nil, err
		}
		var matches []knowledgeMatch
		files, bytes := 0, 0
		err = readKnowledgeDir(wiki, "", 0, terms, &files, &bytes, &matches)
		if err == nil && embedding != nil {
			if combined, ok := semanticKnowledgeMatches(root, terms, embedding, matches); ok {
				matches = combined
			}
		}
		wiki.Close()
		if err != nil {
			return nil, err
		}
		sort.Slice(matches, func(i, j int) bool { return knowledgeMatchBetter(matches[i], matches[j]) })
		type passage struct{ body, source string }
		seen := make([]passage, 0, len(matches))
		for _, m := range matches {
			body, source, _ := strings.Cut(m.hit.Text, "\nSource: wiki/")
			body = strings.Join(strings.Fields(body), " ")
			duplicate := false
			for _, prior := range seen {
				if prior.source == source && (prior.body == body ||
					(min(len(prior.body), len(body)) >= 64 && (strings.Contains(prior.body, body) || strings.Contains(body, prior.body)))) {
					duplicate = true
					break
				}
			}
			if duplicate {
				continue
			}
			seen = append(seen, passage{body, source})
			hits = append(hits, m.hit)
			if len(hits) == knowledgeHitLimit {
				break
			}
		}
		return hits, nil
	}
	return hits, nil
}

// recordedKnowledgeRepo reads the source-lane pointer written by deploy.sh.
// A checkout must be an absolute, unambiguous path with its own Git marker;
// neither the pointer nor any component of the wiki may be a symlink.
func recordedKnowledgeRepo() string {
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		state = filepath.Join(home, ".local", "state")
	}
	dir, err := openKnowledgeDir(filepath.Join(state, "ryoku"))
	if err != nil {
		return ""
	}
	defer dir.Close()
	fd, err := syscall.Openat(int(dir.Fd()), "repo", syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return ""
	}
	marker := os.NewFile(uintptr(fd), "repo")
	defer marker.Close()
	info, err := marker.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(marker, 4097))
	if err != nil || len(data) > 4096 {
		return ""
	}
	repo := strings.TrimSpace(string(data))
	if !filepath.IsAbs(repo) || filepath.Clean(repo) != repo || strings.ContainsAny(repo, "\x00\r\n") {
		return ""
	}
	checkout, err := openKnowledgeDir(repo)
	if err != nil {
		return ""
	}
	defer checkout.Close()
	gitFD, err := syscall.Openat(int(checkout.Fd()), ".git", syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return ""
	}
	git := os.NewFile(uintptr(gitFD), ".git")
	defer git.Close()
	info, err = git.Stat()
	if err != nil || !(info.IsDir() || info.Mode().IsRegular()) {
		return ""
	}
	return repo
}

func openKnowledgeDir(path string) (*os.File, error) {
	path = filepath.Clean(path)
	base := "."
	if filepath.IsAbs(path) {
		base = "/"
	}
	fd, err := syscall.Open(base, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	for _, part := range strings.Split(path, string(filepath.Separator)) {
		if part == "" || part == "." {
			continue
		}
		next, err := syscall.Openat(fd, part, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		syscall.Close(fd)
		if err != nil {
			return nil, err
		}
		fd = next
	}
	return os.NewFile(uintptr(fd), path), nil
}

func readKnowledgeDir(dir *os.File, relative string, depth int, terms map[string]struct{}, files, bytes *int, matches *[]knowledgeMatch) error {
	if depth > 4 || *files >= knowledgeFileLimit || *bytes >= knowledgeBytesLimit {
		return nil
	}
	entries, err := dir.ReadDir(knowledgeFileLimit)
	if err != nil && err != io.EOF {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		if *files >= knowledgeFileLimit || *bytes >= knowledgeBytesLimit {
			break
		}
		if entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := entry.Name()
		path := filepath.Join(relative, name)
		if len([]rune(path)) > 200 {
			continue
		}
		if entry.IsDir() {
			fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
			if err != nil {
				continue
			}
			child := os.NewFile(uintptr(fd), path)
			err = readKnowledgeDir(child, path, depth+1, terms, files, bytes, matches)
			child.Close()
			if err != nil {
				return err
			}
			continue
		}
		if !strings.EqualFold(filepath.Ext(name), ".md") {
			continue
		}
		fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		if err != nil {
			continue
		}
		file := os.NewFile(uintptr(fd), path)
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			file.Close()
			continue
		}
		*files++
		limit := knowledgeFileBytes
		if remaining := knowledgeBytesLimit - *bytes; remaining < limit {
			limit = remaining
		}
		data, err := io.ReadAll(io.LimitReader(file, int64(limit)))
		file.Close()
		if err != nil {
			return err
		}
		*bytes += len(data)
		matchKnowledgeFile(string(data), filepath.ToSlash(path), terms, matches)
	}
	return nil
}

func matchKnowledgeFile(data, path string, terms map[string]struct{}, matches *[]knowledgeMatch) {
	scanner := bufio.NewScanner(strings.NewReader(data))
	scanner.Buffer(make([]byte, 4096), knowledgeFileBytes)
	title := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	var body strings.Builder
	flush := func() {
		text := strings.TrimSpace(body.String())
		body.Reset()
		if text == "" {
			return
		}
		bodyScore := knowledgeScore(text, terms)
		if bodyScore == 0 {
			return
		}
		// Heading matches provide context, but cannot make an unrelated
		// paragraph relevant or outweigh an additional body term.
		score := bodyScore*(knowledgeTermLimit+1) + knowledgeScore(title, terms)
		suffix := "\nSource: wiki/" + truncateKnowledge(path, 200)
		text = truncateKnowledge(text, knowledgeTextLimit-len([]rune(suffix))) + suffix
		match := knowledgeMatch{hit: knowledgeHit{Title: truncateKnowledge(title, 160), Text: text}, score: score}
		if len(*matches) < knowledgeHitLimit {
			*matches = append(*matches, match)
		} else {
			worst := 0
			for i := 1; i < len(*matches); i++ {
				if knowledgeMatchBetter((*matches)[worst], (*matches)[i]) {
					worst = i
				}
			}
			if knowledgeMatchBetter(match, (*matches)[worst]) {
				(*matches)[worst] = match
			}
		}
	}
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ") {
			flush()
			title = strings.TrimSpace(strings.TrimLeft(line, "#"))
		} else if line == "" {
			flush()
		} else if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "| ") {
			flush()
			body.WriteString(line)
			flush()
		} else {
			if body.Len() > 0 {
				body.WriteByte(' ')
			}
			body.WriteString(line)
		}
	}
	flush()
}

func knowledgeScore(text string, terms map[string]struct{}) int {
	seen := make(map[string]struct{})
	var word strings.Builder
	flush := func() {
		if _, ok := terms[word.String()]; ok {
			seen[word.String()] = struct{}{}
		}
		word.Reset()
	}
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			word.WriteRune(unicode.ToLower(r))
		} else {
			flush()
		}
	}
	flush()
	return len(seen)
}

func knowledgeTerms(query string) map[string]struct{} {
	terms := make(map[string]struct{})
	var word strings.Builder
	flush := func() {
		if word.Len() != 0 && len(terms) < knowledgeTermLimit {
			term := word.String()
			if !strings.Contains(" a an and are as at be by can do for from how i in is it my of on or that the this to what when where with ", " "+term+" ") {
				terms[term] = struct{}{}
			}
		}
		word.Reset()
	}
	count := 0
	for _, r := range query {
		if count == knowledgeQueryLimit {
			break
		}
		count++
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			word.WriteRune(unicode.ToLower(r))
		} else {
			flush()
			if len(terms) == knowledgeTermLimit {
				break
			}
		}
	}
	flush()
	return terms
}

func truncateKnowledge(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	count := 0
	for i := range text {
		if count == limit {
			return text[:i]
		}
		count++
	}
	return text
}
