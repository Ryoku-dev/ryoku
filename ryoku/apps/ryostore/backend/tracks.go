package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// The catalogue's main branch carries tracks.json beside the old registries:
// each item's stable and unstable version, each pinned to the catalogue commit
// that serves its files. Released clients never read it.
const tracksSchema = 2

// tracks.json holds two full rows per item, so it outgrows the registries'
// maxBody at about 160 items.
const tracksMaxBody = 32 << 20

var trackCommitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

// trackedCatalogueRoot is the repository whose main branch holds tracks.json
// and whose commits serve pinned items. Only Ryoku's own catalogue: a fork's
// tracks would name Ryoku's commits. A chosen source is read as it is, even
// one naming Ryoku's branches. A variable so tests serve it from disk.
var trackedCatalogueRoot = func(base string) (string, bool) {
	chosen := catalogBaseOverride() != "" || configuredCatalogBase() != ""
	return storeRepository, !chosen && (base == defaultCatalogBase || base == unstableCatalogBase)
}

type catalogueTracks struct {
	Schema    int               `json:"schema"`
	Subshells []json.RawMessage `json:"subshells"`
	Rices     []json.RawMessage `json:"rices"`
}

type catalogueTrackItem struct {
	ID       string          `json:"id"`
	Stable   *catalogueTrack `json:"stable"`
	Unstable *catalogueTrack `json:"unstable"`
}

type catalogueTrack struct {
	Commit string                     `json:"commit"`
	Row    map[string]json.RawMessage `json:"row"`
}

// itemPin is where one listed item's files come from. unstable marks the
// unstable version offered to a stable machine, which has no stable one.
type itemPin struct {
	cache    *Cache
	unstable bool
}

// loadTrackedRegistry lists a category from tracks.json, picking each item's
// version by this machine's channel. ok is false when the file is missing,
// unreadable or of another schema: the caller reads the old registry instead.
func loadTrackedRegistry(ctx context.Context, cache *Cache, category string, refresh bool) ([]ProductEntry, SourceState, bool) {
	if cache == nil || cache.source != "" || (category != "subshells" && category != "rices") {
		return nil, SourceState{}, false
	}
	root, official := trackedCatalogueRoot(cache.base)
	if !official {
		return nil, SourceState{}, false
	}
	source := cache.tracksSource(root+"/main", refresh)
	if source == nil {
		return nil, SourceState{}, false
	}
	raw, state, err := source.Fetch(ctx, "tracks.json", refresh)
	var file catalogueTracks
	if err != nil || json.Unmarshal(raw, &file) != nil || file.Schema != tracksSchema {
		cache.setPins(category, nil, true)
		return nil, state, false
	}
	items := file.Subshells
	if category == "rices" {
		items = file.Rices
	}
	unstableMachine := onUnstable()
	entries := []ProductEntry{}
	pins := map[string]itemPin{}
	for _, raw := range items {
		var item catalogueTrackItem
		if json.Unmarshal(raw, &item) != nil {
			continue
		}
		entry, commit, unstable, err := trackedEntry(category, item, unstableMachine)
		if err != nil || pins[entry.Path].cache != nil {
			continue
		}
		pins[entry.Path] = itemPin{cache: cache.pinnedCache(root + "/" + commit), unstable: unstable}
		entries = append(entries, entry)
	}
	cache.setPins(category, pins, false)
	return entries, state, true
}

// trackedEntry picks the version this machine installs: its own track's when
// there is one, else the other. Only that track is checked, and a bad one
// drops the item, so a broken stable row never surfaces the unstable one.
func trackedEntry(category string, item catalogueTrackItem, unstableMachine bool) (ProductEntry, string, bool, error) {
	track, unstable := item.Stable, false
	if track == nil || unstableMachine && item.Unstable != nil {
		track, unstable = item.Unstable, !unstableMachine
	}
	if track == nil {
		return ProductEntry{}, "", false, fmt.Errorf("%s/%s: no track", category, item.ID)
	}
	entry, err := trackRow(category, item.ID, track)
	return entry, track.Commit, unstable, err
}

