package mobile

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"
)

func projectFiles(p permissions) bool { return p.Ryoni && p.Files }

// secretName says whether a file keeps a key, a token or a password under one of the
// names that stand for them. ryoniFiles hides these from a phone, and the changes routes
// never send a patch for one.
func secretName(path string) bool {
	for part := range strings.SplitSeq(strings.ToLower(path), "/") {
		if strings.HasPrefix(part, ".env") || strings.HasPrefix(part, ".dev.vars") || strings.HasPrefix(part, "id_rsa") ||
			strings.HasPrefix(part, "id_dsa") || strings.HasPrefix(part, "id_ed25519") || strings.HasPrefix(part, "id_ecdsa") ||
			strings.HasPrefix(part, "secrets.") || strings.HasPrefix(part, "credentials.") {
			return true
		}
		switch part {
		case "credentials", "secrets", "credentials.json", "secrets.json", "keystore.properties",
			"google-services.json", ".npmrc", ".netrc", ".pypirc", ".git-credentials",
			"local.properties", "gradle.properties", ".pgpass", ".htpasswd", "kubeconfig",
			".ssh", ".gnupg", ".aws", ".kube", ".docker":
			return true
		}
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pem", ".key", ".p12", ".pfx", ".jks", ".keystore", ".env", ".crt", ".der", ".asc", ".kdbx", ".tfvars", ".tfstate":
		return true
	}
	// gh keeps its sign-in in a file with a plain name, often inside a dotfiles project.
	return strings.HasSuffix("/"+strings.ToLower(path), "/gh/hosts.yml")
}

func visibleProjectFile(path string) bool {
	if !filepath.IsLocal(path) || filepath.Clean(path) != path || len(path) > 1024 || !utf8.ValidString(path) || strings.Contains(path, "\\") || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return false
	}
	if secretName(path) {
		return false
	}
	for part := range strings.SplitSeq(strings.ToLower(path), "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
		switch part {
		case "node_modules", "vendor", "build", "target":
			return false
		}
	}
	return true
}

const maxPreview = 128 << 10

func projectText(cwd, path string) (string, bool) {
	if !visibleProjectFile(path) {
		return "", false
	}
	root, err := os.OpenRoot(cwd)
	if err != nil {
		return "", false
	}
	defer root.Close()
	for dir := filepath.Dir(path); dir != "."; dir = filepath.Dir(dir) {
		segment, err := root.Lstat(dir)
		if err != nil || !segment.IsDir() {
			return "", false
		}
	}
	info, err := root.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxPreview {
		return "", false
	}
	file, err := root.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", false
	}
	defer file.Close()
	actual, err := file.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return "", false
	}
	data, err := io.ReadAll(io.LimitReader(file, maxPreview+1))
	if err != nil || len(data) > maxPreview || !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		return "", false
	}
	return string(data), true
}

func (s Service) ryoniFiles(w http.ResponseWriter, r *http.Request, st state, id string) {
	owner := st.Keys[id]
	project := r.PathValue("project")
	key := r.PathValue("file")
	snapshot, err := ryoniIndex(r.Context())
	if err != nil {
		ryoniOffline(w, ryoniUnavailable)
		return
	}
	cwd := snapshot.projectPath(owner, project)
	resolved, err := filepath.EvalSymlinks(cwd)
	if err != nil || cwd == "" || resolved != cwd || cwd == "/" || cwd == os.Getenv("HOME") {
		fail(w, 404, "Choose an available project in Ryoni.")
		return
	}
	page, err := ryoniRPC(r.Context(), map[string]any{"op": "workspace-files", "cwd": cwd})
	if err != nil || page.WorkspaceFiles == nil {
		ryoniOffline(w, "Couldn’t read this project.")
		return
	}
	type entry struct {
		ID   string `json:"id"`
		Path string `json:"path"`
	}
	files := []entry{}
	more := page.WorkspaceFiles.More
	budget := 680 << 10
	for _, path := range page.WorkspaceFiles.Files {
		if !visibleProjectFile(path) {
			continue
		}
		ticket := kitID(owner, "file", project+"\x00"+path)
		if key != "" {
			if key != ticket {
				continue
			}
			body, ok := projectText(cwd, path)
			if !ok {
				fail(w, 422, "Choose a text file under 128 KB. Links and binary files can’t be opened.")
				return
			}
			s.kitResult(w, r, projectFiles, map[string]string{"path": path, "text": body})
			return
		}
		budget -= len(path) + 64 + 5*strings.Count(path, "&") + 5*strings.Count(path, "<") + 5*strings.Count(path, ">")
		if budget < 0 {
			more = true
			break
		}
		files = append(files, entry{ticket, path})
	}
	if key != "" {
		fail(w, 404, "File no longer available.")
		return
	}
	s.kitResult(w, r, projectFiles, map[string]any{"files": files, "more": more})
}
