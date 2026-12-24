package runtimeenv

import (
	"bufio"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
)

const (
	// DefaultGCPercent is the garbage-collector target markata-go uses when
	// GOGC is not set. Builds allocate heavily and briefly, so collecting
	// half as often saves CPU; the memory limit below bounds the larger heap.
	DefaultGCPercent = 200

	// defaultMemoryLimitPercent is the share of the detected memory budget
	// (cgroup limit or physical RAM) used as the soft limit when GOMEMLIMIT
	// is not set. Near the limit the collector runs more often instead of
	// growing the heap.
	defaultMemoryLimitPercent = 70
)

// GCSettings describes the collector settings applied at startup.
type GCSettings struct {
	// GCPercent is the applied GOGC value, or -1 when left to the runtime.
	GCPercent int
	// MemoryLimit is the applied soft limit in bytes, or 0 when left to the runtime.
	MemoryLimit int64
}

// ConfigureGC applies markata-go's default garbage-collector tuning.
//
// The defaults apply only when GOGC and GOMEMLIMIT are both unset and a
// memory budget can be detected (Linux cgroup limit or /proc/meminfo). In that
// case GOGC becomes DefaultGCPercent and GOMEMLIMIT becomes 70% of the budget.
// Setting either environment variable keeps the Go runtime behavior for both,
// so GOGC=100 restores the stock collector.
func ConfigureGC() GCSettings {
	settings := GCSettings{GCPercent: -1}
	if os.Getenv("GOGC") != "" || os.Getenv("GOMEMLIMIT") != "" {
		return settings
	}
	budget := detectMemoryBudget()
	if budget <= 0 {
		return settings
	}
	limit := budget / 100 * defaultMemoryLimitPercent
	debug.SetMemoryLimit(limit)
	debug.SetGCPercent(DefaultGCPercent)
	return GCSettings{GCPercent: DefaultGCPercent, MemoryLimit: limit}
}

// detectMemoryBudget returns the smaller of the cgroup memory limit and the
// physical memory size in bytes, or 0 when neither is known.
func detectMemoryBudget() int64 {
	budget := readMemTotal("/proc/meminfo")
	for _, path := range []string{
		"/sys/fs/cgroup/memory.max",                   // cgroup v2
		"/sys/fs/cgroup/memory/memory.limit_in_bytes", // cgroup v1
	} {
		if limit := readCgroupLimit(path); limit > 0 && (budget == 0 || limit < budget) {
			budget = limit
		}
	}
	return budget
}

// readCgroupLimit parses a cgroup memory limit file. "max" and absurdly large
// sentinel values mean no limit and return 0.
func readCgroupLimit(path string) int64 {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	value := strings.TrimSpace(string(data))
	if value == "" || value == "max" {
		return 0
	}
	limit, err := strconv.ParseInt(value, 10, 64)
	if err != nil || limit <= 0 || limit >= 1<<60 {
		return 0
	}
	return limit
}

// readMemTotal returns MemTotal from a /proc/meminfo style file in bytes.
func readMemTotal(path string) int64 {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 || fields[0] != "MemTotal:" {
			continue
		}
		kib, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || kib <= 0 {
			return 0
		}
		return kib * 1024
	}
	return 0
}
