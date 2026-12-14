package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// Only the subshell catalogue is browsable. Direct legacy operations still
// need their original registries, preserved on the old branch.
const (
	storeRepository     = "https://raw.githubusercontent.com/Ryoku-dev/ryostore"
	defaultCatalogBase  = storeRepository + "/main"
	unstableCatalogBase = storeRepository + "/unstable-dev"
	defaultExtrasBase   = storeRepository + "/old"
)

// onUnstable reports whether this machine follows a channel ahead of stable.
// Such a machine reads the Store's unstable branch, where every addition is
// tried before it reaches everyone. A variable so tests pick the channel.
var onUnstable = sync.OnceValue(func() bool {
	out, err := exec.Command("ryoku", "channel", "--json").Output()
	var channel struct {
		Channel string `json:"channel"`
		Stable  bool   `json:"stable"`
	}
	return err == nil && json.Unmarshal(out, &channel) == nil && channel.Channel != "" && !channel.Stable
})

func officialStoreName() string {
	if catalogBase() == unstableCatalogBase {
		return "Ryostore (unstable)"
	}
	return "Ryostore"
}

// The owner and repository are case insensitive on GitHub. Branches and
// paths in a fork are not aliases of an official catalogue.
func canonicalBase(raw string) string {
	base := strings.TrimRight(raw, "/")
	i := strings.LastIndexByte(base, '/')
	if i < 0 {
		return base
	}
	repo := strings.TrimSuffix(base[:i], "/refs/heads")
	switch base[i+1:] {
	case "main":
		if strings.EqualFold(repo, storeRepository) || strings.EqualFold(repo, storeRepository+"-revamped") {
			return defaultCatalogBase
		}
	case "unstable-dev":
		if strings.EqualFold(repo, storeRepository) {
			return unstableCatalogBase
		}
	case "old":
		if strings.EqualFold(repo, storeRepository) {
			return defaultExtrasBase
		}
	}
	return base
}

// extrasBaseOverride returns the environment source override, preferring the
// current RYOSTORE_BASE and falling back to the legacy RYOKU_EXTRAS_BASE.
func extrasBaseOverride() string {
	if b := os.Getenv("RYOSTORE_BASE"); b != "" {
		return b
	}
	return os.Getenv("RYOKU_EXTRAS_BASE")
}

func extrasBase() string {
	if b := extrasBaseOverride(); b != "" {
		return canonicalBase(b)
	}
	if b := configuredExtrasBase(); b != "" {
		return canonicalBase(b)
	}
	return defaultExtrasBase
}

// Keep existing v2 overrides separate. A custom classic mirror should never
// silently supply the shell code installed by the v2 provider.
func catalogBaseOverride() string {
	return os.Getenv("RYOSTORE_REVAMPED_BASE")
}

func catalogBase() string {
	if b := catalogBaseOverride(); b != "" {
		return canonicalBase(b)
	}
	if b := configuredCatalogBase(); b != "" {
		return canonicalBase(b)
	}
	if onUnstable() {
		return unstableCatalogBase
	}
	return defaultCatalogBase
}

// configuredExtrasBase reads a persistent source override from
// ${XDG_CONFIG_HOME:-~/.config}/ryoku/ryostore-base (one line: a base URL or a
// file:// path). It lets a dev checkout, fork, or mirror be selected without a
// session env var, which a long-running compositor may never have inherited.
func configuredExtrasBase() string {
	b, err := os.ReadFile(filepath.Join(configHome(), "ryoku", "ryostore-base"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func configuredCatalogBase() string {
	b, err := os.ReadFile(filepath.Join(configHome(), "ryoku", "ryostore-revamped-base"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// localBase reports whether a catalogue base is a file:// URL or plain local
// path and returns its root. Local bases let a checkout under test serve the
// catalogue straight off disk, with no network or CDN.
func localBase(base string) (string, bool) {
	if strings.HasPrefix(base, "file://") {
		return strings.TrimPrefix(base, "file://"), true
	}
	if base != "" && !strings.Contains(base, "://") {
		return filepath.Clean(base), true
	}
	return "", false
}

func xdgCacheHome() string {
	if b := os.Getenv("XDG_CACHE_HOME"); b != "" {
		return b
	}
	return filepath.Join(os.Getenv("HOME"), ".cache")
}

// extrasCacheDir is where fetched registries and assets are cached so the
// catalogue still renders offline: ${XDG_CACHE_HOME:-~/.cache}/ryoku/ryostore.
// An install that predates the ryostore rename keeps a cache under the old
// ryoku/extras path; `ryoku doctor` renames it across (reconcileRyostoreCache)
// so the archive survives the upgrade with no re-download. An explicit source
// override (RYOSTORE_BASE / ryostore-base) caches under a stable per-source
// subdirectory so a fork or local tree never serves its bytes as the default
// source's archive.
func extrasCacheDir() string {
	root := filepath.Join(xdgCacheHome(), "ryoku", "ryostore")
	if extrasBase() == defaultExtrasBase {
		return root
	}
	sum := sha256.Sum256([]byte(extrasBase()))
	return filepath.Join(root, "sources", hex.EncodeToString(sum[:8]))
}

// Neither the old main branch's v1 cache nor an existing revamped snapshot
// can establish what the new main branch is serving.
func catalogCacheDir() string {
	root := filepath.Join(xdgCacheHome(), "ryoku", "ryostore", "v2")
	if catalogBase() == defaultCatalogBase {
		return root
	}
	sum := sha256.Sum256([]byte(catalogBase()))
	return filepath.Join(root, "sources", hex.EncodeToString(sum[:8]))
}

func currentRyokuVersion() string {
	out, err := exec.Command("ryoku", "version").Output()
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(string(out)), "v")
}
