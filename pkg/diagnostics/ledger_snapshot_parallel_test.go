package diagnostics

import (
	"fmt"
	"reflect"
	"runtime"
	"testing"
)

// TestContentLedger_SnapshotParallelMatchesSerial checks that a snapshot large
// enough to be copied and sorted in parallel equals a single-worker snapshot.
func TestContentLedger_SnapshotParallelMatchesSerial(t *testing.T) {
	ledger := NewContentLedger()
	paths := make([]string, 0, 4*snapshotRangeSize)
	for i := 0; i < 4*snapshotRangeSize; i++ {
		paths = append(paths, fmt.Sprintf("posts/%04d.md", (i*7919)%(4*snapshotRangeSize)))
	}
	ledger.Discover(paths)
	for i, path := range paths {
		if i%3 != 0 {
			ledger.MarkLoaded(path)
			ledger.MarkPost(path, i%5 != 0)
		}
		if i%4 == 0 {
			ledger.MarkEmitted(path)
		}
		ledger.AddReason(path, ReasonContentDraft)
		ledger.AddIssue(Issue{File: path, Code: "custom", Message: "m"})
		for feed := 0; feed < 6; feed++ {
			ledger.RecordFeed(path, fmt.Sprintf("feed-%d", (feed*5+i)%6), feed%2 == 0, ReasonFeedLimit, ReasonContentFiltered)
		}
	}

	previous := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previous)
	serial := ledger.Snapshot()
	runtime.GOMAXPROCS(8)
	parallel := ledger.Snapshot()
	if !reflect.DeepEqual(serial, parallel) {
		t.Fatal("parallel snapshot differs from the single-worker snapshot")
	}
	if serial.Summary.Discovered != len(paths) {
		t.Fatalf("discovered = %d, want %d", serial.Summary.Discovered, len(paths))
	}
	for i := 1; i < len(parallel.Entries); i++ {
		if parallel.Entries[i-1].Path >= parallel.Entries[i].Path {
			t.Fatalf("entries are not sorted at %d", i)
		}
	}
}

func TestForEachSnapshotRange_CoversEveryIndexOnce(t *testing.T) {
	for _, n := range []int{0, 1, snapshotRangeSize - 1, snapshotRangeSize, 3*snapshotRangeSize + 7} {
		seen := make([]int32, n)
		forEachSnapshotRange(n, func(start, end int) {
			for i := start; i < end; i++ {
				seen[i]++
			}
		})
		for i, count := range seen {
			if count != 1 {
				t.Fatalf("n=%d: index %d visited %d times", n, i, count)
			}
		}
	}
}
