package doctor

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"ryoku-cli/internal/sys"
)

// The package upgrade may have removed onid before doctor runs. Recover
// only files for which the adjacent Oni receipts prove the whole history.
// Never use a path supplied by a receipt or run an old checkout executable.
type oniClientEdit struct {
	relative string
	current  []byte
	original []byte
	absent   bool
	sides    []string
}

type oniReceipt struct {
	Harness string `json:"harness"`
	File    string `json:"file"`
	Part    string `json:"part"`
	Backup  string `json:"backup"`
	Absent  bool   `json:"absent"`
}

func oniClientEdits() ([]oniClientEdit, string) {
	var edits []oniClientEdit
	var review string
	for relative, harness := range map[string]string{
		".omp/agent/models.yml":  "omp",
		".pi/agent/models.json":  "pi",
		".codex/oni.config.toml": "codex",
		".codex/hooks.json":      "",
		".claude/settings.json":  "claude",
		".hermes/config.yaml":    "hermes",
	} {
		path := filepath.Join(sys.Home(), relative)
		var layers []string
		if harness != "" && sys.Exists(path+".oni-receipt") {
			layers = append(layers, ".oni-")
		}
		if (harness == "" || harness == "claude") && sys.Exists(path+".oni-hook-receipt") {
			layers = append(layers, ".oni-hook-")
		}
		if len(layers) == 0 {
			continue
		}
		edit := oniClientEdit{relative: relative}
		if !edit.load(path, harness, layers) {
			review = path
			continue
		}
		edits = append(edits, edit)
	}
	for _, relative := range []string{
		".omp/agent/skills/ryoku-oni/SKILL.md", ".omp/agent/extensions/ryoku-oni.ts",
		".pi/agent/skills/ryoku-oni/SKILL.md", ".pi/agent/extensions/ryoku-oni.ts",
		".codex/ryoku-oni/skill/SKILL.md", ".claude/skills/ryoku-oni/SKILL.md",
		".hermes/plugins/ryoku-oni/plugin.yaml", ".hermes/plugins/ryoku-oni/__init__.py",
		".hermes/plugins/ryoku-oni/skill/SKILL.md",
	} {
		path := filepath.Join(sys.Home(), relative)
		if !sys.Exists(path + ".ryoku-receipt") {
			continue
		}
		receipt, err := oniRead(path + ".ryoku-receipt")
		current, readErr := oniRead(path)
		first, _, _ := strings.Cut(string(receipt), "\n")
		if err != nil || readErr != nil || first != oniDigest(current) {
			review = path
			continue
		}
		edits = append(edits, oniClientEdit{relative: relative, current: current, absent: true, sides: []string{".ryoku-receipt"}})
	}
	return edits, review
}

// Claude can have both a prompt hook and a provider edit in settings.json.
// Walk backwards by file digest so either installation order is reversible.
func (e *oniClientEdit) load(path, harness string, layers []string) bool {
	current, err := oniRead(path)
	if err != nil {
		return false
	}
	e.current, e.original = current, current
	for len(layers) > 0 {
		match := -1
		for i, layer := range layers {
			data, err := oniRead(path + layer + "receipt")
			var receipt oniReceipt
			if err != nil || json.Unmarshal(data, &receipt) != nil || len(receipt.Part) != sha256.Size*2 {
				return false
			}
			if _, err := hex.DecodeString(receipt.Part); err != nil {
				return false
			}
			expected := harness
			if layer == ".oni-hook-" {
				expected = ""
			}
			if receipt.Harness != expected || receipt.File != oniDigest(e.original) {
				continue
			}
			match = i
			e.sides = append(e.sides, layer+"receipt")
			if receipt.Absent {
				e.absent = true
				return len(layers) == 1 && receipt.Backup == "" && !sys.Exists(path+layer+"backup")
			}
			e.original, err = oniRead(path + layer + "backup")
			if err != nil || receipt.Backup != oniDigest(e.original) {
				return false
			}
			e.sides = append(e.sides, layer+"backup")
			break
		}
		if match < 0 {
			return false
		}
		layers = append(layers[:match], layers[match+1:]...)
	}
	return true
}

func (e oniClientEdit) restore(dir string) error {
	path := filepath.Join(sys.Home(), e.relative)
	backup := filepath.Join(dir, "clients", e.relative)
	current, err := oniRead(path)
	if err != nil || !bytes.Equal(current, e.current) {
		return &os.PathError{Op: "verify", Path: path, Err: os.ErrInvalid}
	}
	if e.absent {
		if err := moveRetired(path, backup); err != nil {
			return err
		}
	} else {
		if err := sys.WriteFileAtomic(backup, string(current), 0600); err != nil {
			return err
		}
		if err := sys.WriteFileAtomic(path, string(e.original), 0600); err != nil {
			return err
		}
	}
	for _, suffix := range e.sides {
		if err := moveRetired(path+suffix, backup+suffix); err != nil {
			return err
		}
	}
	return nil
}
