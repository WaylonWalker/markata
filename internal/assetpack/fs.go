package assetpack

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
)

var (
	errIsDirectory  = errors.New("is a directory")
	errNotDirectory = errors.New("not a directory")
)

const (
	// gzipMagic prefixes solid archives; zip archives start with "PK".
	gzipMagic = "\x1f\x8b"
	// maxEntrySize bounds one archive entry; embedded assets are far smaller.
	maxEntrySize = 1 << 30

	opOpen = "open"
	opRead = "read"
	opSeek = "seek"
)

// FS is a read-only file system backed by a packed zip archive. It mirrors
// the method set and observable behavior of embed.FS.
//
// The zero value is not usable; create one with [New].
type FS struct {
	data string

	once  sync.Once
	err   error
	nodes map[string]*node
}

// node is one file or synthesized directory inside the archive.
type node struct {
	name     string // full slash-separated path; "." for the root
	dir      bool
	children []*node // sorted by name; directories only
	zf       *zip.File
	size     int64 // uncompressed size; files only

	once    sync.Once
	content []byte
	err     error
}

var (
	_ fs.FS         = (*FS)(nil)
	_ fs.ReadDirFS  = (*FS)(nil)
	_ fs.ReadFileFS = (*FS)(nil)
)

// New returns a file system for a packed archive produced by [Write].
// The archive index is parsed lazily on first use, so New never fails;
// a malformed archive surfaces as an error from Open, ReadDir, or ReadFile.
func New(data string) *FS {
	return &FS{data: data}
}

func (f *FS) index() error {
	f.once.Do(func() {
		f.nodes, f.err = buildIndex(f.data)
	})
	return f.err
}

func buildIndex(data string) (map[string]*node, error) {
	var archive io.ReaderAt = strings.NewReader(data)
	size := int64(len(data))
	if strings.HasPrefix(data, gzipMagic) {
		// Solid archive from WriteSolid: inflate the whole zip once.
		gz, err := gzip.NewReader(strings.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("assetpack: read solid archive: %w", err)
		}
		raw, err := io.ReadAll(gz)
		if err != nil {
			return nil, fmt.Errorf("assetpack: read solid archive: %w", err)
		}
		archive = bytes.NewReader(raw)
		size = int64(len(raw))
	}
	r, err := zip.NewReader(archive, size)
	if err != nil {
		return nil, fmt.Errorf("assetpack: read archive: %w", err)
	}
	root := &node{name: ".", dir: true}
	nodes := map[string]*node{".": root}
	var ensureDir func(name string) (*node, error)
	ensureDir = func(name string) (*node, error) {
		if n, ok := nodes[name]; ok {
			if !n.dir {
				return nil, fmt.Errorf("assetpack: %s is both a file and a directory", name)
			}
			return n, nil
		}
		parent, err := ensureDir(path.Dir(name))
		if err != nil {
			return nil, err
		}
		n := &node{name: name, dir: true}
		nodes[name] = n
		parent.children = append(parent.children, n)
		return n, nil
	}
	for _, zf := range r.File {
		name := zf.Name
		if strings.HasSuffix(name, "/") {
			continue // directories are synthesized from file paths
		}
		if !fs.ValidPath(name) || name == "." {
			return nil, fmt.Errorf("assetpack: invalid archive path %q", name)
		}
		if _, ok := nodes[name]; ok {
			return nil, fmt.Errorf("assetpack: duplicate archive path %q", name)
		}
		if zf.UncompressedSize64 > maxEntrySize {
			return nil, fmt.Errorf("assetpack: archive entry %q is too large", name)
		}
		parent, err := ensureDir(path.Dir(name))
		if err != nil {
			return nil, err
		}
		n := &node{name: name, zf: zf, size: int64(zf.UncompressedSize64)}
		nodes[name] = n
		parent.children = append(parent.children, n)
	}
	for _, n := range nodes {
		if n.dir {
			slices.SortFunc(n.children, func(a, b *node) int { return strings.Compare(a.name, b.name) })
		}
	}
	return nodes, nil
}

func (n *node) bytes() ([]byte, error) {
	n.once.Do(func() {
		rc, err := n.zf.Open()
		if err != nil {
			n.err = err
			return
		}
		defer rc.Close()
		// Read exactly the recorded size, then require EOF: the zip reader
		// verifies the CRC-32 at EOF, and the bound rules out inflating more
		// than the index promised.
		content := make([]byte, n.size)
		if _, err := io.ReadFull(rc, content); err != nil {
			n.err = err
			return
		}
		if extra, err := rc.Read(make([]byte, 1)); extra != 0 || !errors.Is(err, io.EOF) {
			if err == nil || errors.Is(err, io.EOF) {
				err = errors.New("archive entry longer than recorded size")
			}
			n.err = err
			return
		}
		n.content = content
	})
	return n.content, n.err
}

