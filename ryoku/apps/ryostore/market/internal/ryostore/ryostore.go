// Package ryostore talks to the Ryoku store's data plane without invoking a shell.
package ryostore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

type Catalog struct {
	GeneratedAt   string     `json:"generatedAt"`
	Revision      string     `json:"revision,omitempty"`
	WindowManager string     `json:"windowManager,omitempty"`
	Offline       bool       `json:"offline"`
	Categories    []Category `json:"categories"`
	Items         []Item     `json:"items"`
	Machine       Machine    `json:"machine"`
}
type Machine struct {
	MemoryGB int    `json:"memoryGB"`
	Graphics string `json:"graphics"`
	Modest   bool   `json:"modest"`
}
type Category struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Group          string `json:"group"`
	Description    string `json:"description"`
	Count          int    `json:"count"`
	InstalledCount int    `json:"installedCount"`
	Offline        bool   `json:"offline,omitempty"`
	CachedAt       string `json:"cachedAt,omitempty"`
	Error          string `json:"error,omitempty"`
}
type Item struct {
	MarketPart              string                   `json:"-"`
	MarketReadOnly          bool                     `json:"-"`
	MarketWholeDesktop      bool                     `json:"-"`
	ID                      string                   `json:"id"`
	Category                string                   `json:"category"`
	Source                  string                   `json:"source"`
	SourceName              string                   `json:"sourceName"`
	UserSource              bool                     `json:"userSource"`
	Official                bool                     `json:"official"`
	UpstreamTracked         bool                     `json:"upstreamTracked"`
	InstalledFrom           string                   `json:"installedFrom,omitempty"`
	Name                    string                   `json:"name"`
	Summary                 string                   `json:"summary,omitempty"`
	Description             string                   `json:"description,omitempty"`
	Art                     string                   `json:"art,omitempty"`
	ArtRaw                  string                   `json:"artRaw,omitempty"`
	Author                  string                   `json:"author,omitempty"`
	Version                 string                   `json:"version,omitempty"`
	Manifest                string                   `json:"manifest,omitempty"`
	ManifestSHA256          string                   `json:"manifestSha256,omitempty"`
	InstalledVersion        string                   `json:"installedVersion,omitempty"`
	Compatibility           string                   `json:"compatibility,omitempty"`
	DownloadPauseReason     string                   `json:"downloadPauseReason,omitempty"`
	Accent                  string                   `json:"accent,omitempty"`
	Initials                string                   `json:"initials,omitempty"`
	Surface                 string                   `json:"surface,omitempty"`
	Upstream                string                   `json:"upstream,omitempty"`
	Discord                 string                   `json:"discord,omitempty"`
	Screenshots             []string                 `json:"screenshots,omitempty"`
	Previews                []ComponentPreview       `json:"previews,omitempty"`
	Tags                    []string                 `json:"tags,omitempty"`
	Kind                    string                   `json:"kind,omitempty"`
	License                 string                   `json:"license,omitempty"`
	Stars                   int                      `json:"stars,omitempty"`
	VerificationStatus      string                   `json:"verificationStatus,omitempty"`
	ListedAt                string                   `json:"listedAt,omitempty"`
	Installed               bool                     `json:"installed"`
	Active                  bool                     `json:"active"`
	Enabled                 bool                     `json:"enabled"`
	InstalledCount          int                      `json:"installedCount"`
	TotalCount              int                      `json:"totalCount"`
	UpdateAvailable         bool                     `json:"updateAvailable"`
	DownloadPaused          bool                     `json:"downloadPaused"`
	RequiredWindowManager   string                   `json:"requiredWindowManager,omitempty"`
	RequiredPackageManagers []string                 `json:"requiredPackageManagers,omitempty"`
	Unavailable             bool                     `json:"unavailable"`
	UnavailableEdition      bool                     `json:"unavailableEdition,omitempty"`
	UnavailableReason       string                   `json:"unavailableReason,omitempty"`
	HasSettings             bool                     `json:"hasSettings,omitempty"`
	Metadata                map[string]any           `json:"metadata,omitempty"`
	Provides                map[string][]string      `json:"provides,omitempty"`
	Settings                *ShellSettings           `json:"settings,omitempty"`
	PartGates               []PartGate               `json:"partGates,omitempty"`
	Parts                   map[string]PartSummary   `json:"parts,omitempty"`
	Widgets                 map[string][]WidgetLabel `json:"widgets,omitempty"`
	InstalledParts          []string                 `json:"installedParts,omitempty"`
	NotRecommended          bool                     `json:"notRecommended,omitempty"`
}
type ComponentPreview struct {
	Kind        string   `json:"kind"`
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Screenshots []string `json:"screenshots"`
}
type ShellSettings struct {
	IPC              string   `json:"ipc"`
	Call             string   `json:"call"`
	Args             []string `json:"args"`
	HubEditor        string   `json:"hubEditor"`
	RequiresSubshell bool     `json:"requiresSubshell,omitempty"`
}
type PartGate struct {
	Kind                  string `json:"kind"`
	ID                    string `json:"id"`
	RequiredWindowManager string `json:"requiredWindowManager"`
	Unavailable           bool   `json:"unavailable"`
	UnavailableReason     string `json:"unavailableReason,omitempty"`
}
type PartSummary struct {
	Bytes int64  `json:"bytes"`
	Files int    `json:"files"`
	Name  string `json:"name"`
}
type WidgetLabel struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Icon  string `json:"icon"`
}
type Source struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	URL         string   `json:"url"`
	Official    bool     `json:"official"`
	Enabled     bool     `json:"enabled"`
	Status      string   `json:"status"`
	Error       string   `json:"error,omitempty"`
	Description string   `json:"description,omitempty"`
	Homepage    string   `json:"homepage,omitempty"`
	Added       string   `json:"added,omitempty"`
	Items       *int     `json:"items,omitempty"`
	Categories  []string `json:"categories,omitempty"`
	Installed   int      `json:"installed"`
	Note        string   `json:"note,omitempty"`
}
type SourceList struct {
	Schema  int      `json:"schema"`
	Sources []Source `json:"sources"`
}
type SourceRemoval struct {
	ID        string `json:"id"`
	Removed   bool   `json:"removed"`
	Installed int    `json:"installed"`
	Note      string `json:"note,omitempty"`
}

