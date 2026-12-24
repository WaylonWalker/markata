package fileidentity

import (
	"testing"
	"time"
)

func TestStableBefore_RequiresMoreThanTheFATResolution(t *testing.T) {
	observed := time.Unix(1_000_000, 0)
	at := func(age time.Duration) Identity {
		stamp := observed.Add(-age).UnixNano()
		return Identity{Inode: 1, Modified: stamp, Changed: stamp}
	}
	if StabilityMargin < 2*time.Second {
		t.Fatalf("StabilityMargin = %v, want at least FAT's 2s timestamp resolution", StabilityMargin)
	}
	for _, tc := range []struct {
		name     string
		identity Identity
		want     bool
	}{
		{"older than the margin", at(StabilityMargin + time.Millisecond), true},
		{"exactly the margin", at(StabilityMargin), false},
		{"inside a 2s FAT tick", at(1500 * time.Millisecond), false},
		{"recent change time", Identity{Inode: 1, Modified: at(time.Hour).Modified, Changed: observed.UnixNano()}, false},
		{"no inode", Identity{Modified: at(time.Hour).Modified, Changed: at(time.Hour).Changed}, false},
	} {
		if got := tc.identity.StableBefore(observed); got != tc.want {
			t.Errorf("%s: StableBefore = %t, want %t", tc.name, got, tc.want)
		}
	}
}
