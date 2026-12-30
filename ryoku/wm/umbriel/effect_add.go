package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// effectFetchLimit bounds one repository download. The community collection
// checks out under 4 MB. Some git servers ignore a partial clone and send
// every file, and the checkout itself writes each matching file at full size,
// so the download is stopped once the temporary folder passes this size.
const effectFetchLimit = 16 << 20

// effectOutputLimit bounds what git may print. A server's messages arrive on
// stderr and never land in the temporary folder, so the download limit does
// not see them.
const effectOutputLimit = 64 << 10

type offeredEffect struct {
	ID        string `json:"id"`
	Desc      string `json:"desc"`
	Bundled   bool   `json:"bundled"`
	Installed bool   `json:"installed"`
}

// effectOffer is what a repository holds, in the shape the add form reads.
type effectOffer struct {
	Repo    string          `json:"repo"`
	Name    string          `json:"name"`
	Plugins []offeredEffect `json:"plugins"`
}

var effectFilePatterns = []string{"*.toml", "*.glsl", "*.md", "*.txt"}

// cloneEffects fetches a repository's current files and runs use on them.
func cloneEffects(repo string, use func(dir, commit string) error) error {
	u, err := url.Parse(repo)
	if err != nil || u.Host == "" && u.Scheme != "file" || !slices.Contains([]string{"https", "ssh", "file"}, u.Scheme) || u.User != nil && u.Scheme == "https" {
		return fmt.Errorf("give the repository's https address")
	}
	dir, err := os.MkdirTemp("", "ryoku-effects-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	fmt.Fprintln(os.Stderr, "Downloading "+repo)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	// Only what an effect is made of: previews can be most of a repository.
	for _, args := range [][]string{
		{"clone", "--quiet", "--depth", "1", "--single-branch", "--no-tags", "--no-checkout", "--filter=blob:none", "--", repo, dir},
		append([]string{"-C", dir, "sparse-checkout", "set", "--no-cone"}, effectFilePatterns...),
		{"-C", dir, "checkout", "--quiet"},
	} {
		if _, err := gitFetch(ctx, dir, args...); err != nil {
			return err
		}
	}
	commit, err := gitOutput(ctx, "-C", dir, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	return use(dir, commit)
}

func gitOutput(ctx context.Context, args ...string) (string, error) {
	return gitRun(ctx, "", args...)
}

// gitFetch runs git and stops it if the download passes effectFetchLimit.
func gitFetch(ctx context.Context, dir string, args ...string) (string, error) {
	return gitRun(ctx, dir, args...)
}

func gitRun(ctx context.Context, watch string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_LFS_SKIP_SMUDGE=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	why, out := &cappedBuf{}, &cappedBuf{}
	cmd.Stderr = why
	cmd.Stdout = out
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("git could not read the repository: %s", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	stop := func() {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	}
	tooBig := func() bool {
		if why.Over() || out.Over() {
			return true
		}
		if watch == "" {
			return false
		}
		n, err := fetchedSize(watch)
		return err == nil && n > effectFetchLimit
	}
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	var err error
wait:
	for {
		select {
		case err = <-done:
			break wait
		case <-tick.C:
			if tooBig() {
				stop()
				<-done
				return "", fmt.Errorf("the repository is too large to read")
			}
		case <-ctx.Done():
			stop()
			<-done
			return "", fmt.Errorf("git could not read the repository: %s", ctx.Err())
		}
	}
	if tooBig() {
		return "", fmt.Errorf("the repository is too large to read")
	}
	if err != nil {
		lines := strings.Split(strings.TrimSpace(why.String()), "\n")
		whyText := lines[len(lines)-1]
		if whyText == "" {
			whyText = err.Error()
		}
		return "", fmt.Errorf("git could not read the repository: %s", whyText)
	}
	return strings.TrimSpace(out.String()), nil
}

// cappedBuf keeps the start of a stream and notes when the rest was dropped.
type cappedBuf struct {
	mu   sync.Mutex
	b    strings.Builder
	over bool
}

func (c *cappedBuf) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if room := effectOutputLimit - c.b.Len(); room > 0 {
		if len(p) > room {
			c.b.Write(p[:room])
			c.over = true
		} else {
			c.b.Write(p)
		}
	} else if len(p) > 0 {
		c.over = true
	}
	return len(p), nil
}

func (c *cappedBuf) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.b.String()
}

func (c *cappedBuf) Over() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.over
}

