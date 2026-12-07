package bot

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"ryoku/oni/wire"
)

// A bot's skills are folders under skills/, each with a SKILL.md and what
// it uses. The preamble carries the ones switched on. Adding a skill
// copies a folder the person names; links, secret-looking files and
// anything over the size bound stay out, so a skill never reaches back
// outside the bot's folder.

// skillFiles bounds the files of one skill.
const skillFiles = 200

// skillAbout is the description a SKILL.md gives: its front matter's
// description, else its first paragraph.
func skillAbout(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if rest, ok := strings.CutPrefix(text, "---\n"); ok {
		if front, body, ok := strings.Cut(rest, "\n---"); ok {
			for _, line := range strings.Split(front, "\n") {
				if v, ok := strings.CutPrefix(line, "description:"); ok {
					return oneLine(strings.Trim(strings.TrimSpace(v), `"'`), 200)
				}
			}
			text = body
		}
	}
	return about(text)
}

// skillName is a clean folder name for a skill: lower-case letters, digits
// and dashes.
func skillName(name string) (string, error) {
	var sb strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			sb.WriteRune(r)
			dash = false
		case r == '-' || r == '_' || r == ' ' || r == '.':
			if !dash && sb.Len() > 0 {
				sb.WriteByte('-')
				dash = true
			}
		}
	}
	out := strings.Trim(sb.String(), "-")
	if out == "" || len(out) > 64 {
		return "", invalid("A skill's name is up to 64 letters, digits and dashes.")
	}
	return out, nil
}

// skillList reads bot rec's skills, by name.
func (b *Bots) skillList(rec wire.Bot) []wire.BotSkill {
	out := []wire.BotSkill{}
	entries, err := os.ReadDir(b.file(rec.ID, dirSkills))
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(b.file(rec.ID, dirSkills), e.Name())
		text := readText(filepath.Join(dir, "SKILL.md"))
		if strings.TrimSpace(text) == "" {
			continue
		}
		var size int64
		_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				if info, err := d.Info(); err == nil {
					size += info.Size()
				}
			}
			return nil
		})
		out = append(out, wire.BotSkill{Name: e.Name(), About: skillAbout(text), Enabled: !slices.Contains(rec.SkillsOff, e.Name()), Bytes: size})
	}
	return out
}

// Skills lists bot id's skills.
func (b *Bots) Skills(id string) (wire.BotSkillListResult, error) {
	rec, err := b.load(id)
	if err != nil {
		return wire.BotSkillListResult{}, err
	}
	return wire.BotSkillListResult{Skills: b.skillList(rec)}, nil
}

// SetSkill switches one of a bot's skills on or off.
func (b *Bots) SetSkill(args wire.BotSkillSetArgs) (wire.BotSkill, error) {
	b.mu.Lock()
	rec, err := b.load(args.ID)
	if err != nil {
		b.mu.Unlock()
		return wire.BotSkill{}, err
	}
	i := slices.IndexFunc(b.skillList(rec), func(s wire.BotSkill) bool { return s.Name == args.Name })
	if i < 0 {
		b.mu.Unlock()
		return wire.BotSkill{}, wire.NewError(wire.CodeNotFound, "That bot has no skill called "+args.Name+".")
	}
	rec.SkillsOff = slices.DeleteFunc(rec.SkillsOff, func(n string) bool { return n == args.Name })
	if !args.Enabled {
		rec.SkillsOff = append(rec.SkillsOff, args.Name)
		slices.Sort(rec.SkillsOff)
	}
	rec.Updated = b.now().UTC()
	err = b.save(rec)
	skill := b.skillList(rec)[i]
	b.mu.Unlock()
	if err != nil {
		return wire.BotSkill{}, err
	}
	b.changed(rec.ID)
	return skill, nil
}

