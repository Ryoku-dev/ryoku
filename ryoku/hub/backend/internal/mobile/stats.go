package mobile

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type SystemStats struct {
	CPU         int    `json:"cpu"`
	MemoryUsed  uint64 `json:"memoryUsed"`
	MemoryTotal uint64 `json:"memoryTotal"`
	DiskUsed    uint64 `json:"diskUsed"`
	DiskTotal   uint64 `json:"diskTotal"`
	Wallpaper   string `json:"wallpaper"`
}

type desktopMonitor struct {
	marker  string
	cpuMu   sync.Mutex
	last    cpuTicks
	sampled time.Time
	percent int

	posterMu sync.Mutex
	poster   wallpaperPoster
}

type cpuTicks struct{ total, idle uint64 }

func parseTicks(line string) cpuTicks {
	var user, nice, system, idle, wait, irq, soft, steal uint64
	if n, _ := fmt.Sscanf(line, "cpu %d %d %d %d %d %d %d %d", &user, &nice, &system, &idle, &wait, &irq, &soft, &steal); n < 8 {
		return cpuTicks{}
	}
	return cpuTicks{user + nice + system + idle + wait + irq + soft + steal, idle + wait}
}

func (now cpuTicks) usage(prev cpuTicks) int {
	if prev.total == 0 || now.total <= prev.total || now.idle < prev.idle {
		return -1
	}
	total, idle := now.total-prev.total, now.idle-prev.idle
	if idle > total {
		return -1
	}
	return int(math.Round(100 * float64(total-idle) / float64(total)))
}

func (m *desktopMonitor) cpu() int {
	m.cpuMu.Lock()
	defer m.cpuMu.Unlock()
	if time.Since(m.sampled) < 400*time.Millisecond {
		return m.percent
	}
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return -1
	}
	line, _, _ := strings.Cut(string(data), "\n")
	ticks := parseTicks(line)
	m.percent = ticks.usage(m.last)
	m.sampled, m.last = time.Now(), ticks
	return m.percent
}

func memoryUsage(data string) (uint64, uint64) {
	var total, available uint64
	var found bool
	for line := range strings.SplitSeq(data, "\n") {
		key, value, _ := strings.Cut(line, ":")
		if key != "MemTotal" && key != "MemAvailable" {
			continue
		}
		kb, err := strconv.ParseUint(strings.TrimSpace(strings.TrimSuffix(value, "kB")), 10, 54)
		if err != nil {
			return 0, 0
		}
		if key == "MemTotal" {
			total = kb
		} else {
			available, found = kb, true
		}
	}
	if !found || available > total {
		return 0, 0
	}
	return (total - available) * 1024, total * 1024
}

func (m *desktopMonitor) stats() *SystemStats {
	stats := &SystemStats{CPU: m.cpu()}
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		stats.MemoryUsed, stats.MemoryTotal = memoryUsage(string(data))
	}
	var disk syscall.Statfs_t
	if syscall.Statfs("/", &disk) == nil && disk.Bfree <= disk.Blocks {
		stats.DiskUsed = (disk.Blocks - disk.Bfree) * uint64(disk.Bsize)
		stats.DiskTotal = disk.Blocks * uint64(disk.Bsize)
	}
	return stats
}