// trackRow reads one track's registry row, dropping fields this client does
// not know, in metadata and its resourceDelta too, then holds it to the same
// rules as an old registry row.
func trackRow(category, id string, track *catalogueTrack) (ProductEntry, error) {
	if !trackCommitPattern.MatchString(track.Commit) || track.Row == nil {
		return ProductEntry{}, fmt.Errorf("%s/%s: invalid track", category, id)
	}
	known := knownFields(track.Row, productEntryFields)
	var metadata map[string]json.RawMessage
	if json.Unmarshal(known["metadata"], &metadata) == nil && metadata != nil {
		metadata = knownFields(metadata, productMetadataFields)
		var delta map[string]json.RawMessage
		if json.Unmarshal(metadata["resourceDelta"], &delta) == nil && delta != nil {
			metadata["resourceDelta"], _ = json.Marshal(knownFields(delta, resourceDeltaFields))
		}
		known["metadata"], _ = json.Marshal(metadata)
	}
	data, err := json.Marshal(known)
	if err != nil {
		return ProductEntry{}, err
	}
	var entry ProductEntry
	if err := json.Unmarshal(data, &entry); err != nil {
		return ProductEntry{}, fmt.Errorf("%s/%s: %w", category, id, err)
	}
	if entry.ID != id || entry.Path != path.Join(category, id) {
		return ProductEntry{}, fmt.Errorf("%s/%s: non-canonical track row", category, id)
	}
	return entry, validateProductEntry(category, entry)
}

func knownFields(object map[string]json.RawMessage, fields map[string]bool) map[string]json.RawMessage {
	known := map[string]json.RawMessage{}
	for name, value := range object {
		if fields[name] {
			known[name] = value
		}
	}
	return known
}

// tracksSource is the cache tracks.json is read through. A file found missing
// is not asked for again until a refresh, so an old catalogue costs one
// request per process, not one per registry read. Taking the file off main
// turns tracks off everywhere; a network failure keeps the last copy.
func (c *Cache) tracksSource(base string, refresh bool) *Cache {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.noTracks && !refresh {
		return nil
	}
	if c.tracks == nil || c.tracks.base != base {
		c.tracks = &Cache{client: c.client, download: c.download, base: base, dir: c.dir, memo: map[string]memoEntry{}, dropGone: true, bodyLimit: tracksMaxBody}
	}
	return c.tracks
}

// sourceSaysGone is a live answer that a file does not exist, as opposed to
// a network failure, which still deserves the disk copy.
func sourceSaysGone(err error) bool {
	var status *HTTPStatusError
	return errors.As(err, &status) && status.Status == http.StatusNotFound || errors.Is(err, fs.ErrNotExist)
}

// forget drops rel from the memo and the disk archive.
func (c *Cache) forget(rel string) {
	c.mu.Lock()
	delete(c.memo, rel)
	c.mu.Unlock()
	_ = os.Remove(filepath.Join(c.dir, rel))
}

// pinnedCache serves one catalogue commit. Its files never change, so it has
// no fallback; it shares the parent's disk archive, whose copies are checked
// against the registry's hashes before use.
func (c *Cache) pinnedCache(base string) *Cache {
	c.mu.Lock()
	defer c.mu.Unlock()
	if pinned := c.pinned[base]; pinned != nil {
		return pinned
	}
	if c.pinned == nil {
		c.pinned = map[string]*Cache{}
	}
	pinned := &Cache{client: c.client, download: c.download, base: base, dir: c.dir, source: c.source, memo: map[string]memoEntry{}}
	c.pinned[base] = pinned
	return pinned
}

// setPins replaces one category's pins; missing records that tracks.json
// was not there.
func (c *Cache) setPins(category string, pins map[string]itemPin, missing bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.noTracks = missing
	for key := range c.pins {
		if strings.HasPrefix(key, category+"/") {
			delete(c.pins, key)
		}
	}
	if len(pins) > 0 && c.pins == nil {
		c.pins = map[string]itemPin{}
	}
	for key, pin := range pins {
		c.pins[key] = pin
	}
}

// pin is the pin of the item a catalogue path belongs to.
func (c *Cache) pin(rel string) (itemPin, bool) {
	if c == nil {
		return itemPin{}, false
	}
	parts := strings.SplitN(rel, "/", 3)
	if len(parts) < 3 {
		return itemPin{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	pin, ok := c.pins[parts[0]+"/"+parts[1]]
	return pin, ok
}

// route is the cache serving rel: the item's pinned commit, or c itself.
func (c *Cache) route(rel string) *Cache {
	if pin, ok := c.pin(rel); ok {
		return pin.cache
	}
	return c
}

// baseFor is the base an item's pictures resolve against.
func (c *Cache) baseFor(itemPath string) string {
	return c.route(itemPath + "/-").base
}
