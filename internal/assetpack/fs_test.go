package assetpack

import (
	"archive/zip"
	"bytes"
	"embed"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

//go:embed testdata/tree
var testTree embed.FS

// embeddedNames lists every regular file in testTree with its embed path.
func embeddedNames(t *testing.T) []string {
	t.Helper()
	var names []string
	err := fs.WalkDir(testTree, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			names = append(names, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return names
}

type packFunc func(io.Writer, fs.FS, []string) error

var packFormats = []struct {
	name string
	pack packFunc
}{
	{"deflate", Write},
	{"solid", WriteSolid},
}

func packTestTree(t *testing.T, pack packFunc) (packed *FS, names []string) {
	t.Helper()
	names = embeddedNames(t)
	var buf bytes.Buffer
	if err := pack(&buf, testTree, names); err != nil {
		t.Fatalf("pack: %v", err)
	}
	return New(buf.String()), names
}

func TestFS_PassesFSTest(t *testing.T) {
	for _, format := range packFormats {
		t.Run(format.name, func(t *testing.T) {
			packed, names := packTestTree(t, format.pack)
			if err := fstest.TestFS(packed, names...); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestFS_MatchesEmbedFS checks that every observable property callers rely on
// matches embed.FS for the same tree.
func TestFS_MatchesEmbedFS(t *testing.T) {
	for _, format := range packFormats {
		t.Run(format.name, func(t *testing.T) {
			packed, _ := packTestTree(t, format.pack)
			err := fs.WalkDir(testTree, ".", func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				wantInfo, err := fs.Stat(testTree, p)
				if err != nil {
					return err
				}
				gotInfo, err := fs.Stat(packed, p)
				if err != nil {
					t.Errorf("Stat(%q): %v", p, err)
					return nil
				}
				if gotInfo.Name() != wantInfo.Name() || gotInfo.Size() != wantInfo.Size() ||
					gotInfo.Mode() != wantInfo.Mode() || !gotInfo.ModTime().Equal(wantInfo.ModTime()) ||
					gotInfo.IsDir() != wantInfo.IsDir() {
					t.Errorf("Stat(%q) = %v, want %v", p, fs.FormatFileInfo(gotInfo), fs.FormatFileInfo(wantInfo))
				}
				if d.IsDir() {
					want, err := testTree.ReadDir(p)
					if err != nil {
						return err
					}
					got, err := packed.ReadDir(p)
					if err != nil {
						t.Errorf("ReadDir(%q): %v", p, err)
						return nil
					}
					if len(got) != len(want) {
						t.Errorf("ReadDir(%q) len = %d, want %d", p, len(got), len(want))
						return nil
					}
					for i := range want {
						if got[i].Name() != want[i].Name() || got[i].Type() != want[i].Type() {
							t.Errorf("ReadDir(%q)[%d] = %s, want %s", p, i, fs.FormatDirEntry(got[i]), fs.FormatDirEntry(want[i]))
						}
					}
					return nil
				}
				want, err := testTree.ReadFile(p)
				if err != nil {
					return err
				}
				got, err := packed.ReadFile(p)
				if err != nil {
					t.Errorf("ReadFile(%q): %v", p, err)
					return nil
				}
				if !bytes.Equal(got, want) {
					t.Errorf("ReadFile(%q) content mismatch", p)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFS_Errors(t *testing.T) {
	packed, _ := packTestTree(t, Write)
	for _, name := range []string{"missing.txt", "testdata/tree/missing", "/abs", "../up", "testdata/tree/"} {
		if _, err := packed.Open(name); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Open(%q) error = %v, want ErrNotExist", name, err)
		}
		if _, err := testTree.Open(name); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("embed.FS Open(%q) error = %v, want ErrNotExist (test assumption)", name, err)
		}
	}
	if _, err := packed.ReadFile("testdata/tree/sub"); err == nil {
		t.Error("ReadFile(directory) succeeded, want error")
	}
	if _, err := packed.ReadDir("testdata/tree/a.txt"); err == nil {
		t.Error("ReadDir(file) succeeded, want error")
	}
	dir, err := packed.Open("testdata/tree")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dir.Read(make([]byte, 1)); err == nil {
		t.Error("Read(directory) succeeded, want error")
	}
}

func TestFS_ReadFileReturnsCopy(t *testing.T) {
	packed, _ := packTestTree(t, Write)
	first, err := packed.ReadFile("testdata/tree/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	first[0] = 'X'
	second, err := packed.ReadFile("testdata/tree/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(second) != "hello world\n" {
		t.Fatalf("ReadFile after caller mutation = %q", second)
	}
}

func TestFS_SeekAndReadAt(t *testing.T) {
	packed, _ := packTestTree(t, Write)
	f, err := packed.Open("testdata/tree/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	seeker, ok := f.(io.ReadSeeker)
	if !ok {
		t.Fatal("packed file does not implement io.Seeker")
	}
	readerAt, ok := f.(io.ReaderAt)
	if !ok {
		t.Fatal("packed file does not implement io.ReaderAt")
	}
	if pos, err := seeker.Seek(-6, io.SeekEnd); err != nil || pos != 6 {
		t.Fatalf("Seek(-6, End) = %d, %v", pos, err)
	}
	rest, err := io.ReadAll(seeker)
	if err != nil || string(rest) != "world\n" {
		t.Fatalf("read after seek = %q, %v", rest, err)
	}
	if _, err := seeker.Seek(-1, io.SeekStart); err == nil {
		t.Fatal("Seek before start succeeded")
	}
	buf := make([]byte, 5)
	if n, err := readerAt.ReadAt(buf, 0); err != nil || n != 5 || string(buf) != "hello" {
		t.Fatalf("ReadAt = %d, %v, %q", n, err, buf)
	}
}

// TestFS_ServesLikeEmbedFS checks net/http, which requires io.Seeker, serves
// identical responses from both file systems.
func TestFS_ServesLikeEmbedFS(t *testing.T) {
	packed, _ := packTestTree(t, Write)
	serve := func(fsys fs.FS, target string, header http.Header) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody)
		for k, v := range header {
			req.Header[k] = v
		}
		http.FileServer(http.FS(fsys)).ServeHTTP(rec, req)
		return rec
	}
	cases := []struct {
		target string
		header http.Header
	}{
		{"/testdata/tree/sub/style.css", nil},
		{"/testdata/tree/sub/style.css", http.Header{"Range": {"bytes=10-40"}}},
		{"/testdata/tree/sub/random.bin", nil},
		{"/testdata/tree/sub/", nil},
		{"/testdata/tree/missing.js", nil},
	}
	for _, tc := range cases {
		want := serve(testTree, tc.target, tc.header)
		got := serve(packed, tc.target, tc.header)
		if got.Code != want.Code || !bytes.Equal(got.Body.Bytes(), want.Body.Bytes()) {
			t.Errorf("%s: got %d (%d bytes), want %d (%d bytes)", tc.target, got.Code, got.Body.Len(), want.Code, want.Body.Len())
		}
		for _, h := range []string{"Content-Type", "Content-Length", "Content-Range", "Last-Modified"} {
			if got.Header().Get(h) != want.Header().Get(h) {
				t.Errorf("%s: header %s = %q, want %q", tc.target, h, got.Header().Get(h), want.Header().Get(h))
			}
		}
	}
}

func TestFS_SubAndWalk(t *testing.T) {
	packed, _ := packTestTree(t, WriteSolid)
	sub, err := fs.Sub(packed, "testdata/tree/sub")
	if err != nil {
		t.Fatal(err)
	}
	data, err := fs.ReadFile(sub, "deeper/page.html")
	if err != nil || string(data) != "<p>deep</p>\n" {
		t.Fatalf("Sub ReadFile = %q, %v", data, err)
	}
}

func TestWrite_DeterministicAndStoresIncompressible(t *testing.T) {
	names := embeddedNames(t)
	reversed := make([]string, len(names))
	for i, n := range names {
		reversed[len(names)-1-i] = n
	}
	var a, b bytes.Buffer
	if err := Write(&a, testTree, names); err != nil {
		t.Fatal(err)
	}
	if err := Write(&b, testTree, reversed); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Fatal("Write output depends on input order")
	}
	r, err := zip.NewReader(bytes.NewReader(a.Bytes()), int64(a.Len()))
	if err != nil {
		t.Fatal(err)
	}
	methods := map[string]uint16{}
	for _, f := range r.File {
		methods[f.Name] = f.Method
	}
	if methods["testdata/tree/sub/style.css"] != zip.Deflate {
		t.Error("compressible CSS was not deflated")
	}
	if methods["testdata/tree/sub/random.bin"] != zip.Store {
		t.Error("incompressible data was not stored")
	}
}

func TestWrite_RejectsInvalidInput(t *testing.T) {
	for _, names := range [][]string{
		{"testdata/tree/a.txt", "testdata/tree/a.txt"},
		{"../escape"},
		{"testdata/tree/missing"},
	} {
		if err := Write(io.Discard, testTree, names); err == nil {
			t.Errorf("Write(%q) succeeded, want error", names)
		}
	}
}

func TestNew_MalformedArchive(t *testing.T) {
	for _, data := range []string{"not a zip", "\x1f\x8bnot gzip"} {
		packed := New(data)
		if _, err := packed.Open("."); err == nil || !strings.Contains(err.Error(), "assetpack") {
			t.Errorf("Open on %q archive error = %v, want assetpack error", data, err)
		}
	}
}
