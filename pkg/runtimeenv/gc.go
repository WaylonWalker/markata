package runtimeenv

import (
	"bufio"
	"io/fs"
	"os"
	"path"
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
// memory budget can be detected (the process's Linux cgroup limit or
// /proc/meminfo). In that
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

// hostFS is the filesystem memory-budget detection reads. Tests pass a
// fixture root to detectMemoryBudgetFS instead.
var hostFS = os.DirFS("/")

// detectMemoryBudget returns the smaller of the cgroup memory limit and the
// physical memory size in bytes, or 0 when neither is known.
func detectMemoryBudget() int64 {
	return detectMemoryBudgetFS(hostFS)
}

func detectMemoryBudgetFS(fsys fs.FS) int64 {
	budget := readMemTotal(fsys, "proc/meminfo")
	if limit := cgroupMemoryLimit(fsys); limit > 0 && (budget == 0 || limit < budget) {
		budget = limit
	}
	return budget
}

// cgroupMemoryLimit returns the tightest memory limit that applies to this
// process, or 0 when none is set. Without a private cgroup namespace (systemd
// units and slices with MemoryMax, systemd-run -p MemoryMax=, CI runners using
// the host namespace) the limit sits on the process's own cgroup or one of its
// ancestors, not on the namespace root, so /proc/self/cgroup is followed:
//
//   - cgroup v2: the minimum memory.max over the process's cgroup and every
//     ancestor up to the root.
//   - cgroup v1: hierarchical_memory_limit from the process's memory.stat
//     (already the minimum over ancestors), plus memory.limit_in_bytes along
//     the same path as a fallback.
//
// The namespace-root files are always considered too, which covers containers
// that bind-mount their own cgroup at /sys/fs/cgroup while /proc/self/cgroup
// still shows the host path.
func cgroupMemoryLimit(fsys fs.FS) int64 {
	var best int64
	consider := func(limit int64) {
		if limit > 0 && (best == 0 || limit < best) {
			best = limit
		}
	}
	consider(readCgroupLimit(fsys, "sys/fs/cgroup/memory.max"))
	consider(readCgroupLimit(fsys, "sys/fs/cgroup/memory/memory.limit_in_bytes"))

	data, err := fs.ReadFile(fsys, "proc/self/cgroup")
	if err != nil {
		return best
	}
	for _, line := range strings.Split(string(data), "\n") {
		// Each line is hierarchy-ID:controller-list:cgroup-path.
		parts := strings.SplitN(strings.TrimSpace(line), ":", 3)
		if len(parts) != 3 {
			continue
		}
		hierarchy, controllers, cgroupPath := parts[0], parts[1], parts[2]
		switch {
		case hierarchy == "0" && controllers == "":
			for _, dir := range cgroupAncestors("sys/fs/cgroup", cgroupPath) {
				consider(readCgroupLimit(fsys, path.Join(dir, "memory.max")))
			}
		case hasController(controllers, "memory"):
			dirs := cgroupAncestors("sys/fs/cgroup/memory", cgroupPath)
			consider(readHierarchicalMemoryLimit(fsys, path.Join(dirs[0], "memory.stat")))
			for _, dir := range dirs {
				consider(readCgroupLimit(fsys, path.Join(dir, "memory.limit_in_bytes")))
			}
		}
	}
	return best
}

// cgroupAncestors returns base joined with cgroupPath, then each ancestor
// directory up to and including base itself.
func cgroupAncestors(base, cgroupPath string) []string {
	cleaned := strings.TrimPrefix(path.Clean("/"+cgroupPath), "/")
	var dirs []string
	for {
		dirs = append(dirs, path.Join(base, cleaned))
		if cleaned == "" || cleaned == "." {
			return dirs
		}
		cleaned = path.Dir(cleaned)
		if cleaned == "." {
			cleaned = ""
		}
	}
}

func hasController(list, name string) bool {
	for _, controller := range strings.Split(list, ",") {
		if controller == name {
			return true
		}
	}
	return false
}

// readCgroupLimit parses a cgroup memory limit file. "max" and absurdly large
// sentinel values mean no limit and return 0.
func readCgroupLimit(fsys fs.FS, name string) int64 {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return 0
	}
	return parseMemoryLimit(strings.TrimSpace(string(data)))
}

func parseMemoryLimit(value string) int64 {
	if value == "" || value == "max" {
		return 0
	}
	limit, err := strconv.ParseInt(value, 10, 64)
	if err != nil || limit <= 0 || limit >= 1<<60 {
		return 0
	}
	return limit
}

// readHierarchicalMemoryLimit returns hierarchical_memory_limit from a cgroup
// v1 memory.stat file, or 0 when absent or unlimited.
func readHierarchicalMemoryLimit(fsys fs.FS, name string) int64 {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "hierarchical_memory_limit" {
			return parseMemoryLimit(fields[1])
		}
	}
	return 0
}

// readMemTotal returns MemTotal from a /proc/meminfo style file in bytes.
func readMemTotal(fsys fs.FS, name string) int64 {
	f, err := fsys.Open(name)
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