func (f *FS) lookup(op, name string) (*node, error) {
	if err := f.index(); err != nil {
		return nil, &fs.PathError{Op: op, Path: name, Err: err}
	}
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
	}
	n, ok := f.nodes[name]
	if !ok {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
	}
	return n, nil
}

// Open opens the named file for reading. Regular files implement io.Seeker
// and io.ReaderAt; directories implement fs.ReadDirFile.
func (f *FS) Open(name string) (fs.File, error) {
	n, err := f.lookup(opOpen, name)
	if err != nil {
		return nil, err
	}
	if n.dir {
		return &openDir{n: n}, nil
	}
	data, err := n.bytes()
	if err != nil {
		return nil, &fs.PathError{Op: opOpen, Path: name, Err: err}
	}
	return &openFile{n: n, r: bytes.NewReader(data)}, nil
}

// ReadDir reads and returns the entire named directory, sorted by name.
func (f *FS) ReadDir(name string) ([]fs.DirEntry, error) {
	n, err := f.lookup(opOpen, name)
	if err != nil {
		return nil, err
	}
	if !n.dir {
		return nil, &fs.PathError{Op: opRead, Path: name, Err: errNotDirectory}
	}
	entries := make([]fs.DirEntry, len(n.children))
	for i, c := range n.children {
		entries[i] = info{c}
	}
	return entries, nil
}

// ReadFile reads and returns a copy of the content of the named file.
func (f *FS) ReadFile(name string) ([]byte, error) {
	n, err := f.lookup(opOpen, name)
	if err != nil {
		return nil, err
	}
	if n.dir {
		return nil, &fs.PathError{Op: opRead, Path: name, Err: errIsDirectory}
	}
	data, err := n.bytes()
	if err != nil {
		return nil, &fs.PathError{Op: opRead, Path: name, Err: err}
	}
	return bytes.Clone(data), nil
}

// info implements fs.FileInfo and fs.DirEntry the way embed.FS does.
type info struct{ n *node }

var (
	_ fs.FileInfo = info{}
	_ fs.DirEntry = info{}
)

func (i info) Name() string {
	if i.n.name == "." {
		return "."
	}
	return path.Base(i.n.name)
}

func (i info) Size() int64 {
	return i.n.size
}

func (i info) Mode() fs.FileMode {
	if i.n.dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}

func (i info) Type() fs.FileMode          { return i.Mode().Type() }
func (i info) ModTime() time.Time         { return time.Time{} }
func (i info) IsDir() bool                { return i.n.dir }
func (i info) Sys() any                   { return nil }
func (i info) Info() (fs.FileInfo, error) { return i, nil }
func (i info) String() string             { return fs.FormatFileInfo(i) }

// openFile is an open regular file.
type openFile struct {
	n *node
	r *bytes.Reader
}

var (
	_ io.Seeker   = (*openFile)(nil)
	_ io.ReaderAt = (*openFile)(nil)
)

func (f *openFile) Stat() (fs.FileInfo, error) { return info{f.n}, nil }
func (f *openFile) Close() error               { return nil }
func (f *openFile) Read(b []byte) (int, error) { return f.r.Read(b) }

func (f *openFile) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart, io.SeekCurrent, io.SeekEnd:
	default:
		return 0, &fs.PathError{Op: opSeek, Path: f.n.name, Err: fs.ErrInvalid}
	}
	var abs int64
	switch whence {
	case io.SeekStart:
		abs = offset
	case io.SeekCurrent:
		abs = f.r.Size() - int64(f.r.Len()) + offset
	case io.SeekEnd:
		abs = f.r.Size() + offset
	}
	if abs < 0 || abs > f.r.Size() {
		return 0, &fs.PathError{Op: opSeek, Path: f.n.name, Err: fs.ErrInvalid}
	}
	return f.r.Seek(abs, io.SeekStart)
}

func (f *openFile) ReadAt(b []byte, offset int64) (int, error) {
	if offset < 0 || offset > f.r.Size() {
		return 0, &fs.PathError{Op: opRead, Path: f.n.name, Err: fs.ErrInvalid}
	}
	return f.r.ReadAt(b, offset)
}

// openDir is an open directory.
type openDir struct {
	n      *node
	offset int
}

var _ fs.ReadDirFile = (*openDir)(nil)

func (d *openDir) Stat() (fs.FileInfo, error) { return info{d.n}, nil }
func (d *openDir) Close() error               { return nil }

func (d *openDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: opRead, Path: d.n.name, Err: errIsDirectory}
}

func (d *openDir) ReadDir(count int) ([]fs.DirEntry, error) {
	n := len(d.n.children) - d.offset
	if n == 0 {
		if count <= 0 {
			return nil, nil
		}
		return nil, io.EOF
	}
	if count > 0 && n > count {
		n = count
	}
	list := make([]fs.DirEntry, n)
	for i := range list {
		list[i] = info{d.n.children[d.offset+i]}
	}
	d.offset += n
	return list, nil
}
