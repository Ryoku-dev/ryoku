package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

type processEntry struct {
	PID     int    `json:"pid"`
	Key     string `json:"key"`
	Start   string `json:"startTime"`
	Name    string `json:"name"`
	User    string `json:"user"`
	Cmdline string `json:"cmdline"`
	Threads uint64 `json:"threads"`
	RSS     uint64 `json:"rss"`
	Ticks   uint64 `json:"ticks"`
}

type processSnapshot struct {
	TotalTicks uint64         `json:"totalTicks"`
	Processes  []processEntry `json:"processes"`
}

// Linux comm may itself contain spaces and closing parentheses. The last ')'
// terminates it; fields after it start with state (field 3).
func parseProcessStat(data string) (name string, ticks, threads, start, rss uint64, err error) {
	left, right := strings.IndexByte(data, '('), strings.LastIndexByte(data, ')')
	if left < 0 || right <= left {
		return "", 0, 0, 0, 0, errors.New("invalid process stat")
	}
	fields := strings.Fields(data[right+1:])
	if len(fields) <= 21 {
		return "", 0, 0, 0, 0, errors.New("short process stat")
	}
	parse := func(i int) (uint64, error) { return strconv.ParseUint(fields[i], 10, 64) }
	u, err := parse(11)
	if err != nil {
		return "", 0, 0, 0, 0, err
	}
	s, err := parse(12)
	if err != nil {
		return "", 0, 0, 0, 0, err
	}
	threads, err = parse(17)
	if err != nil {
		return "", 0, 0, 0, 0, err
	}
	start, err = parse(19)
	if err != nil {
		return "", 0, 0, 0, 0, err
	}
	rss, err = parse(21)
	if err != nil {
		return "", 0, 0, 0, 0, err
	}
	return data[left+1 : right], u + s, threads, start, rss, nil
}

func ownProcess(root string, pid int, uid int) (processEntry, error) {
	var p processEntry
	dir := filepath.Join(root, strconv.Itoa(pid))
	info, err := os.Stat(dir)
	if err != nil {
		return p, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) != uid {
		return p, errors.New("process is not owned by the current user")
	}
	data, err := os.ReadFile(filepath.Join(dir, "stat"))
	if err != nil {
		return p, err
	}
	name, ticks, threads, start, rss, err := parseProcessStat(string(data))
	if err != nil {
		return p, err
	}
	p = processEntry{PID: pid, Key: fmt.Sprintf("%d:%d", pid, start), Start: strconv.FormatUint(start, 10), Name: name,
		User: strconv.Itoa(uid), Threads: threads, RSS: rss * uint64(os.Getpagesize()), Ticks: ticks}
	if f, e := os.Open(filepath.Join(dir, "cmdline")); e == nil {
		cmd, _ := io.ReadAll(io.LimitReader(f, 4096))
		_ = f.Close()
		p.Cmdline = strings.TrimSpace(strings.ReplaceAll(string(cmd), "\x00", " "))
	}
	return p, nil
}

func readProcessSnapshot(root string, uid int) (processSnapshot, error) {
	out := processSnapshot{Processes: []processEntry{}}
	stat, err := os.ReadFile(filepath.Join(root, "stat"))
	if err != nil {
		return out, err
	}
	line, _, _ := strings.Cut(string(stat), "\n")
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return out, errors.New("invalid CPU stat")
	}
	for _, f := range fields[1:min(len(fields), 9)] {
		v, e := strconv.ParseUint(f, 10, 64)
		if e != nil {
			return out, e
		}
		out.TotalTicks += v
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return out, err
	}
	for _, entry := range entries {
		pid, e := strconv.Atoi(entry.Name())
		if e != nil || pid <= 0 {
			continue
		}
		p, e := ownProcess(root, pid, uid)
		if e == nil {
			out.Processes = append(out.Processes, p)
		}
	}
	return out, nil
}

// findOwnProcesses reads command lines only for processes with the requested
// comm, avoiding a full process-detail scan for a single quick-control tile.
func findOwnProcesses(root string, uid int, name string) ([]processEntry, error) {
	if name == "" || len(name) > 15 || strings.ContainsAny(name, "/\x00\n") {
		return nil, errors.New("invalid process name")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	result := []processEntry{}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		comm, err := os.ReadFile(filepath.Join(root, entry.Name(), "comm"))
		if err != nil || strings.TrimSuffix(string(comm), "\n") != name {
			continue
		}
		process, err := ownProcess(root, pid, uid)
		if err == nil && process.Name == name {
			result = append(result, process)
		}
	}
	return result, nil
}

func signalOwnedProcess(pid int, start string, name string) error {
	if os.Geteuid() == 0 {
		return errors.New("process actions are unavailable in a privileged daemon")
	}
	if pid <= 1 || pid == os.Getpid() {
		return errors.New("refusing to signal this process")
	}
	var sig unix.Signal
	switch name {
	case "TERM", "SIGTERM":
		sig = unix.SIGTERM
	case "KILL", "SIGKILL":
		sig = unix.SIGKILL
	default:
		return errors.New("unsupported signal")
	}
	fd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	p, err := ownProcess("/proc", pid, os.Geteuid())
	if err != nil {
		return err
	}
	if start == "" || p.Start != start {
		return errors.New("process has changed")
	}
	return unix.PidfdSendSignal(fd, sig, nil, 0)
}

func (d *daemon) startProcesses() {
	d.registerCall("processes.snapshot", func(json.RawMessage) (any, error) { return readProcessSnapshot("/proc", os.Geteuid()) })
	d.registerCall("processes.find", func(raw json.RawMessage) (any, error) {
		var req struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, err
		}
		return findOwnProcesses("/proc", os.Geteuid(), req.Name)
	})
	d.registerCall("processes.signal", func(raw json.RawMessage) (any, error) {
		var req struct {
			PID    int    `json:"pid"`
			Start  string `json:"startTime"`
			Signal string `json:"signal"`
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, err
		}
		return nil, signalOwnedProcess(req.PID, req.Start, req.Signal)
	})
}
