package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

type harnessStatus struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	Installed   bool   `json:"installed"`
	Connected   bool   `json:"connected"`
	Supported   bool   `json:"supported"`
	Recommended bool   `json:"recommended"`
	Detail      string `json:"detail"`
}

type harnessDefinition struct {
	id, name, command, skillDir, hookFile string
	// acp: the harness speaks ACP, so Oni reads models and runs it over ACP.
	// modelArgs: token template with {model}/{thinking} placeholders.
	// modelCommand: a command that lists the harness's models when not ACP.
	acp          bool
	runACP       bool
	modelArgs    string
	modelCommand string
	runArgs      string
	recommended  bool
}

// The harness list is no longer compiled in: it lives in the settings-backed
// registry (registry.go), seeded once and then owned by the user and by
// harnesses that register themselves through Oni's setup prompt.

type integrationFile struct {
	path, content string
}

var errIntegrationUpdate = errors.New("update needed; disconnect and reconnect to update")
var errCodexPublishAmbiguous = errors.New("Codex hook publication requires manual recovery")

// renameat2 gives us no-clobber moves and exchange on Linux. Unsupported
// architectures fail closed instead of falling back to an unsafe rename.
func integrationRename(dir *os.File, old, new string, flags uintptr) error {
	var number uintptr
	switch runtime.GOARCH {
	case "amd64":
		number = 316
	case "arm64", "riscv64":
		number = 276
	default:
		return errors.New("safe integration file operations are unsupported on this architecture")
	}
	a, err := syscall.BytePtrFromString(old)
	if err != nil {
		return err
	}
	b, err := syscall.BytePtrFromString(new)
	if err != nil {
		return err
	}
	_, _, errno := syscall.Syscall6(number, dir.Fd(), uintptr(unsafe.Pointer(a)), dir.Fd(), uintptr(unsafe.Pointer(b)), flags, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

func integrationSnapshot(dir *os.File, name string) ([]byte, os.FileInfo, error) {
	fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("%s is not a regular file", name)
	}
	const maxIntegrationSnapshot = 1 << 20
	if info.Size() > maxIntegrationSnapshot {
		return nil, nil, fmt.Errorf("%s exceeds the 1 MiB integration file limit", name)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxIntegrationSnapshot+1))
	if err != nil {
		return nil, nil, err
	}
	if len(data) > maxIntegrationSnapshot {
		return nil, nil, fmt.Errorf("%s exceeds the 1 MiB integration file limit", name)
	}
	return data, info, nil
}

// Replacing a file with an access ACL using only its mode can broaden access.
// Inspect the inode through a no-follow descriptor and refuse any ACL rather
// than attempting to interpret or reproduce its permissions.
func integrationRejectACL(dir *os.File, name string) error {
	fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("cannot inspect access ACL for %s: %w", name, err)
	}
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("cannot inspect access ACL for %s: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("cannot inspect access ACL for %s: not a regular file", name)
	}
	attr, _ := syscall.BytePtrFromString("system.posix_acl_access")
	_, _, errno := syscall.Syscall6(syscall.SYS_FGETXATTR, uintptr(fd), uintptr(unsafe.Pointer(attr)), 0, 0, 0, 0)
	if errno == syscall.ENODATA {
		return nil
	}
	if errno != 0 {
		return fmt.Errorf("cannot inspect access ACL for %s: %w; check filesystem ACL support", name, errno)
	}
	return fmt.Errorf("%s has an access ACL; remove it or update the file manually to preserve its permissions", name)
}

func integrationBackupName(dir *os.File, prefix string) (string, error) {
	tmp, err := os.CreateTemp(fmt.Sprintf("/proc/self/fd/%d", dir.Fd()), prefix)
	if err != nil {
		return "", err
	}
	name := filepath.Base(tmp.Name())
	err = tmp.Close()
	if err == nil {
		err = syscall.Unlinkat(int(dir.Fd()), name)
	}
	return name, err
}

