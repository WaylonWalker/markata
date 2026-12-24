// Package fsutil provides small filesystem helpers shared by build plugins.
//
// # Unchanged Writes
//
// Warm builds regenerate many outputs whose bytes do not change. Rewriting
// them costs I/O, changes modification times, and makes deploy tools that
// compare mtimes upload files again. The helpers in this package compare the
// existing file with the new bytes first (size, then content) and skip the
// write when they match:
//
//	written, err := fsutil.WriteFileIfChanged(path, data, 0o644)
//
// A missing, unreadable, or non-regular destination is never treated as equal,
// so the normal write path still runs and reports any real error.
package fsutil

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

const compareChunkSize = 64 * 1024

var compareBufferPool = sync.Pool{
	New: func() any {
		buf := make([]byte, compareChunkSize)
		return &buf
	},
}

// getCompareBuffer returns a pooled comparison buffer and its release func.
func getCompareBuffer() (buf []byte, release func()) {
	bufPtr, ok := compareBufferPool.Get().(*[]byte)
	if !ok || bufPtr == nil || len(*bufPtr) != compareChunkSize {
		fresh := make([]byte, compareChunkSize)
		bufPtr = &fresh
	}
	return *bufPtr, func() { compareBufferPool.Put(bufPtr) }
}

// SameContent reports whether path is a regular file that holds exactly data.
// Any error while inspecting the file returns false so callers fall back to
// writing, which surfaces the real error.
func SameContent(path string, data []byte) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	return fileHasContent(f, data)
}

// RootSameContent is SameContent for a name inside an os.Root.
func RootSameContent(root *os.Root, name string, data []byte) bool {
	f, err := root.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	return fileHasContent(f, data)
}

// fileHasContent compares an open file with data: size first, then bytes.
func fileHasContent(f *os.File, data []byte) bool {
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(data)) {
		return false
	}
	equal, err := readerEquals(f, data)
	return err == nil && equal
}

// SameFileContent reports whether two open regular files hold identical
// bytes. It compares sizes before reading. Both files are read from their
// current offsets; callers that reuse a file afterwards must seek it.
func SameFileContent(a, b *os.File) (bool, error) {
	aInfo, err := a.Stat()
	if err != nil {
		return false, err
	}
	bInfo, err := b.Stat()
	if err != nil {
		return false, err
	}
	if !aInfo.Mode().IsRegular() || !bInfo.Mode().IsRegular() || aInfo.Size() != bInfo.Size() {
		return false, nil
	}

	aBuf, releaseA := getCompareBuffer()
	defer releaseA()
	bBuf, releaseB := getCompareBuffer()
	defer releaseB()

	for {
		an, aErr := io.ReadFull(a, aBuf)
		bn, bErr := io.ReadFull(b, bBuf)
		if an != bn || !bytes.Equal(aBuf[:an], bBuf[:bn]) {
			return false, nil
		}
		aDone := errors.Is(aErr, io.EOF) || errors.Is(aErr, io.ErrUnexpectedEOF)
		bDone := errors.Is(bErr, io.EOF) || errors.Is(bErr, io.ErrUnexpectedEOF)
		if aErr != nil && !aDone {
			return false, aErr
		}
		if bErr != nil && !bDone {
			return false, bErr
		}
		if aDone || bDone {
			return aDone && bDone, nil
		}
	}
}

// readerEquals streams r and reports whether it yields exactly data.
func readerEquals(r io.Reader, data []byte) (bool, error) {
	buf, release := getCompareBuffer()
	defer release()

	offset := 0
	for {
		n, err := io.ReadFull(r, buf)
		if n > 0 {
			if offset+n > len(data) || !bytes.Equal(buf[:n], data[offset:offset+n]) {
				return false, nil
			}
			offset += n
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return offset == len(data), nil
		}
		if err != nil {
			return false, err
		}
	}
}

// WriteFileIfChanged writes data to path with os.WriteFile semantics unless
// path already holds exactly data. It reports whether a write happened. An
// unchanged file keeps its modification time and mode.
func WriteFileIfChanged(path string, data []byte, perm os.FileMode) (bool, error) {
	if SameContent(path, data) {
		return false, nil
	}
	if err := os.WriteFile(path, data, perm); err != nil {
		return false, err
	}
	return true, nil
}

// RootWriteFileIfChanged is WriteFileIfChanged for a name inside an os.Root,
// so callers keep the root's path-containment guarantees.
func RootWriteFileIfChanged(root *os.Root, name string, data []byte, perm os.FileMode) (bool, error) {
	if RootSameContent(root, name, data) {
		return false, nil
	}
	if err := root.WriteFile(name, data, perm); err != nil {
		return false, err
	}
	return true, nil
}

// WriteFileAtomicIfChanged replaces path through a temporary file in the
// same directory and a rename, unless path already holds exactly data.
// Readers never observe a partially written file. When the bytes match, the
// file is left in place; on Unix its permission bits are corrected to perm
// if they differ, which does not change the modification time.
func WriteFileAtomicIfChanged(path string, data []byte, perm os.FileMode) (bool, error) {
	if f, err := os.Open(path); err == nil {
		same := fileHasContent(f, data)
		var mode os.FileMode
		if info, statErr := f.Stat(); statErr == nil {
			mode = info.Mode().Perm()
		}
		// Close before any replacement: Windows cannot rename over an open file.
		_ = f.Close()
		if same {
			if runtime.GOOS != "windows" && mode != perm.Perm() {
				if err := os.Chmod(path, perm.Perm()); err != nil {
					return false, err
				}
			}
			return false, nil
		}
	}
	if err := WriteFileAtomic(path, data, perm); err != nil {
		return false, err
	}
	return true, nil
}

// WriteFileAtomic replaces path through a temporary file in the same
// directory and a rename.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary file for %s: %w", path, err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temporary file for %s: %w", path, err)
	}
	if err := tmp.Chmod(perm.Perm()); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temporary file for %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary file for %s: %w", path, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}

// IsUnsharedWithPerm reports whether path is a regular file with exactly the
// permission bits perm and no other hard links. Callers that normally publish
// by atomic replacement use it to decide that leaving identical bytes in place
// keeps the same guarantees: normal permissions, and no inode shared with a
// release snapshot that a later in-place write could corrupt. Platforms that
// do not report link counts (such as Windows) always return false, so those
// callers keep republishing there.
func IsUnsharedWithPerm(path string, perm os.FileMode) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != perm.Perm() {
		return false
	}
	links, ok := LinkCount(info)
	return ok && links == 1
}