// Client uses Executable as a program path, never as a shell command. An empty
// path resolves ryostore through PATH. Methods are safe for concurrent use.
type Client struct{ Executable string }

func New(executable string) *Client { return &Client{Executable: executable} }

// CommandError retains both the underlying exit error and the CLI's diagnostics.
type CommandError struct {
	Args   []string
	Stderr string
	Err    error
}

func (e *CommandError) Error() string {
	if e.Stderr != "" {
		return fmt.Sprintf("ryostore %s: %v: %s", strings.Join(e.Args, " "), e.Err, e.Stderr)
	}
	return fmt.Sprintf("ryostore %s: %v", strings.Join(e.Args, " "), e.Err)
}
func (e *CommandError) Unwrap() error { return e.Err }

func (c *Client) run(ctx context.Context, args ...string) ([]byte, error) {
	program := c.Executable
	if program == "" {
		program = "ryostore"
	}
	cmd := exec.CommandContext(ctx, program, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return nil, &CommandError{Args: args, Stderr: strings.TrimSpace(stderr.String()), Err: err}
	}
	return out, nil
}
func (c *Client) json(ctx context.Context, target any, args ...string) error {
	out, err := c.run(ctx, args...)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(out))
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("ryostore %s: invalid JSON: %w", strings.Join(args, " "), err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("ryostore %s: unexpected extra JSON value", strings.Join(args, " "))
		}
		return fmt.Errorf("ryostore %s: invalid trailing JSON: %w", strings.Join(args, " "), err)
	}
	return nil
}

// Catalog reads the cached catalogue, or rebuilds it when refresh is true.
// A nonempty category asks the CLI for that category's live catalogue.
func (c *Client) Catalog(ctx context.Context, refresh bool, category string) (Catalog, error) {
	args := []string{"catalog"}
	if refresh {
		args = append(args, "--refresh")
	}
	if category != "" {
		args = append(args, "--category", category)
	}
	var result Catalog
	err := c.json(ctx, &result, args...)
	return result, err
}

// ItemRef identifies a product across stores; source may be empty when removal
// should let ryostore resolve the owning receipt.
type ItemRef struct{ Category, ID, Source string }

func itemArgs(action string, item ItemRef, parts []string) []string {
	args := []string{action, item.Category, item.ID}
	if item.Source != "" && item.Source != "ryostore" && item.Source != "ryostore-revamped" {
		args = append(args, "--source", item.Source)
	}
	for _, part := range parts {
		args = append(args, "--part", part)
	}
	return args
}
func (c *Client) Install(ctx context.Context, item ItemRef, parts []string) error {
	_, err := c.run(ctx, itemArgs("install", item, parts)...)
	return err
}
func (c *Client) Remove(ctx context.Context, item ItemRef, parts []string) error {
	_, err := c.run(ctx, itemArgs("remove", item, parts)...)
	return err
}
func (c *Client) Sources(ctx context.Context) (SourceList, error) {
	var result SourceList
	err := c.json(ctx, &result, "sources", "list", "--json")
	return result, err
}
func (c *Client) AddSource(ctx context.Context, url, name string) (Source, error) {
	args := []string{"sources", "add", url}
	if name != "" {
		args = append(args, "--name", name)
	}
	var result Source
	err := c.json(ctx, &result, args...)
	return result, err
}
func (c *Client) RemoveSource(ctx context.Context, id string) (SourceRemoval, error) {
	var result SourceRemoval
	err := c.json(ctx, &result, "sources", "remove", id)
	return result, err
}
func (c *Client) SetSourceEnabled(ctx context.Context, id string, enabled bool) (Source, error) {
	action := "disable"
	if enabled {
		action = "enable"
	}
	var result Source
	err := c.json(ctx, &result, "sources", action, id)
	return result, err
}