func lockHarness(home string) (*os.File, error) {
	path := filepath.Join(home, ".ryoku-oni-harness.lock")
	dir, err := integrationDir(path, false)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	fd, err := syscall.Openat(int(dir.Fd()), filepath.Base(path), syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("harness lock is not a regular file")
	}
	if err == nil {
		err = syscall.Flock(fd, syscall.LOCK_EX)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func harnessFiles(home string, h harnessDefinition) []integrationFile {
	if h.id == "pi" && os.Getenv("PI_CODING_AGENT_DIR") != "" {
		dir := os.Getenv("PI_CODING_AGENT_DIR")
		return []integrationFile{
			{filepath.Join(dir, "skills", "ryoku-oni", "SKILL.md"), oniSkill},
			{filepath.Join(dir, "extensions", "ryoku-oni.ts"), oniHook},
		}
	}
	files := []integrationFile{{filepath.Join(home, h.skillDir, "ryoku-oni", "SKILL.md"), oniSkill}}
	if h.hookFile != "" {
		files = append(files, integrationFile{filepath.Join(home, h.hookFile), oniHook})
	}
	return files
}

// A receipt records the exact bytes last installed, independently of the
// current release's template. Missing or changed receipts are conflicts.
func integrationState(f integrationFile) (bool, error) {
	content, exists, err := readIntegrationRegular(f.path)
	if err != nil {
		return false, err
	}
	receipt, recorded, err := readIntegrationRegular(f.path + ".ryoku-receipt")
	if err != nil {
		return false, err
	}
	if !exists && !recorded {
		return false, nil
	}
	if !exists || !recorded || string(receipt) != integrationDigest(content) {
		return false, fmt.Errorf("integration file %s or its receipt was modified; preserving it", f.path)
	}
	return true, nil
}

func integrationCurrent(f integrationFile) (bool, error) {
	present, err := integrationState(f)
	if err != nil || !present {
		return present, err
	}
	data, _, err := readIntegrationRegular(f.path)
	if err != nil {
		return false, err
	}
	if string(data) != f.content {
		return false, fmt.Errorf("integration %s: %w", f.path, errIntegrationUpdate)
	}
	return true, nil
}

func integrationDigest(content []byte) string {
	return fmt.Sprintf("%x\n", sha256.Sum256(content))
}

// Open every directory component without following links, retaining the final
// directory descriptor so a concurrent path replacement cannot redirect I/O.
func integrationDir(path string, create bool) (*os.File, error) {
	abs, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	fd, err := syscall.Open("/", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	for _, part := range strings.Split(strings.TrimPrefix(abs, "/"), "/") {
		if part == "" {
			continue
		}
		next, openErr := syscall.Openat(fd, part, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		if errors.Is(openErr, syscall.ENOENT) && create {
			if mkdirErr := syscall.Mkdirat(fd, part, 0700); mkdirErr != nil && !errors.Is(mkdirErr, syscall.EEXIST) {
				syscall.Close(fd)
				return nil, mkdirErr
			}
			next, openErr = syscall.Openat(fd, part, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		}
		syscall.Close(fd)
		if openErr != nil {
			return nil, openErr
		}
		fd = next
	}
	return os.NewFile(uintptr(fd), abs), nil
}

func readIntegrationRegular(path string) ([]byte, bool, error) {
	dir, err := integrationDir(path, false)
	if errors.Is(err, syscall.ENOENT) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer dir.Close()
	fd, err := syscall.Openat(int(dir.Fd()), filepath.Base(path), syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if errors.Is(err, syscall.ENOENT) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, fmt.Errorf("integration path %s is not a regular file", path)
	}
	content, err := io.ReadAll(file)
	return content, true, err
}

func createIntegrationFile(path string, content []byte, mode os.FileMode) error {
	dir, err := integrationDir(path, true)
	if err != nil {
		return err
	}
	defer dir.Close()
	fd, err := syscall.Openat(int(dir.Fd()), filepath.Base(path), syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, uint32(mode.Perm()))
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(fd), path)
	_, err = file.Write(content)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("write %s failed; partial file preserved: %w", path, err)
	}
	return err
}

func removeIntegrationPath(path string, expected []byte) error {
	dir, err := integrationDir(path, false)
	if err != nil {
		return err
	}
	defer dir.Close()
	name := filepath.Base(path)
	data, info, err := integrationSnapshot(dir, name)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, expected) {
		return fmt.Errorf("%s changed; preserving it", path)
	}
	backup, err := integrationBackupName(dir, ".ryoku-oni-removed-*")
	if err != nil {
		return err
	}
	if err = integrationRename(dir, name, backup, 1); err != nil {
		return err
	}
	moved, movedInfo, checkErr := integrationSnapshot(dir, backup)
	if checkErr != nil || !os.SameFile(info, movedInfo) || !bytes.Equal(moved, expected) {
		restoreErr := integrationRename(dir, backup, name, 1)
		if restoreErr != nil {
			return fmt.Errorf("%s changed during removal; preserved at %s: %v", path, filepath.Join(filepath.Dir(path), backup), restoreErr)
		}
		return fmt.Errorf("%s changed during removal; restored without modification", path)
	}
	// Retain the moved inode: an unrelated process may still hold it open.
	return nil
}

func installIntegration(f integrationFile, present bool) error {
	if present {
		current, _, err := readIntegrationRegular(f.path)
		if err != nil {
			return err
		}
		if string(current) == f.content {
			return nil
		}
		return fmt.Errorf("integration %s: %w", f.path, errIntegrationUpdate)
	}
	if err := createIntegrationFile(f.path, []byte(f.content), 0600); err != nil {
		return err
	}
	if err := createIntegrationFile(f.path+".ryoku-receipt", []byte(integrationDigest([]byte(f.content))), 0600); err != nil {
		if rollbackErr := removeIntegrationPath(f.path, []byte(f.content)); rollbackErr != nil {
			return errors.Join(err, fmt.Errorf("rollback %s: %w", f.path, rollbackErr))
		}
		return err
	}
	return nil
}

func removeIntegration(f integrationFile) error {
	content, exists, err := readIntegrationRegular(f.path)
	if err != nil || !exists {
		return fmt.Errorf("cannot read integration %s: %w", f.path, err)
	}
	receipt, recorded, err := readIntegrationRegular(f.path + ".ryoku-receipt")
	if err != nil || !recorded || string(receipt) != integrationDigest(content) {
		return fmt.Errorf("integration %s or its receipt changed; preserving it", f.path)
	}
	if err := removeIntegrationPath(f.path, content); err != nil {
		return err
	}
	if err := removeIntegrationPath(f.path+".ryoku-receipt", receipt); err != nil {
		return err
	}
	return nil
}

func harnessCommand(args []string) (any, error) {
	if len(args) == 0 {
		return nil, errors.New("usage: harness list | register | unregister <id> | select <id> | connect <id> | disconnect <id>")
	}
	switch args[0] {
	case "register":
		rec, err := parseRegister(args[1:])
		if err != nil {
			return nil, err
		}
		if err := registerHarness(rec); err != nil {
			return nil, err
		}
		return map[string]any{"id": rec.ID, "registered": true}, nil
	case "unregister":
		if len(args) != 2 {
			return nil, errors.New("usage: harness unregister <id>")
		}
		if err := unregisterHarness(args[1]); err != nil {
			return nil, err
		}
		return map[string]any{"id": args[1], "registered": false}, nil
	case "select":
		if len(args) != 2 {
			return nil, errors.New("usage: harness select <id>")
		}
		if _, ok := registryLookup(args[1]); !ok {
			return nil, fmt.Errorf("unknown harness %q", args[1])
		}
		doc, err := readOniSettings()
		if err != nil {
			return nil, err
		}
		doc.Oni.Harness = args[1]
		if err := writeOniSettings(doc); err != nil {
			return nil, err
		}
		return map[string]any{"id": args[1], "selected": true}, nil
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil, errors.New("cannot determine home directory")
	}
	if args[0] == "list" {
		if len(args) != 1 {
			return nil, errors.New("usage: harness list")
		}
		regs := registry()
		statuses := make([]harnessStatus, 0, len(regs))
		for _, h := range regs {
			_, lookupErr := exec.LookPath(h.command)
			s := harnessStatus{ID: h.id, Name: h.name, Installed: lookupErr == nil, Connected: true, Supported: true, Recommended: h.recommended}
			s.Status = "available"
			s.Detail = "Skill only; no automatic hook installed. Skills can be disabled in harness settings."
			if h.id == "codex" {
				s.Detail = "Private Ryoku guidance and prompt hook; review and trust the hook in Codex /hooks. Codex does not automatically discover the private guidance as a skill."
				hookPresent, hookErr := codexHookState(home)
				skillPresent, skillErr := integrationCurrent(codexSkillFile(home))
				s.Connected = hookPresent && skillPresent
				err = hookErr
				if err == nil {
					err = skillErr
				}
				if err != nil {
					s.Connected = false
					s.Detail = err.Error()
					s.Status = "conflict"
					if errors.Is(err, errIntegrationUpdate) {
						s.Status = "update"
					}
				}
				if s.Status == "available" {
					if s.Connected {
						s.Status = "connected"
					} else if !s.Installed {
						s.Status = "missing"
					}
				}
				statuses = append(statuses, s)
				continue
			}
			if h.id == "claude" || h.id == "hermes" {
				var present bool
				if h.id == "claude" {
					s.Detail = "Adds a Ryoku skill and prompt hook to Claude Code."
					present, err = ClaudeIntegrationState(home)
					s.Connected = present
					if present {
						s.Detail = "Skill and prompt hook installed in Claude settings; restart or reload Claude Code."
					}
				} else {
					s.Detail = "Adds a Ryoku plugin and skill to Hermes."
					s.Connected = false
					present, err = HermesIntegrationState(home)
					if err == nil && present && s.Installed {
						s.Connected, _ = assistantHermesEnabled(context.Background())
					}
				}
				if err != nil {
					s.Connected = false
					s.Status = "conflict"
					s.Detail = err.Error()
					if errors.Is(err, errIntegrationUpdate) {
						s.Status = "update"
					}
				} else if h.id == "hermes" && present && !s.Connected {
					s.Detail = HermesIntegrationDetail
					s.Status = "needs_action"
				} else if s.Connected {
					if h.id == "hermes" {
						s.Detail = "Ryoku plugin is enabled and its integration files are intact."
					}
					s.Status = "connected"
				} else if !s.Installed {
					s.Status = "missing"
				}
				statuses = append(statuses, s)
				continue
			}
			if h.hookFile != "" {
				s.Detail = "Skill and prompt hook; extensions or skills can be disabled in harness settings. Restart or reload the harness."
			}
			for _, f := range harnessFiles(home, h) {
				present, stateErr := integrationCurrent(f)
				if stateErr != nil {
					s.Connected = false
					s.Detail = stateErr.Error()
					if s.Status != "conflict" {
						s.Status = "conflict"
						if errors.Is(stateErr, errIntegrationUpdate) {
							s.Status = "update"
						}
					}
				} else if !present {
					s.Connected = false
				}
			}
			if s.Status == "available" {
				if s.Connected {
					s.Status = "connected"
				} else if !s.Installed {
					s.Status = "missing"
				}
			}
			statuses = append(statuses, s)
		}
		return struct {
			Harnesses []harnessStatus `json:"harnesses"`
		}{statuses}, nil
	}
	if (args[0] != "connect" && args[0] != "disconnect") || len(args) != 2 {
		return nil, errors.New("usage: harness list | connect <id> | disconnect <id>")
	}
	lock, err := lockHarness(home)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	found, ok := registryLookup(args[1])
	if !ok {
		return nil, fmt.Errorf("unknown harness %q", args[1])
	}
	selected := &found
	if selected.id == "codex" {
		if args[0] == "connect" {
			if _, err := exec.LookPath(selected.command); err != nil {
				return nil, fmt.Errorf("%s is not installed or not on PATH", selected.name)
			}
		}
		if err := setCodexIntegration(home, args[0] == "connect"); err != nil {
			return nil, err
		}
		return struct {
			ID        string `json:"id"`
			Connected bool   `json:"connected"`
		}{selected.id, args[0] == "connect"}, nil
	}
	if args[0] == "connect" {
		if _, err := exec.LookPath(selected.command); err != nil {
			return nil, fmt.Errorf("%s is not installed or not on PATH", selected.name)
		}
	}
	if selected.id == "claude" || selected.id == "hermes" {
		connect := args[0] == "connect"
		if selected.id == "claude" {
			err = SetClaudeIntegration(home, connect)
		} else {
			err = SetHermesIntegration(home, connect)
		}
		if err != nil {
			return nil, err
		}
		return struct {
			ID        string `json:"id"`
			Connected bool   `json:"connected"`
		}{selected.id, connect && selected.id == "claude"}, nil
	}
	files := harnessFiles(home, *selected)
	present := make([]bool, len(files))
	for i, f := range files {
		present[i], err = integrationState(f)
		if err != nil {
			return nil, err
		}
	}
	if args[0] == "disconnect" {
		for i, f := range files {
			if present[i] {
				if err := removeIntegration(f); err != nil {
					return nil, err
				}
			}
		}
	} else {
		for i, f := range files {
			if err := installIntegration(f, present[i]); err != nil {
				for j := i - 1; j >= 0; j-- {
					if !present[j] {
						owned, stateErr := integrationState(files[j])
						if stateErr != nil {
							return nil, errors.Join(fmt.Errorf("install %s: %w", f.path, err), fmt.Errorf("rollback %s: %w", files[j].path, stateErr))
						}
						if owned {
							if rollbackErr := removeIntegration(files[j]); rollbackErr != nil {
								return nil, errors.Join(fmt.Errorf("install %s: %w", f.path, err), rollbackErr)
							}
						}
					}
				}
				return nil, fmt.Errorf("install %s: %w", f.path, err)
			}
		}
	}
	return struct {
		ID        string `json:"id"`
		Connected bool   `json:"connected"`
	}{selected.id, args[0] == "connect"}, nil
}

const codexHookCommand = "ryoku-oni harness-hook"

func codexHookPath(home string) string {
	dir := os.Getenv("CODEX_HOME")
	if dir == "" {
		dir = filepath.Join(home, ".codex")
	}
	return filepath.Join(dir, "hooks.json")
}

func codexSkillFile(home string) integrationFile {
	return integrationFile{filepath.Join(filepath.Dir(codexHookPath(home)), "ryoku-oni", "skill", "SKILL.md"), oniSkill}
}

func setCodexIntegration(home string, connect bool) error {
	skill := codexSkillFile(home)
	present, err := integrationState(skill)
	if err != nil {
		return err
	}
	// Check the hook before making any changes, including detecting edits.
	if _, err = codexHookState(home); err != nil {
		return err
	}
	if !connect {
		if err = setCodexHook(home, false); err != nil {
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
	if err = setCodexHook(home, true); err != nil {
		if errors.Is(err, errCodexPublishAmbiguous) {
			return err
		}
		if !present {
			owned, stateErr := integrationState(skill)
			if stateErr != nil {
				return errors.Join(err, fmt.Errorf("rollback %s: %w", skill.path, stateErr))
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

func codexHookDefinition() map[string]any {
	return map[string]any{"hooks": []any{map[string]any{
		"type": "command", "command": codexHookCommand,
	}}}
}

// Decode only the modified event; retain all other JSON values unchanged.
func readCodexHooks(home string) (string, map[string]json.RawMessage, map[string]json.RawMessage, []json.RawMessage, os.FileMode, error) {
	path := codexHookPath(home)
	root := make(map[string]json.RawMessage)
	hooks := make(map[string]json.RawMessage)
	mode := os.FileMode(0600)
	data, exists, err := readIntegrationRegular(path)
	if err != nil {
		return "", nil, nil, nil, 0, err
	}
	if !exists {
		return path, root, hooks, nil, mode, nil
	}
	dir, err := integrationDir(path, false)
	if err != nil {
		return "", nil, nil, nil, 0, err
	}
	fd, err := syscall.Openat(int(dir.Fd()), filepath.Base(path), syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	dir.Close()
	if err != nil {
		return "", nil, nil, nil, 0, err
	}
	file := os.NewFile(uintptr(fd), path)
	info, err := file.Stat()
	file.Close()
	if err != nil || !info.Mode().IsRegular() {
		return "", nil, nil, nil, 0, fmt.Errorf("invalid Codex hooks file %s", path)
	}
	mode = info.Mode().Perm()
	if err = json.Unmarshal(data, &root); err != nil || root == nil {
		return "", nil, nil, nil, 0, fmt.Errorf("invalid Codex hooks file %s", path)
	}
	if raw, ok := root["hooks"]; ok {
		if err = json.Unmarshal(raw, &hooks); err != nil || hooks == nil {
			return "", nil, nil, nil, 0, fmt.Errorf("invalid hooks object in %s", path)
		}
	}
	var groups []json.RawMessage
	if raw, ok := hooks["UserPromptSubmit"]; ok {
		if err = json.Unmarshal(raw, &groups); err != nil || groups == nil {
			return "", nil, nil, nil, 0, fmt.Errorf("invalid UserPromptSubmit hooks in %s", path)
		}
	}
	return path, root, hooks, groups, mode, nil
}

func codexGroupOwned(raw json.RawMessage) (bool, error) {
	var group map[string]any
	if err := json.Unmarshal(raw, &group); err != nil {
		return false, err
	}
	if reflect.DeepEqual(group, codexHookDefinition()) {
		return true, nil
	}
	// Never remove or duplicate a definition the user has edited.
	if entries, ok := group["hooks"].([]any); ok {
		for _, entry := range entries {
			if m, ok := entry.(map[string]any); ok && m["command"] == codexHookCommand {
				return false, errors.New("Codex Oni hook was modified; preserving it")
			}
		}
	}
	return false, nil
}

func codexHookState(home string) (bool, error) {
	_, _, _, groups, _, err := readCodexHooks(home)
	if err != nil {
		return false, err
	}
	found := false
	for _, group := range groups {
		owned, err := codexGroupOwned(group)
		if err != nil {
			return false, err
		}
		found = found || owned
	}
	return found, nil
}

func setCodexHook(home string, connect bool) (result error) {
	path := codexHookPath(home)
	dir, err := integrationDir(path, true)
	if err != nil {
		return err
	}
	defer dir.Close()
	name := filepath.Base(path)
	original, originalInfo, err := integrationSnapshot(dir, name)
	exists := err == nil
	if err != nil && !errors.Is(err, syscall.ENOENT) {
		return err
	}
	if exists {
		if err := integrationRejectACL(dir, name); err != nil {
			return err
		}
	}
	_, root, hooks, groups, mode, err := readCodexHooks(home)
	if err != nil {
		return err
	}
	if exists && mode != originalInfo.Mode().Perm() {
		return errors.New("Codex hooks permissions changed while reading; no changes published")
	}
	var originalRoot map[string]json.RawMessage
	if exists {
		if err := json.Unmarshal(original, &originalRoot); err != nil || !reflect.DeepEqual(originalRoot, root) {
			return errors.New("Codex hooks changed while reading; no changes published")
		}
	} else if len(root) != 0 {
		return errors.New("Codex hooks appeared while reading; no changes published")
	}
	filtered := make([]json.RawMessage, 0, len(groups)+1)
	found := false
	for _, group := range groups {
		owned, err := codexGroupOwned(group)
		if err != nil {
			return err
		}
		if owned {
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
	if connect {
		raw, err := json.Marshal(codexHookDefinition())
		if err != nil {
			return err
		}
		filtered = append(filtered, raw)
	}
	hooks["UserPromptSubmit"], err = json.Marshal(filtered)
	if err != nil {
		return err
	}
	root["hooks"], err = json.Marshal(hooks)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	current, currentInfo, snapshotErr := integrationSnapshot(dir, name)
	if exists {
		if snapshotErr != nil || !os.SameFile(originalInfo, currentInfo) || originalInfo.Mode() != currentInfo.Mode() || !bytes.Equal(original, current) {
			return fmt.Errorf("Codex hooks changed while preparing update; no changes published")
		}
	} else if !errors.Is(snapshotErr, syscall.ENOENT) {
		return fmt.Errorf("Codex hooks appeared while preparing update; no changes published")
	}
	tmp, err := os.CreateTemp(fmt.Sprintf("/proc/self/fd/%d", dir.Fd()), ".ryoku-oni-hooks-*")
	if err != nil {
		return err
	}
	tmpName := filepath.Base(tmp.Name())
	keepTmp := false
	defer func() {
		if !keepTmp {
			if cleanupErr := syscall.Unlinkat(int(dir.Fd()), tmpName); cleanupErr != nil && !errors.Is(cleanupErr, syscall.ENOENT) {
				result = errors.Join(result, fmt.Errorf("cannot remove temporary Codex hooks %s: %w", filepath.Join(filepath.Dir(path), tmpName), cleanupErr))
			}
		}
	}()
	if err = tmp.Chmod(mode); err == nil {
		err = integrationRejectACL(dir, tmpName)
	}
	if err == nil {
		_, err = tmp.Write(data)
	}
	err = errors.Join(err, tmp.Close())
	if err != nil {
		return err
	}
	if !exists {
		return integrationRename(dir, tmpName, name, 1)
	}
	// A private snapshot protects the original bytes if publication becomes
	// ambiguous; the displaced inode retains any concurrent editor's writes.
	backup, err := os.CreateTemp(fmt.Sprintf("/proc/self/fd/%d", dir.Fd()), ".ryoku-oni-hooks-backup-*")
	if err != nil {
		return err
	}
	backupName := filepath.Join(filepath.Dir(path), filepath.Base(backup.Name()))
	keepBackup := false
	defer func() {
		if !keepBackup {
			if cleanupErr := syscall.Unlinkat(int(dir.Fd()), filepath.Base(backup.Name())); cleanupErr != nil && !errors.Is(cleanupErr, syscall.ENOENT) {
				result = errors.Join(result, fmt.Errorf("cannot remove Codex hooks snapshot %s: %w", backupName, cleanupErr))
			}
		}
	}()
	if err = backup.Chmod(0600); err == nil {
		_, err = backup.Write(original)
	}
	err = errors.Join(err, backup.Close())
	if err != nil {
		return fmt.Errorf("cannot create Codex hooks backup %s: %w", backupName, err)
	}
	current, currentInfo, snapshotErr = integrationSnapshot(dir, name)
	if snapshotErr != nil || !os.SameFile(originalInfo, currentInfo) || originalInfo.Mode() != currentInfo.Mode() || !bytes.Equal(original, current) {
		return errors.New("Codex hooks changed before publishing; no changes published")
	}
	if err = integrationRejectACL(dir, name); err != nil {
		return err
	}
	if err = integrationRename(dir, tmpName, name, 2); err != nil {
		return fmt.Errorf("cannot publish Codex hooks: %w", err)
	}
	keepTmp = true
	displaced, displacedInfo, displacedErr := integrationSnapshot(dir, tmpName)
	aclErr := integrationRejectACL(dir, tmpName)
	if displacedErr != nil || !os.SameFile(originalInfo, displacedInfo) || originalInfo.Mode() != displacedInfo.Mode() || !bytes.Equal(original, displaced) || aclErr != nil {
		keepBackup = true
		return fmt.Errorf("%w: Codex hooks changed or could not be verified during publication; displaced file retained at %s and private snapshot at %s (snapshot error: %v; ACL error: %v)", errCodexPublishAmbiguous, filepath.Join(filepath.Dir(path), tmpName), backupName, displacedErr, aclErr)
	}
	if err := syscall.Unlinkat(int(dir.Fd()), tmpName); err != nil {
		return fmt.Errorf("Codex hooks published but cannot remove displaced file %s: %w", filepath.Join(filepath.Dir(path), tmpName), err)
	}
	return nil
}
