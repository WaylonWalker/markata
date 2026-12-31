package buildstats

import (
	"errors"
	"net/http"
	"net/url"
	"testing"
	"time"
)

func TestClassifyInterval_CPUOnly(t *testing.T) {
	prev := runtimeSample{At: time.Unix(0, 0), ProcessCPU: 0}
	current := runtimeSample{At: time.Unix(0, int64(100*time.Millisecond)), ProcessCPU: 150 * time.Millisecond}

	got := classifyInterval(prev, current, false)

	if got.CPU != 100*time.Millisecond {
		t.Fatalf("CPU = %v, want %v", got.CPU, 100*time.Millisecond)
	}
	if got.ProcessCPU != 150*time.Millisecond {
		t.Fatalf("ProcessCPU = %v, want %v", got.ProcessCPU, 150*time.Millisecond)
	}
	if got.NetworkWait != 0 || got.DiskReadWait != 0 || got.DiskWriteWait != 0 || got.Idle != 0 {
		t.Fatalf("unexpected non-CPU time: %+v", got)
	}
}

func TestClassifyInterval_NetworkWait(t *testing.T) {
	prev := runtimeSample{At: time.Unix(0, 0), ProcessCPU: 0}
	current := runtimeSample{At: time.Unix(0, int64(100*time.Millisecond)), ProcessCPU: 25 * time.Millisecond}

	got := classifyInterval(prev, current, true)

	if got.CPU != 25*time.Millisecond {
		t.Fatalf("CPU = %v, want %v", got.CPU, 25*time.Millisecond)
	}
	if got.NetworkWait != 75*time.Millisecond {
		t.Fatalf("NetworkWait = %v, want %v", got.NetworkWait, 75*time.Millisecond)
	}
}

func TestClassifyInterval_DiskWriteWait(t *testing.T) {
	prev := runtimeSample{At: time.Unix(0, 0), ProcessCPU: 0, ReadBytes: 10, WriteBytes: 10}
	current := runtimeSample{At: time.Unix(0, int64(100*time.Millisecond)), ProcessCPU: 20 * time.Millisecond, ReadBytes: 10, WriteBytes: 42}

	got := classifyInterval(prev, current, false)

	if got.CPU != 20*time.Millisecond {
		t.Fatalf("CPU = %v, want %v", got.CPU, 20*time.Millisecond)
	}
	if got.DiskWriteWait != 80*time.Millisecond {
		t.Fatalf("DiskWriteWait = %v, want %v", got.DiskWriteWait, 80*time.Millisecond)
	}
	if got.DiskWriteBytes != 32 {
		t.Fatalf("DiskWriteBytes = %d, want 32", got.DiskWriteBytes)
	}
	if got.DiskReadWait != 0 {
		t.Fatalf("DiskReadWait = %v, want 0", got.DiskReadWait)
	}
}

func TestClassifyInterval_DiskReadWait(t *testing.T) {
	prev := runtimeSample{At: time.Unix(0, 0), ProcessCPU: 0, ReadBytes: 10, WriteBytes: 10}
	current := runtimeSample{At: time.Unix(0, int64(100*time.Millisecond)), ProcessCPU: 20 * time.Millisecond, ReadBytes: 42, WriteBytes: 10}

	got := classifyInterval(prev, current, false)

	if got.CPU != 20*time.Millisecond {
		t.Fatalf("CPU = %v, want %v", got.CPU, 20*time.Millisecond)
	}
	if got.DiskReadWait != 80*time.Millisecond {
		t.Fatalf("DiskReadWait = %v, want %v", got.DiskReadWait, 80*time.Millisecond)
	}
	if got.DiskWriteWait != 0 {
		t.Fatalf("DiskWriteWait = %v, want 0", got.DiskWriteWait)
	}
	if got.Idle != 0 {
		t.Fatalf("Idle = %v, want 0", got.Idle)
	}
	if got.NetworkWait != 0 {
		t.Fatalf("NetworkWait = %v, want 0", got.NetworkWait)
	}
	if got.DiskReadWait+got.DiskWriteWait != 80*time.Millisecond {
		t.Fatalf("disk wait total = %v, want %v", got.DiskReadWait+got.DiskWriteWait, 80*time.Millisecond)
	}
}

func TestClassifyInterval_DiskReadWriteWait(t *testing.T) {
	prev := runtimeSample{At: time.Unix(0, 0), ProcessCPU: 0, ReadBytes: 10, WriteBytes: 10}
	current := runtimeSample{At: time.Unix(0, int64(100*time.Millisecond)), ProcessCPU: 20 * time.Millisecond, ReadBytes: 30, WriteBytes: 70}

	got := classifyInterval(prev, current, false)

	if got.DiskReadWait != 20*time.Millisecond {
		t.Fatalf("DiskReadWait = %v, want %v", got.DiskReadWait, 20*time.Millisecond)
	}
	if got.DiskWriteWait != 60*time.Millisecond {
		t.Fatalf("DiskWriteWait = %v, want %v", got.DiskWriteWait, 60*time.Millisecond)
	}
}

func TestClassifyInterval_Idle(t *testing.T) {
	prev := runtimeSample{At: time.Unix(0, 0), ProcessCPU: 0}
	current := runtimeSample{At: time.Unix(0, int64(100*time.Millisecond)), ProcessCPU: 10 * time.Millisecond}

	got := classifyInterval(prev, current, false)

	if got.CPU != 10*time.Millisecond {
		t.Fatalf("CPU = %v, want %v", got.CPU, 10*time.Millisecond)
	}
	if got.Idle != 90*time.Millisecond {
		t.Fatalf("Idle = %v, want %v", got.Idle, 90*time.Millisecond)
	}
}

func TestRecordRequest_SanitizesURLAndCapturesContext(t *testing.T) {
	profile := &Profile{current: "collect", plugin: "blogroll"}
	requestURL, err := url.Parse("https://user:secret@example.com/feed.xml?token=123#frag")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	profile.recordRequest(&http.Request{Method: http.MethodGet, URL: requestURL}, &http.Response{StatusCode: http.StatusOK}, nil, 2*time.Second)

	if len(profile.requests) != 1 {
		t.Fatalf("len(requests) = %d, want 1", len(profile.requests))
	}
	got := profile.requests[0]
	if got.Stage != "collect" || got.Plugin != "blogroll" {
		t.Fatalf("request context = %+v, want stage/plugin collect/blogroll", got)
	}
	if got.URL != "https://example.com/feed.xml" {
		t.Fatalf("URL = %q, want %q", got.URL, "https://example.com/feed.xml")
	}
	if got.Status != http.StatusOK {
		t.Fatalf("Status = %d, want %d", got.Status, http.StatusOK)
	}
}

func TestRecordRequest_CapturesError(t *testing.T) {
	profile := &Profile{}
	requestURL, err := url.Parse("https://example.com/")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	profile.recordRequest(&http.Request{URL: requestURL}, nil, errors.New("timeout"), 500*time.Millisecond)

	if len(profile.requests) != 1 {
		t.Fatalf("len(requests) = %d, want 1", len(profile.requests))
	}
	if profile.requests[0].Error != "timeout" {
		t.Fatalf("Error = %q, want %q", profile.requests[0].Error, "timeout")
	}
}