// AddSkill copies the skill in folder args.Dir into bot args.ID's skills.
// The folder needs a SKILL.md; links, secret-looking files and folders
// whose names start with a dot are left out, and the copy must stay under
// 200 files and 1 MiB.
func (b *Bots) AddSkill(args wire.BotSkillAddArgs) (wire.BotSkill, error) {
	if !filepath.IsAbs(args.Dir) {
		return wire.BotSkill{}, invalid("Name the full path of the skill's folder.")
	}
	src := filepath.Clean(args.Dir)
	info, err := os.Lstat(src)
	if err != nil || !info.IsDir() {
		return wire.BotSkill{}, invalid(src + " is not a folder.")
	}
	skill, err := os.ReadFile(filepath.Join(src, "SKILL.md"))
	if err != nil || strings.TrimSpace(string(skill)) == "" {
		return wire.BotSkill{}, invalid(src + " has no SKILL.md, so it is not a skill.")
	}
	name := args.Name
	if strings.TrimSpace(name) == "" {
		name = filepath.Base(src)
	}
	if name, err = skillName(name); err != nil {
		return wire.BotSkill{}, err
	}
	var files int
	var size int64
	err = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if rel != "." && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && !secretFile(rel) {
			files++
			if fi, err := d.Info(); err == nil {
				size += fi.Size()
			}
		}
		if files > skillFiles || size > wire.BotSkillBytes {
			return fs.ErrInvalid
		}
		return nil
	})
	if err != nil {
		return wire.BotSkill{}, invalid("A skill is at most 200 files and 1 MiB; " + src + " is more, or could not be read.")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	rec, err := b.load(args.ID)
	if err != nil {
		return wire.BotSkill{}, err
	}
	if within(src, b.root) {
		return wire.BotSkill{}, invalid("Add a skill from outside Oni's bots folder.")
	}
	if len(b.skillList(rec)) >= wire.BotSkillsMax {
		return wire.BotSkill{}, invalid("A bot has at most 64 skills; remove one first.")
	}
	dst := filepath.Join(b.file(rec.ID, dirSkills), name)
	if _, err := os.Lstat(dst); err == nil {
		return wire.BotSkill{}, wire.NewError(wire.CodeBusy, "The bot already has a skill called "+name+"; remove it first or choose another name.")
	}
	skip := func(rel string, info os.FileInfo) bool {
		return strings.HasPrefix(filepath.Base(rel), ".") || secretFile(rel) || (!info.IsDir() && !info.Mode().IsRegular())
	}
	if _, err := copyTree(src, dst, skip, nil); err != nil {
		_ = os.RemoveAll(dst)
		return wire.BotSkill{}, wire.NewError(wire.CodeUnavailable, "Oni could not copy the skill.")
	}
	rec.SkillsOff = slices.DeleteFunc(rec.SkillsOff, func(n string) bool { return n == name })
	rec.Updated = b.now().UTC()
	if err := b.save(rec); err != nil {
		_ = os.RemoveAll(dst)
		return wire.BotSkill{}, err
	}
	go b.changed(rec.ID)
	for _, s := range b.skillList(rec) {
		if s.Name == name {
			return s, nil
		}
	}
	return wire.BotSkill{Name: name, Enabled: true}, nil
}

// RemoveSkill deletes one of a bot's skills.
func (b *Bots) RemoveSkill(ref wire.BotSkillRef) error {
	b.mu.Lock()
	rec, err := b.load(ref.ID)
	if err != nil {
		b.mu.Unlock()
		return err
	}
	if !slices.ContainsFunc(b.skillList(rec), func(s wire.BotSkill) bool { return s.Name == ref.Name }) {
		b.mu.Unlock()
		return wire.NewError(wire.CodeNotFound, "That bot has no skill called "+ref.Name+".")
	}
	if err := os.RemoveAll(filepath.Join(b.file(rec.ID, dirSkills), ref.Name)); err != nil {
		b.mu.Unlock()
		return wire.NewError(wire.CodeUnavailable, "Oni could not remove the skill.")
	}
	rec.SkillsOff = slices.DeleteFunc(rec.SkillsOff, func(n string) bool { return n == ref.Name })
	err = b.save(rec)
	b.mu.Unlock()
	if err == nil {
		b.changed(rec.ID)
	}
	return err
}
