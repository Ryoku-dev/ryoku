package apprelease

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	i18n "ryoku-i18n"
)

// relInfo is the slice of a GitHub release this client needs: the tag it was cut
// from, the pacman version parsed off the package asset's filename, and the two
// asset filenames (the package and its checksum sidecar). Download URLs are not
// stored: they are rebuilt from the trusted download base, the repo, the tag and
// the asset name, so a compromised or overridden API can never redirect the
// install to bytes off some other host.
type relInfo struct {
	Tag      string `json:"tag"`
	Commit   string `json:"commit,omitempty"`
	Version  string `json:"version"`
	PkgAsset string `json:"pkgAsset"`
	ShaAsset string `json:"shaAsset"`
}

// asset is one release asset. Only its name is read; browser_download_url is
// deliberately ignored (see relInfo): trusting the API's own URL would let a
// stubbed or hijacked API point the download anywhere.
type asset struct {
	Name string `json:"name"`
}

// ghRelease is the subset of GitHub's release payload we read.
type ghRelease struct {
	TagName    string  `json:"tag_name"`
	Target     string  `json:"target_commitish"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []asset `json:"assets"`
}

var (
	tagRe    = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
	commitRe = regexp.MustCompile(`^[0-9a-f]{40}$`)
	pkgRelRe = regexp.MustCompile(`^[1-9][0-9]*$`)
)

// The prerelease line pages through the release list, newest first, a hundred
// releases a page. Each page is capped in bytes and has its own metadata
// timeout, and the walk stops after maxListPages, so a lookup is bounded.
const (
	maxListBytes = 16 << 20
	listPageSize = 100
	maxListPages = 10
)

func validTag(app App, tag string) bool {
	if app.Name == RyoManager.Name {
		return tagRe.MatchString(tag) && !tagAfter("v"+RyoManagerNativeVersion, tag)
	}
	if app.Name == Ryoni.Name {
		// The previous app's vX.Y.Z tags remain downloadable.
		version, ok := strings.CutPrefix(tag, "ryoni-")
		return ok && tagRe.MatchString(version)
	}
	return tagRe.MatchString(tag)
}

func validPkgrel(app App, pkgrel string) bool {
	if app.Name == Ryoport.Name || app.Name == RyoManager.Name || app.Name == Hikari.Name {
		return pkgrel == "1"
	}
	return pkgRelRe.MatchString(pkgrel)
}

// pkgVer strips the release prefix after validTag has checked the app's tag.
func pkgVer(tag string) string { return strings.TrimPrefix(strings.TrimPrefix(tag, "ryoni-"), "v") }

func pkgAssetName(app App, pkgver, pkgrel string) string {
	return app.Name + "-" + pkgver + "-" + pkgrel + "-" + wantArch + ".pkg.tar.zst"
}

func packageVersion(app App, pkgver, pkgrel string) string {
	version := pkgver + "-" + pkgrel
	if app.Epoch != "" {
		return app.Epoch + ":" + version
	}
	return version
}

// resolveAsset picks the single package asset matching the app and release tag.
func resolveAsset(app App, tag string, assets []asset) (name, version string, err error) {
	if !validTag(app, tag) {
		return "", "", fmt.Errorf("%s release tag %q does not match its release line", app.Name, tag)
	}
	pv := pkgVer(tag)
	prefix := app.Name + "-" + pv + "-"
	suffix := "-" + wantArch + ".pkg.tar.zst"
	var gotName, gotRel string
	for _, a := range assets {
		rest, ok := strings.CutPrefix(a.Name, prefix)
		if !ok {
			continue
		}
		rel, ok := strings.CutSuffix(rest, suffix)
		if !ok || !validPkgrel(app, rel) {
			continue
		}
		if gotName != "" {
			return "", "", fmt.Errorf("%s release %s offers more than one %s package asset", app.Name, tag, wantArch)
		}
		gotName, gotRel = a.Name, rel
	}
	if gotName == "" {
		return "", "", fmt.Errorf("%s release %s has no %s package asset for version %s", app.Name, tag, wantArch, pv)
	}
	return gotName, packageVersion(app, pv, gotRel), nil
}

// validRelInfo reports whether rel is internally consistent under the strict
// naming rules, so a cache entry -- which lives on disk and could have been
// tampered with -- is re-checked exactly like a freshly fetched release before
// it is ever trusted to build a download URL.
func validRelInfo(app App, rel relInfo) bool {
	if !validTag(app, rel.Tag) {
		return false
	}
	pv := pkgVer(rel.Tag)
	versionPrefix := pv + "-"
	if app.Epoch != "" {
		versionPrefix = app.Epoch + ":" + versionPrefix
	}
	rel_, ok := strings.CutPrefix(rel.Version, versionPrefix)
	if !ok || !validPkgrel(app, rel_) {
		return false
	}
	if rel.PkgAsset != pkgAssetName(app, pv, rel_) {
		return false
	}
	return rel.ShaAsset == rel.PkgAsset+".sha256"
}

// latestRelease resolves the newest release on the app's line, using the
// one-hour check cache unless fresh is requested. Each line keeps its own cache,
// so moving a box between lines never serves the other line's release.
func (c *Client) latestRelease(ctx context.Context, fresh bool) (relInfo, error) {
	cacheName := "latest.json"
	if c.app.Line != "" {
		cacheName = "latest-" + c.app.Line + ".json"
	}
	cachePath := filepath.Join(c.cacheDir, cacheName)

	if !fresh {
		if rel, ok := c.readCache(cachePath, true); ok {
			return rel, nil
		}
	}

	fetch := c.fetchLatest
	if c.app.Prerelease() {
		known, _ := c.readCache(cachePath, false)
		fetch = func(ctx context.Context) (relInfo, error) { return c.fetchNewestOnLine(ctx, known) }
	}
	rel, err := fetch(ctx)
	if err != nil {
		// Fall back to whatever we last saw, ignoring its age: a stale "latest"
		// beats pretending we could not tell. An install does so only when GitHub
		// is limiting requests; the download is still checked against its sha256.
		var limited *rateLimitError
		if !fresh || errors.As(err, &limited) {
			if rel, ok := c.readCache(cachePath, false); ok {
				return rel, nil
			}
		}
		return relInfo{}, err
	}

	c.writeCache(cachePath, rel)
	return rel, nil
}

// readCache returns the cached release, re-validated under the same strict rules
// as a fresh fetch (a cache file is on-disk state that could have been tampered
// with, so it is never trusted blindly). When freshOnly is set it is returned
// only while still within checkCacheTTL; otherwise any valid cached entry is
// accepted (the offline fallback). The read is bounded: the cache is a few short
// fields, so a bloated file is treated as corrupt.
func (c *Client) readCache(path string, freshOnly bool) (relInfo, bool) {
	st, err := os.Stat(path)
	if err != nil {
		return relInfo{}, false
	}
	if freshOnly && c.now().Sub(st.ModTime()) >= c.checkTTL {
		return relInfo{}, false
	}
	f, err := os.Open(path)
	if err != nil {
		return relInfo{}, false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxCacheBytes))
	if err != nil {
		return relInfo{}, false
	}
	var rel relInfo
	// Ignore old prerelease cache entries that predate the ancestry check.
	if json.Unmarshal(b, &rel) != nil || !validRelInfo(c.app, rel) || (c.app.Prerelease() && !commitRe.MatchString(rel.Commit)) {
		return relInfo{}, false
	}
	return rel, true
}

// writeCache atomically persists rel for the next check. Failure only costs a
// future lookup.
func (c *Client) writeCache(path string, rel relInfo) {
	b, err := json.Marshal(rel)
	if err != nil || os.MkdirAll(filepath.Dir(path), 0o755) != nil {
		return
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".latest-*.json")
	if err != nil {
		return
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	if file.Chmod(0o644) != nil {
		_ = file.Close()
		return
	}
	if _, err := file.Write(b); err != nil {
		_ = file.Close()
		return
	}
	if file.Sync() != nil || file.Close() != nil {
		_ = file.Close()
		return
	}
	_ = os.Rename(tmp, path)
}

// fetchLatest asks the GitHub API for the newest stable app release.
func (c *Client) fetchLatest(ctx context.Context) (relInfo, error) {
	var gr ghRelease
	if err := c.getJSON(ctx, "/releases/latest", maxMetaBytes, &gr); err != nil {
		return relInfo{}, err
	}
	if gr.Draft || gr.Prerelease {
		return relInfo{}, fmt.Errorf("%s release %q is a draft/prerelease, not a stable build", c.app.Name, gr.TagName)
	}
	return c.releaseInfo(gr)
}

// GitHub lists by date, so examine the greatest version first on each page.
// A stale source-only tag or a release cut from another branch must not mask
// a usable app build. Only a verified candidate can reach the download path.
// A prerelease proven on an earlier check (known) is not proven again: GitHub gives
// a whole household 60 anonymous requests an hour, and the proof costs two.
func (c *Client) fetchNewestOnLine(ctx context.Context, known relInfo) (relInfo, error) {
	var mainCommit struct {
		SHA string `json:"sha"`
	}
	for page := 1; page <= maxListPages; page++ {
		var list []ghRelease
		path := fmt.Sprintf("/releases?per_page=%d&page=%d", listPageSize, page)
		if err := c.getJSON(ctx, path, maxListBytes, &list); err != nil {
			return relInfo{}, err
		}
		var candidates []ghRelease
		for _, gr := range list {
			if gr.Draft || !validTag(c.app, gr.TagName) {
				continue
			}
			// Hikari promotes its prerelease in place. As in the package
			// builder, only a commit-pinned release at main can replace it.
			if !gr.Prerelease && (c.app.Name != Hikari.Name || !commitRe.MatchString(gr.Target)) {
				continue
			}
			candidates = append(candidates, gr)
		}
		sort.Slice(candidates, func(i, j int) bool { return tagAfter(candidates[i].TagName, candidates[j].TagName) })
		for _, gr := range candidates {
			rel, err := c.releaseInfo(gr)
			if err != nil {
				continue
			}
			if !gr.Prerelease {
				if mainCommit.SHA == "" {
					if err := c.getJSON(ctx, "/commits/main", maxListBytes, &mainCommit); err != nil {
						return relInfo{}, err
					}
					if !commitRe.MatchString(mainCommit.SHA) {
						return relInfo{}, fmt.Errorf("%s main has no valid commit", c.app.Repo)
					}
				}
				if gr.Target != mainCommit.SHA {
					continue
				}
			} else if known.Tag == rel.Tag && known.Version == rel.Version && (gr.Target == UnstableLine || gr.Target == known.Commit) {
				return known, nil
			}
			rel.Commit, err = c.branchCommit(ctx, gr)
			if err != nil {
				return relInfo{}, err
			}
			if rel.Commit == "" {
				continue
			}
			return rel, nil
		}
		if len(list) < listPageSize {
			break
		}
	}
	return relInfo{}, fmt.Errorf("%s lists no package release on the selected line", c.app.Repo)
}

// GitHub accepts either a branch or a commit as a release target, but the
// target alone says nothing about the tag. Resolve the tag in the official
// repository and prove that its commit is an ancestor of the app branch.
func (c *Client) branchCommit(ctx context.Context, gr ghRelease) (string, error) {
	if c.Repo != c.app.Repo || gr.Target != UnstableLine && !commitRe.MatchString(gr.Target) {
		return "", nil
	}
	var commit struct {
		SHA string `json:"sha"`
	}
	if err := c.getJSON(ctx, "/commits/"+gr.TagName, maxListBytes, &commit); err != nil {
		return "", err
	}
	if !commitRe.MatchString(commit.SHA) || gr.Target != UnstableLine && gr.Target != commit.SHA {
		return "", nil
	}
	var comparison struct {
		Status string `json:"status"`
		Base   struct {
			SHA string `json:"sha"`
		} `json:"base_commit"`
		MergeBase struct {
			SHA string `json:"sha"`
		} `json:"merge_base_commit"`
	}
	// Page two keeps the comparison metadata without the first page's file diffs.
	path := "/compare/" + commit.SHA + "..." + UnstableLine + "?per_page=1&page=2"
	if err := c.getJSON(ctx, path, maxMetaBytes, &comparison); err != nil {
		return "", err
	}
	if (comparison.Status != "ahead" && comparison.Status != "identical") || comparison.Base.SHA != commit.SHA || comparison.MergeBase.SHA != commit.SHA {
		return "", nil
	}
	return commit.SHA, nil
}

// tagAfter orders two validated vX.Y.Z tags numerically.
func tagAfter(a, b string) bool {
	pa, pb := strings.Split(pkgVer(a), "."), strings.Split(pkgVer(b), ".")
	for i := range pa {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x > y
		}
	}
	return false
}

// rateLimitError is GitHub refusing anonymous requests from this address for a
// while. It names the wait, since a bare "403 Forbidden" reads as a lockout.
type rateLimitError struct{ wait time.Duration }

func (e *rateLimitError) Error() string {
	minutes := int((e.wait + time.Minute - 1) / time.Minute)
	if minutes <= 1 {
		return i18n.T("GitHub is limiting requests from this network. Try again in a minute.")
	}
	return i18n.Tf("GitHub is limiting requests from this network. Try again in %d minutes.", minutes)
}

// rateLimited reads GitHub's two refusals: the hourly allowance used up, and a
// burst it asks to slow down. Any other 403 stays an ordinary failure.
func rateLimited(resp *http.Response, now time.Time) *rateLimitError {
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusTooManyRequests {
		return nil
	}
	if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds >= 0 {
		return &rateLimitError{wait: min(time.Duration(seconds)*time.Second, time.Hour)}
	}
	if resp.Header.Get("X-RateLimit-Remaining") == "0" {
		reset, _ := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64)
		return &rateLimitError{wait: min(max(time.Unix(reset, 0).Sub(now), 0), time.Hour)}
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return &rateLimitError{}
	}
	return nil
}

// getJSON decodes one bounded GitHub API response for the app's repo.
func (c *Client) getJSON(ctx context.Context, path string, limit int64, into any) error {
	ctx, cancel := context.WithTimeout(ctx, metadataTimeout)
	defer cancel()

	url := strings.TrimSuffix(c.APIBase, "/") + "/repos/" + c.Repo + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	// GitHub 403s an API request with no User-Agent; the media type pins the
	// response shape.
	req.Header.Set("User-Agent", "ryoku-cli")
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if limited := rateLimited(resp, c.now()); limited != nil {
		return limited
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s release lookup: GitHub returned %s", c.app.Name, resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, limit)).Decode(into); err != nil {
		return fmt.Errorf("%s release lookup: %w", c.app.Name, err)
	}
	return nil
}

// releaseInfo checks one release against the line's tag and asset contract.
func (c *Client) releaseInfo(gr ghRelease) (relInfo, error) {
	if !validTag(c.app, gr.TagName) {
		return relInfo{}, fmt.Errorf("%s release tag %q does not match its release line", c.app.Name, gr.TagName)
	}

	name, ver, err := resolveAsset(c.app, gr.TagName, gr.Assets)
	if err != nil {
		return relInfo{}, err
	}
	sha := name + ".sha256"
	if !hasAsset(gr.Assets, sha) {
		return relInfo{}, fmt.Errorf("%s release %s is missing the checksum asset %s", c.app.Name, gr.TagName, sha)
	}
	rel := relInfo{Tag: gr.TagName, Version: ver, PkgAsset: name, ShaAsset: sha}
	if !validRelInfo(c.app, rel) {
		return relInfo{}, fmt.Errorf("%s release %s produced an inconsistent asset set", c.app.Name, gr.TagName)
	}
	return rel, nil
}

// hasAsset reports whether an asset with exactly this name is present.
func hasAsset(assets []asset, name string) bool {
	for _, a := range assets {
		if a.Name == name {
			return true
		}
	}
	return false
}

// assetURL is the download URL for one asset, built only from the trusted
// download base, the repo, the tag and the asset name. It never comes from the
// API payload, so the origin of an install can only ever be the release path of
// the configured repo on the configured (GitHub) host.
func (c *Client) assetURL(rel relInfo, name string) string {
	return strings.TrimSuffix(c.DownloadBase, "/") + "/" + c.Repo + "/releases/download/" + rel.Tag + "/" + name
}
