// The rice provider installs looks people sent to the Store. Applying, editing
// and exporting one stays with the wallpaper picker.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type riceProvider struct {
	cache      *Cache
	activePath string
}

func newRiceProvider(cache *Cache) riceProvider {
	return riceProvider{cache: cache, activePath: filepath.Join(configHome(), "ryoku", "rices", ".active")}
}

func (riceProvider) Category() Category {
	return Category{
		ID:          "rices",
		Name:        "Rices",
		Group:       "wear",
		Description: "Whole looks people shared: wallpaper, colours, bar and widgets.",
	}
}

func (p riceProvider) Load(ctx context.Context, refresh bool) ([]Item, SourceState, error) {
	entries, state, err := loadProductRegistry(ctx, p.cache, "rices", refresh)
	if productRegistryAbsent(err) {
		return nil, SourceState{}, nil
	}
	if err != nil {
		return nil, state, err
	}
	active, _ := os.ReadFile(p.activePath)
	items := make([]Item, 0, len(entries))
	for _, entry := range entries {
		item, err := productEntryItem(p.cache.base, "rices", entry)
		if err != nil {
			return nil, state, err
		}
		item.Active = item.Installed && entry.ID == strings.TrimSpace(string(active))
		items = append(items, item)
	}
	return items, state, nil
}

func (p riceProvider) Install(ctx context.Context, id string) error {
	entries, _, err := loadProductRegistry(ctx, p.cache, "rices", false)
	if err != nil {
		return err
	}
	entry, err := findProductEntry(entries, id)
	if err != nil {
		return err
	}
	if err := keepOwnRice(id); err != nil {
		return err
	}
	return installProduct(ctx, p.cache, "rices", entry)
}

// keepOwnRice refuses to install over the reader's own work: rices are edited
// in place, so a folder by this name can be theirs.
func keepOwnRice(id string) error {
	dst, _, err := productDestination("rices", id)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(dst); err != nil {
		return nil
	}
	receipt, err := readReceipt("rices", id)
	if os.IsNotExist(err) {
		return fmt.Errorf("you already have a rice called %s: rename or delete yours first", id)
	}
	if err == nil && verifyInstalledReceipt(dst, receipt) != nil {
		return fmt.Errorf("you changed %s after installing it: save yours under another name, remove this one, then install it again", id)
	}
	return nil
}