// fetchedSize is the bytes a download has written so far.
func fetchedSize(dir string) (int64, error) {
	var n int64
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr == nil {
			n += info.Size()
		}
		return nil
	})
	return n, err
}

// repositoryEffects finds presets at the root, or under effects/ or
// examples/effects/, as <kind>/<name>/effect.toml.
func repositoryEffects(dir string) (root string, found []effect) {
	for _, sub := range []string{"", "effects", "examples/effects"} {
		root = filepath.Join(dir, sub)
		if found = installedEffects("", root); len(found) > 0 {
			return root, found
		}
	}
	return dir, nil
}

func inspectEffects(repo string) (effectOffer, error) {
	offer := effectOffer{Repo: repo, Plugins: []offeredEffect{}}
	parts := strings.Split(strings.TrimSuffix(strings.TrimRight(repo, "/"), ".git"), "/")
	offer.Name = parts[len(parts)-1]
	have := installedEffects(bundledEffectsDir(), userEffectsDir())
	err := cloneEffects(repo, func(dir, _ string) error {
		_, found := repositoryEffects(dir)
		for _, e := range found {
			o := offeredEffect{ID: e.id, Desc: effectLabel(e.name) + ". " + effectPlace(e)}
			for _, h := range have {
				if h.id == e.id || h.name == e.name {
					o.Bundled = h.bundled || knownEffect(h.kind, h.name)
					o.Installed = !o.Bundled
				}
			}
			// A folder already in use is taken even when the preset name differs.
			if regularDir(filepath.Join(bundledEffectsDir(), e.id)) {
				o.Bundled, o.Installed = true, false
			} else if regularDir(filepath.Join(userEffectsDir(), e.id)) {
				o.Installed = true
			}
			offer.Plugins = append(offer.Plugins, o)
		}
		return nil
	})
	return offer, err
}

// addEffects copies the chosen effects, and the companions they include, out
// of a repository.
func addEffects(repo string, ids []string) (buildReport, error) {
	report := newBuildReport()
	err := cloneEffects(repo, func(dir, commit string) error {
		root, found := repositoryEffects(dir)
		have := installedEffects(bundledEffectsDir(), userEffectsDir())
		added, adding := map[string]bool{}, map[string]bool{}
		var add func(id string) error
		add = func(id string) error {
			if added[id] {
				return nil
			}
			// Two effects that include each other could never be removed again.
			if adding[id] {
				return fmt.Errorf("it and its companions include each other")
			}
			adding[id] = true
			defer delete(adding, id)
			i := slices.IndexFunc(found, func(e effect) bool { return e.id == id })
			if i < 0 {
				return fmt.Errorf("the repository has no effect with that name")
			}
			e := found[i]
			// The copy already installed from this repository may be fetched
			// again, even when its preset uses a name Ryoku also knows.
			if !sameInstalledCopy(have, e, repo) {
				if h := findByName(have, e.name); h != nil && (h.bundled || knownEffect(h.kind, h.name)) {
					return fmt.Errorf("an effect named %s comes with Ryoku already", e.name)
				} else if h != nil && h.id != e.id {
					return fmt.Errorf("%s already uses the name %s", h.id, e.name)
				}
			}
			if err := effectSlotFree(e, repo); err != nil {
				return err
			}
			for _, inc := range e.include {
				rel, err := filepath.Rel(root, filepath.Dir(inc))
				if err != nil || rel == id {
					return fmt.Errorf("it includes something that is not an effect")
				}
				if err := add(filepath.ToSlash(rel)); err != nil {
					return fmt.Errorf("its companion %s: %w", rel, err)
				}
			}
			fmt.Fprintln(os.Stderr, "Adding "+id)
			if err := publishEffect(userEffectsDir(), id, func(staged string) error {
				if err := copyEffect(filepath.Dir(e.path), staged); err != nil {
					return err
				}
				return writeEffectReceipt(staged, repo, commit)
			}); err != nil {
				return err
			}
			// Marked only once the files are in place, so a later effect that
			// needs this one does not treat a failed copy as installed.
			added[id] = true
			return nil
		}
		for _, id := range ids {
			report.note(id, add(id))
		}
		return nil
	})
	return report, err
}

