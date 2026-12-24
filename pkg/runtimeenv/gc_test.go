package runtimeenv

import (
	"testing"
	"testing/fstest"
)

const gib = int64(1) << 30

func memFile(data string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(data)} }

func TestParseMemoryLimit(t *testing.T) {
	cases := map[string]int64{
		"max":                 0,
		"4294967296":          4294967296,
		"9223372036854771712": 0, // cgroup v1 "unlimited" sentinel
		"abc":                 0,
		"":                    0,
	}
	for value, want := range cases {
		if got := parseMemoryLimit(value); got != want {
			t.Errorf("parseMemoryLimit(%q) = %d, want %d", value, got, want)
		}
	}
}

func TestReadMemTotal(t *testing.T) {
	fsys := fstest.MapFS{"proc/meminfo": memFile("MemFree:        1000 kB\nMemTotal:       2048 kB\n")}
	if got := readMemTotal(fsys, "proc/meminfo"); got != 2048*1024 {
		t.Fatalf("readMemTotal = %d, want %d", got, 2048*1024)
	}
}

// TestDetectMemoryBudget_CgroupV2NestedAncestor covers a process in a nested
// cgroup without a private namespace (for example a systemd slice with
// MemoryMax): the limit lives on an ancestor, not on the namespace root.
func TestDetectMemoryBudget_CgroupV2NestedAncestor(t *testing.T) {
	fsys := fstest.MapFS{
		"proc/meminfo":                                                             memFile("MemTotal: 67108864 kB\n"), // 64 GiB
		"proc/self/cgroup":                                                         memFile("0::/user.slice/user-1.slice/app.slice/build.service\n"),
		"sys/fs/cgroup/user.slice/memory.max":                                      memFile("max\n"),
		"sys/fs/cgroup/user.slice/user-1.slice/memory.max":                         memFile("8589934592\n"), // 8 GiB
		"sys/fs/cgroup/user.slice/user-1.slice/app.slice/memory.max":               memFile("4294967296\n"), // 4 GiB
		"sys/fs/cgroup/user.slice/user-1.slice/app.slice/build.service/memory.max": memFile("max\n"),
	}
	if got := detectMemoryBudgetFS(fsys); got != 4*gib {
		t.Fatalf("budget = %d, want the 4 GiB ancestor limit %d", got, 4*gib)
	}
}

func TestDetectMemoryBudget_CgroupV2OwnLimitAndNoLimit(t *testing.T) {
	own := fstest.MapFS{
		"proc/meminfo":                    memFile("MemTotal: 67108864 kB\n"),
		"proc/self/cgroup":                memFile("0::/ci/job\n"),
		"sys/fs/cgroup/ci/job/memory.max": memFile("2147483648\n"),
	}
	if got := detectMemoryBudgetFS(own); got != 2*gib {
		t.Fatalf("own-cgroup budget = %d, want %d", got, 2*gib)
	}
	unlimited := fstest.MapFS{
		"proc/meminfo":                    memFile("MemTotal: 1048576 kB\n"), // 1 GiB
		"proc/self/cgroup":                memFile("0::/ci/job\n"),
		"sys/fs/cgroup/ci/job/memory.max": memFile("max\n"),
	}
	if got := detectMemoryBudgetFS(unlimited); got != gib {
		t.Fatalf("unlimited cgroup budget = %d, want MemTotal %d", got, gib)
	}
}

func TestDetectMemoryBudget_CgroupV1Hierarchical(t *testing.T) {
	fsys := fstest.MapFS{
		"proc/meminfo":     memFile("MemTotal: 67108864 kB\n"),
		"proc/self/cgroup": memFile("12:cpu,cpuacct:/system.slice/x\n5:memory:/system.slice/build.service\n"),
		"sys/fs/cgroup/memory/memory.limit_in_bytes":                            memFile("9223372036854771712\n"),
		"sys/fs/cgroup/memory/system.slice/build.service/memory.limit_in_bytes": memFile("9223372036854771712\n"),
		"sys/fs/cgroup/memory/system.slice/build.service/memory.stat":           memFile("cache 1\nhierarchical_memory_limit 3221225472\nrss 2\n"),
	}
	if got := detectMemoryBudgetFS(fsys); got != 3*gib {
		t.Fatalf("v1 budget = %d, want hierarchical limit %d", got, 3*gib)
	}
}

func TestDetectMemoryBudget_NamespaceRootLimit(t *testing.T) {
	// A container that mounts its own cgroup at /sys/fs/cgroup while
	// /proc/self/cgroup still shows the host path.
	fsys := fstest.MapFS{
		"proc/meminfo":             memFile("MemTotal: 67108864 kB\n"),
		"proc/self/cgroup":         memFile("0::/docker/abc123\n"),
		"sys/fs/cgroup/memory.max": memFile("1073741824\n"),
	}
	if got := detectMemoryBudgetFS(fsys); got != gib {
		t.Fatalf("namespace-root budget = %d, want %d", got, gib)
	}
}

func TestDetectMemoryBudget_NothingKnown(t *testing.T) {
	if got := detectMemoryBudgetFS(fstest.MapFS{}); got != 0 {
		t.Fatalf("budget = %d, want 0", got)
	}
}

func TestCgroupAncestors(t *testing.T) {
	got := cgroupAncestors("sys/fs/cgroup", "/a/b/../c")
	want := []string{"sys/fs/cgroup/a/c", "sys/fs/cgroup/a", "sys/fs/cgroup"}
	if len(got) != len(want) {
		t.Fatalf("cgroupAncestors = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("cgroupAncestors = %v, want %v", got, want)
		}
	}
	if root := cgroupAncestors("sys/fs/cgroup", "/"); len(root) != 1 || root[0] != "sys/fs/cgroup" {
		t.Fatalf("root ancestors = %v", root)
	}
}

func TestConfigureGC_RespectsEnvironment(t *testing.T) {
	t.Setenv("GOGC", "100")
	if got := ConfigureGC(); got.GCPercent != -1 || got.MemoryLimit != 0 {
		t.Fatalf("ConfigureGC with GOGC set = %+v, want runtime defaults", got)
	}
	t.Setenv("GOGC", "")
	t.Setenv("GOMEMLIMIT", "1GiB")
	if got := ConfigureGC(); got.GCPercent != -1 || got.MemoryLimit != 0 {
		t.Fatalf("ConfigureGC with GOMEMLIMIT set = %+v, want runtime defaults", got)
	}
}
