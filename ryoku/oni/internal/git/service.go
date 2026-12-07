package git

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"ryoku/oni/wire"
)

var errNoGit = errors.New("git is not installed")

// Chat is one chat onid hosts, as far as checkouts care: where it works
// and whether it is busy.
type Chat struct {
	ID    string
	Title string
	Cwd   string
	State string
}

// busy reports a chat whose harness is doing something right now.
func (c Chat) busy() bool {
	switch c.State {
	case wire.ChatStarting, wire.ChatWorking, wire.ChatWaiting:
		return true
	}
	return false
}

// name is how a sentence names the chat.
func (c Chat) name() string {
	if t := strings.TrimSpace(c.Title); t != "" {
		return "«" + t + "»"
	}
	return "the chat " + c.ID
}

// Service answers the work ops.
type Service struct {
	// State is the file the projects are kept in.
	State string
	// Worktrees is the folder new worktrees are made under, one folder
	// per project.
	Worktrees string
	// Chats returns the chats onid hosts; nil means there are none.
	Chats func() []Chat

	// mu orders every change: the project file and the repositories.
	mu sync.Mutex
}

// project is one project as kept in the state file.
type project struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Root  string    `json:"root"`
	Added time.Time `json:"added"`
}

type projectFile struct {
	Projects []project `json:"projects"`
}

// projectID is the short hash of a root.
func projectID(root string) string {
	sum := sha256.Sum256([]byte(root))
	return hex.EncodeToString(sum[:6])
}

func (s *Service) load() ([]project, error) {
	data, err := os.ReadFile(s.State)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, wire.NewError(wire.CodeUnavailable, "Oni could not read its list of projects.")
	}
	var f projectFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, wire.NewError(wire.CodeUnavailable, "Oni's list of projects is damaged: "+s.State+".")
	}
	return f.Projects, nil
}

func (s *Service) save(list []project) error {
	data, err := json.MarshalIndent(projectFile{Projects: list}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.State), 0o700); err != nil {
		return wire.NewError(wire.CodeUnavailable, "Oni could not save its list of projects.")
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.State), ".projects-*")
	if err != nil {
		return wire.NewError(wire.CodeUnavailable, "Oni could not save its list of projects.")
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return wire.NewError(wire.CodeUnavailable, "Oni could not save its list of projects.")
	}
	if err := tmp.Close(); err != nil || os.Rename(tmp.Name(), s.State) != nil {
		return wire.NewError(wire.CodeUnavailable, "Oni could not save its list of projects.")
	}
	return nil
}

// find returns the project with id.
func (s *Service) find(id string) (project, error) {
	list, err := s.load()
	if err != nil {
		return project{}, err
	}
	for _, p := range list {
		if p.ID == id {
			return p, nil
		}
	}
	if id == "" {
		return project{}, wire.NewError(wire.CodeInvalid, "Name a project.")
	}
	return project{}, wire.NewError(wire.CodeNotFound, "There is no project "+id+".")
}

// Projects lists the projects in the order they were added.
func (s *Service) Projects(ctx context.Context) (wire.WorkProjectsResult, error) {
	list, err := s.load()
	if err != nil {
		return wire.WorkProjectsResult{}, err
	}
	out := wire.WorkProjectsResult{Projects: []wire.WorkProject{}}
	for _, p := range list {
		out.Projects = append(out.Projects, s.info(ctx, p))
	}
	return out, nil
}

func (s *Service) info(ctx context.Context, p project) wire.WorkProject {
	info := wire.WorkProject{ID: p.ID, Name: p.Name, Root: p.Root, Git: true, Created: p.Added}
	if st, err := os.Stat(p.Root); err != nil || !st.IsDir() {
		info.Missing = true
		return info
	}
	out, err := call{dir: p.Root, args: []string{"symbolic-ref", "--quiet", "--short", "HEAD"}, okExits: []int{1}}.run(ctx)
	if err == nil {
		info.Branch = strings.TrimSpace(string(out))
	}
	return info
}

// AddProject adds the repository holding args.Path.
func (s *Service) AddProject(ctx context.Context, args wire.WorkProjectAddArgs) (wire.WorkProject, error) {
	if !filepath.IsAbs(args.Path) {
		return wire.WorkProject{}, wire.NewError(wire.CodeInvalid, "A project needs the full path of a folder.")
	}
	dir := canon(args.Path)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return wire.WorkProject{}, wire.NewError(wire.CodeNotFound, args.Path+" is not a folder.")
	}
	trees, err := listWorktrees(ctx, dir)
	if err != nil {
		var re *runError
		if errors.As(err, &re) && !re.timedOut {
			return wire.WorkProject{}, wire.NewError(wire.CodeInvalid, args.Path+" is not in a Git repository.")
		}
		return wire.WorkProject{}, failed("read "+args.Path, err)
	}
	if len(trees) == 0 || trees[0].bare {
		return wire.WorkProject{}, wire.NewError(wire.CodeUnsupported, args.Path+" is a bare repository; a project needs a checkout.")
	}
	root := canon(trees[0].path)
	name := strings.TrimSpace(args.Name)
	if strings.ContainsAny(name, "\x00\n\r/") || len(name) > 128 {
		return wire.WorkProject{}, wire.NewError(wire.CodeInvalid, "A project name is one line of at most 128 characters, without a slash.")
	}
	if name == "" {
		name = filepath.Base(root)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.load()
	if err != nil {
		return wire.WorkProject{}, err
	}
	for _, p := range list {
		if p.Root == root {
			return s.info(ctx, p), nil
		}
	}
	p := project{ID: projectID(root), Name: unique(list, name), Root: root, Added: time.Now().UTC().Truncate(time.Second)}
	if err := s.save(append(list, p)); err != nil {
		return wire.WorkProject{}, err
	}
	return s.info(ctx, p), nil
}

