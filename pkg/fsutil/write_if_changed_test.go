package fsutil

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// backdate sets an old mtime so a rewrite within the same clock tick is
// still detectable on filesystems with coarse timestamps.
func backdate(t *testing.T, path string) time.Time {
	t.Helper()
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	return info.ModTime()
}

func modTime(t *testing.T, path string) time.Time {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	return info.ModTime()
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return data
}

// writers runs each scenario against every helper variant.
func writers(t *testing.T) map[string]func(dir, name string, data []byte) (bool, error) {
	t.Helper()
	return map[string]func(dir, name string, data []byte) (bool, error){
		"in-place": func(dir, name string, data []byte) (bool, error) {
			return WriteFileIfChanged(filepath.Join(dir, name), data, 0o644)
		},
		"atomic": func(dir, name string, data []byte) (bool, error) {
			return WriteFileAtomicIfChanged(filepath.Join(dir, name), data, 0o644)
		},
		"root": func(dir, name string, data []byte) (bool, error) {
			root, err := os.OpenRoot(dir)
			if err != nil {
				return false, err
			}
			defer root.Close()
			return RootWriteFileIfChanged(root, name, data, 0o644)
		},
	}
}

func TestWriteFileIfChanged_SameContentSkipsWriteAndKeepsMtime(t *testing.T) {
	for name, write := range writers(t) {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "a.txt")
			data := []byte("hello world")
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			before := backdate(t, path)

			written, err := write(dir, "a.txt", append([]byte(nil), data...))
			if err != nil {
				t.Fatalf("write: %v", err)
			}
			if written {
				t.Fatal("written = true for identical content, want false")
			}
			if after := modTime(t, path); !after.Equal(before) {
				t.Fatalf("mtime changed from %v to %v for identical content", before, after)
			}
		})
	}
}

func TestWriteFileIfChanged_ChangedContentWrites(t *testing.T) {
	cases := map[string]struct{ old, new []byte }{
		"same size":   {[]byte("hello world"), []byte("hello WORLD")},
		"longer":      {[]byte("short"), []byte("much longer content")},
		"shorter":     {[]byte("much longer content"), []byte("short")},
		"to empty":    {[]byte("content"), []byte{}},
		"large chunk": {bytes.Repeat([]byte("a"), 3*compareChunkSize+7), append(bytes.Repeat([]byte("a"), 3*compareChunkSize+6), 'b')},
	}
	for name, write := range writers(t) {
		for caseName, tc := range cases {
			t.Run(name+"/"+caseName, func(t *testing.T) {
				dir := t.TempDir()
				path := filepath.Join(dir, "a.txt")
				if err := os.WriteFile(path, tc.old, 0o600); err != nil {
					t.Fatal(err)
				}
				before := backdate(t, path)

				written, err := write(dir, "a.txt", tc.new)
				if err != nil {
					t.Fatalf("write: %v", err)
				}
				if !written {
					t.Fatal("written = false for changed content, want true")
				}
				if got := readFile(t, path); !bytes.Equal(got, tc.new) {
					t.Fatalf("content = %q, want %q", got, tc.new)
				}
				if after := modTime(t, path); after.Equal(before) {
					t.Fatal("mtime unchanged after a content change")
				}
			})
		}
	}
}

func TestWriteFileIfChanged_MissingFileWrites(t *testing.T) {
	for name, write := range writers(t) {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			written, err := write(dir, "new.txt", []byte("x"))
			if err != nil {
				t.Fatalf("write: %v", err)
			}
			if !written {
				t.Fatal("written = false for a missing file, want true")
			}
			if got := readFile(t, filepath.Join(dir, "new.txt")); string(got) != "x" {
				t.Fatalf("content = %q", got)
			}
		})
	}
}

func TestWriteFileAtomicIfChanged_ReplacesFileAtomically(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Capture identity from an opened handle, then close it before replacing:
	// Windows defers identity lookup for os.Stat results.
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	oldInfo, err := f.Stat()
	f.Close()
	if err != nil {
		t.Fatal(err)
	}

	written, err := WriteFileAtomicIfChanged(path, []byte("new"), 0o644)
	if err != nil || !written {
		t.Fatalf("written=%v err=%v, want true nil", written, err)
	}
	newInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(oldInfo, newInfo) {
		t.Fatal("atomic write reused the original file; want a renamed replacement")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("directory has %d entries, want only the target (temporary file leaked)", len(entries))
	}
}

func TestWriteFileAtomicIfChanged_FixesModeWithoutRewrite(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(path, []byte("same"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := backdate(t, path)
	written, err := WriteFileAtomicIfChanged(path, []byte("same"), 0o644)
	if err != nil || written {
		t.Fatalf("written=%v err=%v, want false nil", written, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %v, want 0644", info.Mode().Perm())
	}
	if !info.ModTime().Equal(before) {
		t.Fatal("mtime changed when only the mode was corrected")
	}
}

func TestWriteFileIfChanged_DirectoryIsNotEqual(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if SameContent(filepath.Join(dir, "sub"), nil) {
		t.Fatal("a directory must never compare equal to file content")
	}
}

func TestSameFileContent(t *testing.T) {
	dir := t.TempDir()
	big := bytes.Repeat([]byte("0123456789"), compareChunkSize/5)
	bigChanged := append([]byte(nil), big...)
	bigChanged[len(bigChanged)-1] = 'x'
	cases := []struct {
		name string
		a, b []byte
		want bool
	}{
		{"equal small", []byte("abc"), []byte("abc"), true},
		{"equal multi-chunk", big, append([]byte(nil), big...), true},
		{"empty", nil, nil, true},
		{"different size", []byte("abc"), []byte("abcd"), false},
		{"different last byte", big, bigChanged, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			aPath := filepath.Join(dir, tc.name+"-a")
			bPath := filepath.Join(dir, tc.name+"-b")
			if err := os.WriteFile(aPath, tc.a, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(bPath, tc.b, 0o600); err != nil {
				t.Fatal(err)
			}
			a, err := os.Open(aPath)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			b, err := os.Open(bPath)
			if err != nil {
				t.Fatal(err)
			}
			defer b.Close()
			got, err := SameFileContent(a, b)
			if err != nil {
				t.Fatalf("SameFileContent: %v", err)
			}
			if got != tc.want {
				t.Fatalf("SameFileContent = %v, want %v", got, tc.want)
			}
		})
	}
}
