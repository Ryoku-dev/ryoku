package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
)

// The CLI hook checks the Oni master switch and emits only static guidance;
// it must not read or forward Claude's prompt.
const claudeOniHookCommand = "ryoku-oni harness-hook claude"

var errClaudePublishAmbiguous = errors.New("Claude settings publication requires manual recovery")

func claudeConfigDir(home string) string {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return dir
	}
	return filepath.Join(home, ".claude")
}

func claudeSkillFile(home string) integrationFile {
	return integrationFile{filepath.Join(claudeConfigDir(home), "skills", "ryoku-oni", "SKILL.md"), oniSkill}
}

func claudeHookDefinition() map[string]any {
	return map[string]any{"hooks": []any{map[string]any{"type": "command", "command": claudeOniHookCommand}}}
}

func claudeHookGroupOwned(raw json.RawMessage) (bool, error) {
	var group map[string]any
	if err := json.Unmarshal(raw, &group); err != nil || group == nil {
		return false, errors.New("invalid Claude hook group")
	}
	if reflect.DeepEqual(group, claudeHookDefinition()) {
		return true, nil
	}
	if entries, ok := group["hooks"].([]any); ok {
		for _, entry := range entries {
			if hook, ok := entry.(map[string]any); ok && hook["command"] == claudeOniHookCommand {
				return false, errors.New("Claude Oni hook was modified; preserving it")
			}
		}
	}
	return false, nil
}

func parseClaudeSettings(data []byte, exists bool) (map[string]json.RawMessage, map[string]json.RawMessage, []json.RawMessage, error) {
	root := make(map[string]json.RawMessage)
	hooks := make(map[string]json.RawMessage)
	if exists {
		if err := json.Unmarshal(data, &root); err != nil || root == nil {
			return nil, nil, nil, errors.New("invalid Claude settings JSON; preserving it")
		}
	}
	if raw, ok := root["hooks"]; ok {
		if err := json.Unmarshal(raw, &hooks); err != nil || hooks == nil {
			return nil, nil, nil, errors.New("invalid Claude hooks object; preserving it")
		}
	}
	var groups []json.RawMessage
	if raw, ok := hooks["UserPromptSubmit"]; ok {
		if err := json.Unmarshal(raw, &groups); err != nil || groups == nil {
			return nil, nil, nil, errors.New("invalid Claude UserPromptSubmit hooks; preserving them")
		}
	}
	return root, hooks, groups, nil
}

func claudeHookState(home string) (bool, error) {
	path := filepath.Join(claudeConfigDir(home), "settings.json")
	data, exists, err := readIntegrationRegular(path)
	if err != nil {
		return false, err
	}
	_, _, groups, err := parseClaudeSettings(data, exists)
	if err != nil {
		return false, err
	}
	found := false
	for _, group := range groups {
		owned, err := claudeHookGroupOwned(group)
		if err != nil {
			return false, err
		}
		if owned && found {
			return false, errors.New("duplicate Claude Oni hooks; preserving them")
		}
		found = found || owned
	}
	return found, nil
}

// ClaudeIntegrationState reports whether both the current skill and hook are
// installed. The caller should report errors as conflicts or update requests.
func ClaudeIntegrationState(home string) (bool, error) {
	hook, err := claudeHookState(home)
	if err != nil {
		return false, err
	}
	skill, err := integrationCurrent(claudeSkillFile(home))
	return hook && skill, err
}

// SetClaudeIntegration connects or disconnects only the user's Oni skill and
// hook. The caller serializes changes with lockHarness and checks installation.
func SetClaudeIntegration(home string, connect bool) error {
	skill := claudeSkillFile(home)
	present, err := integrationState(skill)
	if err != nil {
		return err
	}
	if _, err = claudeHookState(home); err != nil {
		return err
	}
	if !connect {
		if err = setClaudeHook(home, false); err != nil {
			return err
		}
		if present {
			return removeIntegration(skill)
		}
		return nil
	}
	if err = installIntegration(skill, present); err != nil {
		return err
	}
	if err = setClaudeHook(home, true); err != nil {
		if errors.Is(err, errClaudePublishAmbiguous) {
			return err
		}
		if !present {
			owned, stateErr := integrationState(skill)
			if stateErr != nil {
				return errors.Join(err, stateErr)
			}
			if owned {
				if rollbackErr := removeIntegration(skill); rollbackErr != nil {
					return errors.Join(err, rollbackErr)
				}
			}
		}
		return err
	}
	return nil
}