// unique makes name differ from every project's: their worktrees share
// one folder per project name.
func unique(list []project, name string) string {
	taken := func(n string) bool {
		return slices.ContainsFunc(list, func(p project) bool { return strings.EqualFold(p.Name, n) })
	}
	if !taken(name) {
		return name
	}
	for i := 2; ; i++ {
		if n := fmt.Sprintf("%s-%d", name, i); !taken(n) {
			return n
		}
	}
}

// RemoveProject forgets a project; no file is touched.
func (s *Service) RemoveProject(ref wire.WorkProjectRef) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.load()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(p project) bool { return p.ID == ref.Project })
	if i < 0 {
		_, err := s.find(ref.Project)
		return err
	}
	return s.save(slices.Delete(list, i, i+1))
}

// canon is a path cleaned and, when it exists, with its links resolved.
func canon(p string) string {
	p = filepath.Clean(p)
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return p
}

// within reports whether p is root or inside it.
func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

// place is a checkout found for a path: its project and every checkout of
// that project, with the one found.
type place struct {
	project project
	trees   []worktree
	tree    worktree
}

// locate finds the checkout holding path among the projects' checkouts;
// the deepest one wins, so a worktree inside a main checkout is found as
// itself. Nothing runs in a folder no project owns.
func (s *Service) locate(ctx context.Context, path string) (place, error) {
	if path == "" {
		return place{}, wire.NewError(wire.CodeInvalid, "Name a checkout by its folder.")
	}
	if !filepath.IsAbs(path) {
		return place{}, wire.NewError(wire.CodeInvalid, "A checkout is named by the full path of its folder.")
	}
	want := canon(path)
	list, err := s.load()
	if err != nil {
		return place{}, err
	}
	var best place
	found := false
	for _, p := range list {
		if st, err := os.Stat(p.Root); err != nil || !st.IsDir() {
			continue
		}
		trees, err := listWorktrees(ctx, p.Root)
		if err != nil {
			continue
		}
		for _, t := range trees {
			if t.bare || !within(t.path, want) {
				continue
			}
			if !found || len(t.path) > len(best.tree.path) {
				best, found = place{project: p, trees: trees, tree: t}, true
			}
		}
	}
	if !found {
		return place{}, wire.NewError(wire.CodeNotFound, path+" is not in a checkout of a project you added.")
	}
	if best.tree.prunable || !isDir(best.tree.path) {
		return place{}, wire.NewError(wire.CodeNotFound, "The folder of the checkout "+best.tree.path+" is gone.")
	}
	return best, nil
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// chatsIn returns the chats working in tree: those whose folder is in it
// and in no deeper checkout of the same project.
func (s *Service) chatsIn(tree worktree, trees []worktree) []Chat {
	if s.Chats == nil {
		return nil
	}
	var out []Chat
	for _, c := range s.Chats() {
		if c.Cwd == "" {
			continue
		}
		cwd := canon(c.Cwd)
		if t, ok := deepest(trees, cwd); ok && t.path == tree.path {
			out = append(out, c)
		}
	}
	return out
}

// deepest is the checkout among trees holding p, the deepest when nested.
func deepest(trees []worktree, p string) (worktree, bool) {
	var best worktree
	ok := false
	for _, t := range trees {
		if !t.bare && within(t.path, p) && (!ok || len(t.path) > len(best.path)) {
			best, ok = t, true
		}
	}
	return best, ok
}

// names joins chats for a sentence: «A», «B» and «C».
func names(chats []Chat) string {
	parts := make([]string, len(chats))
	for i, c := range chats {
		parts[i] = c.name()
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

// failed turns a git failure into a sentence about what could not be done.
func failed(what string, err error) error {
	var we *wire.Error
	if errors.As(err, &we) {
		return we
	}
	if errors.Is(err, errNoGit) {
		return wire.NewError(wire.CodeUnavailable, "Git is not installed, so Oni cannot "+what+".")
	}
	if errors.Is(err, context.Canceled) {
		return wire.NewError(wire.CodeCancelled, "Stopped before Git could "+what+".")
	}
	var re *runError
	if errors.As(err, &re) {
		if re.timedOut {
			return wire.NewError(wire.CodeTimeout, "Git took too long to "+what+".")
		}
		return wire.NewError(wire.CodeUnavailable, "Git could not "+what+": "+gitSays(re.stderr))
	}
	return wire.NewError(wire.CodeUnavailable, "Git could not "+what+".")
}

// gitSays is git's first message line, without its prefix, as the end of
// a sentence.
func gitSays(stderr string) string {
	for _, line := range strings.Split(stderr, "\n") {
		line = strings.TrimSpace(line)
		for _, prefix := range []string{"fatal:", "error:"} {
			line = strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
		if line == "" || strings.HasPrefix(line, "hint:") {
			continue
		}
		if r := []rune(line); len(r) > 300 {
			line = string(r[:300]) + "…"
		}
		if !strings.HasSuffix(line, ".") {
			line += "."
		}
		return line
	}
	return "it gave no reason."
}
