package runtimeenv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadCgroupLimit(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name, content string
		want          int64
	}{
		{"max", "max\n", 0},
		{"value", "4294967296\n", 4294967296},
		{"v1 unlimited sentinel", "9223372036854771712\n", 0},
		{"garbage", "abc", 0},
		{"empty", "", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.name)
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := readCgroupLimit(path); got != tc.want {
				t.Fatalf("readCgroupLimit = %d, want %d", got, tc.want)
			}
		})
	}
	if got := readCgroupLimit(filepath.Join(dir, "missing")); got != 0 {
		t.Fatalf("missing file = %d, want 0", got)
	}
}

func TestReadMemTotal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "meminfo")
	content := "MemFree:        1000 kB\nMemTotal:       2048 kB\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readMemTotal(path); got != 2048*1024 {
		t.Fatalf("readMemTotal = %d, want %d", got, 2048*1024)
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