func setClaudeHook(home string, connect bool) (result error) {
	path := filepath.Join(claudeConfigDir(home), "settings.json")
	// A disconnect of an absent configuration must not create directories.
	if !connect {
		present, err := claudeHookState(home)
		if err != nil || !present {
			return err
		}
	}
	dir, err := integrationDir(path, connect)
	if err != nil {
		return err
	}
	defer dir.Close()
	name := filepath.Base(path)
	original, info, err := integrationSnapshot(dir, name)
	exists := err == nil
	if err != nil && !errors.Is(err, syscall.ENOENT) {
		return err
	}
	root, hooks, groups, err := parseClaudeSettings(original, exists)
	if err != nil {
		return err
	}
	filtered := make([]json.RawMessage, 0, len(groups)+1)
	found := false
	for _, group := range groups {
		owned, err := claudeHookGroupOwned(group)
		if err != nil {
			return err
		}
		if owned {
			if found {
				return errors.New("duplicate Claude Oni hooks; preserving them")
			}
			found = true
			if !connect {
				continue
			}
		}
		filtered = append(filtered, group)
	}
	if found == connect {
		return nil
	}
	if exists {
		if err := integrationRejectACL(dir, name); err != nil {
			return fmt.Errorf("cannot safely update Claude settings %s: %w", path, err)
		}
	}
	if connect {
		raw, err := json.Marshal(claudeHookDefinition())
		if err != nil {
			return err
		}
		filtered = append(filtered, raw)
	}
	if len(filtered) == 0 {
		delete(hooks, "UserPromptSubmit")
	} else {
		hooks["UserPromptSubmit"], err = json.Marshal(filtered)
		if err != nil {
			return err
		}
	}
	if len(hooks) == 0 {
		delete(root, "hooks")
	} else {
		root["hooks"], err = json.Marshal(hooks)
		if err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	mode := os.FileMode(0600)
	if exists {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(fmt.Sprintf("/proc/self/fd/%d", dir.Fd()), ".ryoku-oni-claude-*")
	if err != nil {
		return err
	}
	tmpName := filepath.Base(tmp.Name())
	tmpPath := filepath.Join(filepath.Dir(path), tmpName)
	keepTmp := false
	published := false
	defer func() {
		if !keepTmp {
			if cleanupErr := syscall.Unlinkat(int(dir.Fd()), tmpName); cleanupErr != nil {
				if published {
					result = errors.Join(result, fmt.Errorf("%w: cannot remove displaced settings %s: %v", errClaudePublishAmbiguous, tmpPath, cleanupErr))
				} else {
					result = errors.Join(result, fmt.Errorf("cannot remove temporary Claude settings %s: %w", tmpPath, cleanupErr))
				}
			}
		}
	}()
	if err = tmp.Chmod(mode); err == nil {
		err = integrationRejectACL(dir, tmpName)
	}
	if err == nil {
		_, err = tmp.Write(data)
	}
	tmpInfo, statErr := tmp.Stat()
	err = errors.Join(err, statErr)
	err = errors.Join(err, tmp.Close())
	if err != nil {
		return err
	}
	prepared, preparedInfo, preparedErr := integrationSnapshot(dir, tmpName)
	if preparedErr != nil || !os.SameFile(tmpInfo, preparedInfo) || !bytes.Equal(data, prepared) {
		keepTmp = true
		return fmt.Errorf("temporary Claude settings changed before publishing; retained at %s for inspection: %v", tmpPath, preparedErr)
	}
	if err = integrationRejectACL(dir, tmpName); err != nil {
		return fmt.Errorf("cannot safely publish temporary Claude settings: %w", err)
	}
	if !exists {
		if err = integrationRename(dir, tmpName, name, 1); err != nil {
			return err
		}
		keepTmp = true
		published = true
		current, currentInfo, currentErr := integrationSnapshot(dir, name)
		if currentErr != nil || !os.SameFile(tmpInfo, currentInfo) || !bytes.Equal(data, current) {
			return fmt.Errorf("%w: published settings at %s changed during publication: %v", errClaudePublishAmbiguous, path, currentErr)
		}
		return nil
	}
	backup, err := os.CreateTemp(fmt.Sprintf("/proc/self/fd/%d", dir.Fd()), ".ryoku-oni-claude-backup-*")
	if err != nil {
		return err
	}
	backupName := filepath.Base(backup.Name())
	backupPath := filepath.Join(filepath.Dir(path), backupName)
	keepBackup := false
	defer func() {
		if !keepBackup {
			if cleanupErr := syscall.Unlinkat(int(dir.Fd()), backupName); cleanupErr != nil {
				if published {
					result = errors.Join(result, fmt.Errorf("%w: cannot remove Claude settings snapshot %s: %v", errClaudePublishAmbiguous, backupPath, cleanupErr))
				} else {
					result = errors.Join(result, fmt.Errorf("cannot remove Claude settings snapshot %s: %w", backupPath, cleanupErr))
				}
			}
		}
	}()
	if err = backup.Chmod(0600); err == nil {
		err = integrationRejectACL(dir, backupName)
	}
	if err == nil {
		_, err = backup.Write(original)
	}
	err = errors.Join(err, backup.Close())
	if err != nil {
		return fmt.Errorf("cannot create Claude settings snapshot %s: %w", backupPath, err)
	}
	current, currentInfo, snapshotErr := integrationSnapshot(dir, name)
	if snapshotErr != nil || !os.SameFile(info, currentInfo) || !bytes.Equal(original, current) {
		keepBackup = true
		return fmt.Errorf("Claude settings changed before publishing; snapshot retained at %s", backupPath)
	}
	if err = integrationRename(dir, tmpName, name, 2); err != nil {
		return fmt.Errorf("cannot publish Claude settings: %w", err)
	}
	published = true
	displaced, displacedInfo, displacedErr := integrationSnapshot(dir, tmpName)
	aclErr := integrationRejectACL(dir, tmpName)
	current, currentInfo, currentErr := integrationSnapshot(dir, name)
	if displacedErr != nil || !os.SameFile(info, displacedInfo) || !bytes.Equal(original, displaced) || aclErr != nil || currentErr != nil || !os.SameFile(tmpInfo, currentInfo) || !bytes.Equal(data, current) {
		// A second exchange could overwrite a concurrent writer. Leave both
		// versions in place for manual recovery instead.
		keepTmp = true
		keepBackup = true
		return fmt.Errorf("%w: displaced settings retained at %s, snapshot at %s (displaced inspection: %v; ACL: %v; published inspection: %v)", errClaudePublishAmbiguous, tmpPath, backupPath, displacedErr, aclErr, currentErr)
	}
	return nil
}