// effectSlotFree refuses to replace the effect already in that folder, unless
// it is the same preset from the same repository. Add publishes by folder, so
// a different preset in that folder would otherwise be erased, including one
// the saved settings still name.
func effectSlotFree(e effect, repo string) error {
	dir := filepath.Join(userEffectsDir(), e.id)
	_, folder, _ := strings.Cut(e.id, "/")
	current, err := readEffect(userEffectsDir(), e.kind, folder)
	receipt := readEffectReceipt(dir)
	same := err == nil && current.name == e.name && receipt != nil && receipt.Repo == repo
	// The package can ship this folder under another preset. A copy already
	// installed from this repository may still be fetched again.
	if regularDir(filepath.Join(bundledEffectsDir(), e.id)) && !same {
		return fmt.Errorf("%s comes with the window manager already", e.id)
	}
	if !regularDir(dir) || same {
		return nil
	}
	return fmt.Errorf("%s is already installed", e.id)
}

// sameInstalledCopy reports that this folder already holds the same preset
// from the same repository. The name check would otherwise refuse a refresh
// of a known preset that was added while the package did not ship it.
func sameInstalledCopy(have []effect, e effect, repo string) bool {
	h := findByName(have, e.name)
	if h == nil || h.bundled || h.id != e.id {
		return false
	}
	receipt := readEffectReceipt(filepath.Join(userEffectsDir(), e.id))
	return receipt != nil && receipt.Repo == repo
}

func findByName(effects []effect, name string) *effect {
	for i := range effects {
		if effects[i].name == name {
			return &effects[i]
		}
	}
	return nil
}

// copyEffect copies one effect's own files: plain files only, no previews, and
// nothing large enough to be anything but a shader.
func copyEffect(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		if !slices.Contains(effectFilePatterns, "*"+filepath.Ext(path)) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > effectFileLimit {
			return fmt.Errorf("%s is not a file an effect can use", rel)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), body, 0o644)
	})
}

// upstreamHeads remembers the newest commit seen in each repository effects
// were added from. Listing reads it, so only a check goes online.
func upstreamHeads(dir string) map[string]string {
	heads := map[string]string{}
	if b, err := os.ReadFile(filepath.Join(dir, "upstream.json")); err == nil {
		_ = json.Unmarshal(b, &heads)
	}
	return heads
}

// tracksRepository reports that this download is compared with the newest
// commit of the repository it came from. A known preset fetched from Ryoku's
// pinned source is compared with that pin instead.
func tracksRepository(e effect) bool {
	return e.receipt != nil && !isPinnedEffectCopy(e)
}

func isPinnedEffectCopy(e effect) bool {
	source, pinned := pinnedEffect(e.id)
	return pinned && e.id == e.kind+"/"+e.name && (e.receipt == nil || e.receipt.Repo == source.repo)
}

func checkEffectRepositories(dir string, effects []effect) error {
	heads := map[string]string{}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, e := range effects {
		if e.bundled || e.receipt == nil || heads[e.receipt.Repo] != "" || !tracksRepository(e) {
			continue
		}
		out, err := gitOutput(ctx, "ls-remote", "--exit-code", "--", e.receipt.Repo, "HEAD")
		if err != nil {
			return err
		}
		if fields := strings.Fields(out); len(fields) > 0 {
			heads[e.receipt.Repo] = fields[0]
		}
	}
	if len(heads) == 0 {
		return nil
	}
	b, err := json.MarshalIndent(heads, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(dir, "upstream.json"), b, 0o644)
}
