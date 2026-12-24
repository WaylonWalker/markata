package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReleaseArtifacts_ShipThirdPartyNotices checks that every binary
// distribution channel carries the vendored third-party license and NOTICE
// files (Apache-2.0 section 4(d) requires the NOTICE with binaries).
func TestReleaseArtifacts_ShipThirdPartyNotices(t *testing.T) {
	root := repoRoot(t)
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return string(data)
	}

	notices, err := filepath.Glob(filepath.Join(root, "third_party", "*", "NOTICE"))
	if err != nil || len(notices) == 0 {
		t.Fatalf("expected vendored NOTICE files under third_party/: %v", err)
	}

	goreleaser := read(".goreleaser.yml")
	_, archiveSection, found := strings.Cut(goreleaser, "\narchives:")
	if !found {
		t.Fatal(".goreleaser.yml has no archives section")
	}
	archiveSection, _, _ = strings.Cut(archiveSection, "\nchecksum:")
	archives := strings.Count(archiveSection, "\n  - id:")
	if archives == 0 || strings.Count(goreleaser, "- third_party/**/*") < archives {
		t.Fatalf(".goreleaser.yml: every archive must list third_party/**/* in files (archives=%d)", archives)
	}

	dockerfile := read("Dockerfile")
	binaryCopies := strings.Count(dockerfile, "COPY --from=builder /app/markata-go ")
	if strings.Count(dockerfile, "COPY --from=builder /app/third_party ") != binaryCopies {
		t.Fatalf("Dockerfile: each image that copies the binary must copy third_party notices too")
	}

	wheel := read("scripts/add-python-renderer-to-wheels.py")
	check := read("scripts/check-pypi-wheels.py")
	for _, notice := range notices {
		dir, err := filepath.Rel(root, filepath.Dir(notice))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"LICENSE", "NOTICE"} {
			want := filepath.ToSlash(filepath.Join(dir, name))
			if !strings.Contains(wheel, want) || !strings.Contains(check, want) {
				t.Fatalf("PyPI wheels must ship and verify %s", want)
			}
		}
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := os.Getwd()
	if err != nil {
		t.Fatalf("get test working directory: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			return root
		}
		parent := filepath.Dir(root)
		if parent == root {
			t.Fatal("could not find module go.mod from test working directory")
		}
		root = parent
	}
}
