package vault

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	pointerBegin    = "<!-- ryoku-vault:begin -->"
	pointerEnd      = "<!-- ryoku-vault:end -->"
	oldPointerBegin = "<!-- ryoku-rashin:begin -->"
	oldPointerEnd   = "<!-- ryoku-rashin:end -->"
)

// skillNames are the folders under skills/ that the desktop package ships.
var skillNames = []string{"ryoku", "ryoku-styles", "ryoku-cleanup"}

func pointerBlock() string {
	return pointerBegin + `
## Ryoku vault

This machine's maintained map lives at ` + "`" + Path() + "/`" + `.
Read ` + "`AGENTS.md`" + ` there before searching for config paths. Keep durable notes in
the vault's ` + "`memory/`" + ` and dated work in its ` + "`journal/YYYY-MM-DD.md`" + `; these are
vault folders, not this agent's own memory store. The linked ` + "`ryoku`" + ` skill
is the desktop change contract; ` + "`ryoku-styles`" + ` is the one for drawing UI in
Ryoku's four styles. Rashin is optional and the vault does not depend on it.
` + pointerEnd
}

type harnessTarget struct {
	parent string
	file   string
	skills string
}

func harnessTargets() []harnessTarget {
	h := home()
	return []harnessTarget{
		{filepath.Join(h, ".claude"), filepath.Join(h, ".claude", "CLAUDE.md"), filepath.Join(h, ".claude", "skills")},
		{filepath.Join(h, ".codex"), filepath.Join(h, ".codex", "AGENTS.md"), filepath.Join(h, ".codex", "skills")},
		{filepath.Join(sysConfigHome(), "opencode"), filepath.Join(sysConfigHome(), "opencode", "AGENTS.md"), ""},
		{filepath.Join(h, ".omp", "agent"), filepath.Join(h, ".omp", "agent", "AGENTS.md"), filepath.Join(h, ".omp", "agent", "skills")},
	}
}

type skillTarget struct{ parent, link, skill string }

func skillTargets() []skillTarget {
	h := home()
	ryoni := filepath.Join(h, ".omp", "profiles", "ryoni", "agent")
	dirs := []harnessTarget{
		{parent: filepath.Join(h, ".agents"), skills: filepath.Join(h, ".agents", "skills")},
		{parent: filepath.Join(h, ".hermes"), skills: filepath.Join(h, ".hermes", "skills")},
		// the OMP profile Ryoni runs its chats in, once Ryoni has made it
		{parent: ryoni, skills: filepath.Join(ryoni, "skills")},
	}
	var out []skillTarget
	for _, dir := range append(dirs, harnessTargets()...) {
		if dir.skills == "" {
			continue
		}
		for _, name := range skillNames {
			out = append(out, skillTarget{dir.parent, filepath.Join(dir.skills, name), name})
		}
	}
	return out
}

func sysConfigHome() string {
	if value := os.Getenv("XDG_CONFIG_HOME"); value != "" {
		return value
	}
	return filepath.Join(home(), ".config")
}

func Wire() error {
	if err := Ensure(); err != nil {
		return err
	}
	var first error
	for _, target := range harnessTargets() {
		if !isDir(target.parent) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target.file), 0o755); err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		doc := removeBlock(readFile(target.file), oldPointerBegin, oldPointerEnd)
		doc = upsertPointer(doc)
		if err := atomicWrite(target.file, []byte(doc), 0o644); err != nil && first == nil {
			first = err
		}
	}
	for _, target := range skillTargets() {
		source := sourceDir(filepath.Join("skills", target.skill))
		if source == "" || !isDir(target.parent) {
			continue
		}
		if err := linkSkill(target.link, source); err != nil && first == nil {
			first = err
		}
	}
	if first != nil {
		return first
	}
	if err := os.Remove(OptOutPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func Unwire() error {
	var first error
	for _, target := range harnessTargets() {
		doc := readFile(target.file)
		if doc != "" {
			doc = removeBlock(doc, pointerBegin, pointerEnd)
			doc = removeBlock(doc, oldPointerBegin, oldPointerEnd)
			if err := atomicWrite(target.file, []byte(doc), 0o644); err != nil && first == nil {
				first = err
			}
		}
	}
	for _, target := range skillTargets() {
		if ownsSkillLink(target.link) {
			if err := os.Remove(target.link); err != nil && !errors.Is(err, os.ErrNotExist) && first == nil {
				first = err
			}
		}
	}
	if err := atomicWrite(OptOutPath(), []byte("unwired\n"), 0o644); err != nil && first == nil {
		first = err
	}
	return first
}

func IsOptedOut() bool {
	return fileExists(OptOutPath())
}

func Wired() bool {
	for _, target := range harnessTargets() {
		if !isDir(target.parent) {
			continue
		}
		doc := readFile(target.file)
		if !strings.Contains(doc, pointerBlock()) || strings.Contains(doc, oldPointerBegin) {
			return false
		}
	}
	for _, target := range skillTargets() {
		source := sourceDir(filepath.Join("skills", target.skill))
		if source != "" && isDir(target.parent) && !skillLinkPointsTo(target.link, source) {
			return false
		}
	}
	return true
}

func skillLinkPointsTo(link, source string) bool {
	target, err := os.Readlink(link)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(link), target)
	}
	return filepath.Clean(target) == filepath.Clean(source)
}

func upsertPointer(doc string) string {
	doc = removeBlock(doc, oldPointerBegin, oldPointerEnd)
	begin := strings.Index(doc, pointerBegin)
	end := strings.Index(doc, pointerEnd)
	if begin >= 0 && end > begin {
		return doc[:begin] + pointerBlock() + doc[end+len(pointerEnd):]
	}
	if strings.TrimSpace(doc) == "" {
		return pointerBlock() + "\n"
	}
	return strings.TrimRight(doc, "\n") + "\n\n" + pointerBlock() + "\n"
}

func removeBlock(doc, beginMark, endMark string) string {
	for {
		begin := strings.Index(doc, beginMark)
		end := strings.Index(doc, endMark)
		if begin < 0 || end <= begin {
			return doc
		}
		before := strings.TrimRight(doc[:begin], "\n")
		after := strings.TrimLeft(doc[end+len(endMark):], "\n")
		switch {
		case before == "":
			doc = after
		case after == "":
			doc = before + "\n"
		default:
			doc = before + "\n\n" + after
		}
	}
}

func linkSkill(link, source string) error {
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return err
	}
	if info, err := os.Lstat(link); err == nil {
		if info.Mode()&os.ModeSymlink == 0 || !ownsSkillLink(link) {
			return nil
		}
		current, _ := os.Readlink(link)
		if filepath.Clean(current) == filepath.Clean(source) {
			return nil
		}
		if err := os.Remove(link); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Symlink(source, link)
}

func ownsSkillLink(link string) bool {
	info, err := os.Lstat(link)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return false
	}
	target, err := os.Readlink(link)
	if err != nil {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(target))
	for _, name := range skillNames {
		if strings.HasSuffix(clean, "/ryoku/vault/skills/"+name) {
			return true
		}
	}
	// where Rashin 1 and the releases before it kept the one skill
	if strings.HasSuffix(clean, "/ryoku/rashin/skills/ryoku") ||
		strings.HasSuffix(clean, "/share/ryoku/skills/ryoku") {
		return true
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(link), target)
	}
	for _, line := range strings.Split(readFile(filepath.Join(target, "SKILL.md")), "\n") {
		if name, ok := strings.CutPrefix(line, "name:"); ok {
			return slices.Contains(skillNames, strings.TrimSpace(name))
		}
	}
	return false
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
