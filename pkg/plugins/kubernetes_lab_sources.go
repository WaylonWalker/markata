package plugins

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	labSourceMaxBytes        = 1 << 20
	labGitTimeout            = 30 * time.Second
	labFixtureSelectorMatch  = "selector-match"
	labFixtureSelectorBroken = "selector-mismatch"
	labGitHubHost            = "github.com"
	labHTTPScheme            = "https"
	labSourceCacheVersion    = 2
	labSourceCacheMaxBytes   = 4096
	labArchiveMaxEntries     = 256
	labFixtureContract       = "selector-fixtures-v1"
)

var labCommitID = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
var labGitHubSegment = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

type labSourceSpec struct {
	Path         string `yaml:"path"`
	Repository   string `yaml:"repository"`
	Commit       string `yaml:"commit"`
	Subdirectory string `yaml:"subdirectory"`
}

type labSourceCache struct {
	Version      int    `json:"version"`
	Repository   string `json:"repository"`
	Commit       string `json:"commit"`
	Subdirectory string `json:"subdirectory"`
	Digest       string `json:"digest"`
	Fixture      string `json:"fixture"`
	Contract     string `json:"contract"`
}

type labArchiveFile struct {
	name string
	data []byte
}

func resolveLabSource(spec labSourceSpec, articleDir, cacheDir string) (string, error) {
	return resolveLabSourceWithFetch(spec, articleDir, cacheDir, fetchLabGitSource)
}

func resolveLabSourceWithFetch(spec labSourceSpec, articleDir, cacheDir string, fetch func(labSourceSpec) ([]byte, error)) (string, error) {
	local := spec.Path != ""
	remote := spec.Repository != "" || spec.Commit != "" || spec.Subdirectory != ""
	if local == remote {
		return "", errors.New("source must set either path or repository, commit, and subdirectory")
	}
	if local {
		if spec.Path == "" || strings.TrimSpace(spec.Path) != spec.Path {
			return "", errors.New("invalid local source path")
		}
		data, err := readLocalLabSource(articleDir, spec.Path)
		if err != nil {
			return "", err
		}
		return matchLabSourceBytes(data)
	}
	if err := validateLabGitSource(spec); err != nil {
		return "", err
	}
	cacheTrusted := prepareLabSourceCache(cacheDir)
	if cacheTrusted {
		if fixture, ok := loadLabSourceCache(cacheDir, spec); ok {
			return fixture, nil
		}
	}
	data, err := fetch(spec)
	if err != nil {
		return "", errors.New("pinned Git source could not be resolved")
	}
	fixture, err := matchLabSourceBytes(data)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(data)
	if !cacheTrusted {
		return fixture, nil
	}
	if err := saveLabSourceCache(cacheDir, spec, hex.EncodeToString(digest[:]), fixture); err != nil {
		return "", errors.New("could not save private source cache")
	}
	return fixture, nil
}

func validateLabGitSource(spec labSourceSpec) error {
	u, err := url.Parse(spec.Repository)
	if err != nil || u.Scheme != labHTTPScheme || u.Hostname() != labGitHubHost || u.Port() != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return errors.New("repository must be a public GitHub HTTPS URL without credentials, query, or fragment")
	}
	if strings.Contains(u.Path, "\\") || strings.Contains(u.Path, "..") {
		return errors.New("invalid Git repository URL")
	}
	parts := strings.Split(strings.TrimPrefix(u.EscapedPath(), "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return errors.New("github source must name one owner and repository")
	}
	if err := validateLabGitHubSegments(parts); err != nil {
		return err
	}
	if !labCommitID.MatchString(spec.Commit) {
		return errors.New("source requires a full immutable 40-character commit ID")
	}
	if !validLabRepoPath(spec.Subdirectory) || spec.Subdirectory == "." {
		return errors.New("invalid Git subdirectory")
	}
	return nil
}

func validateLabGitHubSegments(parts []string) error {
	for _, part := range parts {
		decoded, decodeErr := url.PathUnescape(part)
		if decodeErr != nil || decoded == "." || decoded == ".." || !labGitHubSegment.MatchString(decoded) || strings.ContainsAny(decoded, "/\\%\x00\r\n") {
			return errors.New("invalid GitHub owner or repository path")
		}
	}
	return nil
}

func validLabRepoPath(value string) bool {
	return value != "" && !strings.HasPrefix(value, "/") && !strings.Contains(value, "\\") && path.Clean(value) == value && value != ".." && !strings.HasPrefix(value, "../")
}

func readLocalLabSource(articleDir, sourcePath string) ([]byte, error) {
	target, err := resolveLocalLabPath(articleDir, sourcePath)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(target)
	if err != nil {
		return nil, errors.New("local source is unavailable")
	}
	if !info.IsDir() {
		if !info.Mode().IsRegular() {
			return nil, errors.New("local source must be a regular file or directory")
		}
		if !isLabYAML(target) {
			return nil, errors.New("local source file must have a .yaml or .yml extension")
		}
		return readLabFile(target)
	}
	return readLocalLabDirectory(target)
}

func resolveLocalLabPath(articleDir, sourcePath string) (string, error) {
	if filepath.IsAbs(sourcePath) || strings.Contains(sourcePath, "\\") {
		return "", errors.New("local source path must be relative to the article")
	}
	for _, part := range strings.Split(filepath.ToSlash(sourcePath), "/") {
		if part == ".." {
			return "", errors.New("local source path must not contain traversal")
		}
	}
	clean := filepath.Clean(filepath.FromSlash(sourcePath))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", errors.New("local source path escapes the article directory")
	}
	base, err := filepath.Abs(articleDir)
	if err != nil {
		return "", errors.New("invalid article directory")
	}
	base, err = filepath.EvalSymlinks(base)
	if err != nil {
		return "", errors.New("article directory is unavailable")
	}
	target := filepath.Join(base, clean)
	current := base
	for _, part := range strings.Split(clean, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, lstatErr := os.Lstat(current)
		if lstatErr != nil {
			return "", errors.New("local source is missing")
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("local source must not contain symlinks")
		}
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", errors.New("local source is missing")
	}
	rel, err := filepath.Rel(base, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", errors.New("local source escapes the article directory")
	}
	return resolved, nil
}

func readLocalLabDirectory(resolved string) ([]byte, error) {
	var files []string
	err := filepath.WalkDir(resolved, func(file string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return errors.New("local source directory is unavailable")
		}
		if file == resolved {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("local source directory contains a symlink")
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return errors.New("local source directory contains a special file")
		}
		if !isLabYAML(file) {
			return nil
		}
		files = append(files, file)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool {
		return filepath.ToSlash(files[i]) < filepath.ToSlash(files[j])
	})
	var combined bytes.Buffer
	for _, file := range files {
		data, err := readLabFile(file)
		if err != nil {
			return nil, err
		}
		if combined.Len()+len(data)+len("\n---\n") > labSourceMaxBytes {
			return nil, errors.New("local source exceeds 1 MiB")
		}
		combined.Write(data)
		combined.WriteString("\n---\n")
	}
	if len(files) == 0 {
		return nil, errors.New("local source directory has no YAML files")
	}
	return combined.Bytes(), nil
}

func readLabFile(file string) ([]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, errors.New("local source file is unavailable")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, labSourceMaxBytes+1))
	if err != nil || len(data) > labSourceMaxBytes {
		return nil, errors.New("local source exceeds 1 MiB or could not be read")
	}
	return data, nil
}

func isLabYAML(file string) bool {
	ext := strings.ToLower(filepath.Ext(file))
	return ext == ".yaml" || ext == ".yml"
}

func matchLabSourceBytes(data []byte) (string, error) {
	if len(data) > labSourceMaxBytes {
		return "", errors.New("manifest source exceeds 1 MiB")
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var resources []any
	for {
		var document yaml.Node
		if err := decoder.Decode(&document); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return "", errors.New("manifest source contains invalid YAML")
		}
		if !validLabSourceYAML(&document) {
			return "", errors.New("manifest source contains unsupported YAML syntax")
		}
		var resource any
		if err := document.Decode(&resource); err != nil {
			return "", errors.New("manifest source contains invalid YAML")
		}
		if resource == nil {
			continue
		}
		if containsLabSecret(resource) {
			return "", errors.New("manifest source contains a Secret or credential field")
		}
		resources = append(resources, resource)
		if len(resources) > 2 {
			return "", errors.New("manifest source must contain exactly the two fixed resources")
		}
	}
	if len(resources) != 2 {
		return "", errors.New("manifest source must contain exactly the two fixed resources")
	}
	ordered := [2]any{resources[0], resources[1]}
	var fixtures map[string][2]any
	if err := yaml.Unmarshal(labFixtureJSON, &fixtures); err != nil {
		return "", errors.New("fixed fixture data is invalid")
	}
	for name, fixture := range fixtures {
		if (name == labFixtureSelectorMatch || name == labFixtureSelectorBroken) && reflect.DeepEqual(ordered, fixture) {
			return name, nil
		}
	}
	return "", errors.New("manifest source does not match a fixed selector fixture")
}

func validLabSourceYAML(node *yaml.Node) bool {
	if node.Kind == yaml.AliasNode || node.Tag == "!!merge" {
		return false
	}
	switch node.Tag {
	case "", "!!map", "!!seq", "!!str", "!!int", "!!float", "!!bool", "!!null":
	default:
		return false
	}
	for _, child := range node.Content {
		if !validLabSourceYAML(child) {
			return false
		}
	}
	return true
}

func containsLabSecret(value any) bool {
	sensitive := map[string]bool{"secret": true, "secrets": true, "stringdata": true, "password": true, "passwd": true, "token": true, "credential": true, "credentials": true, "kubeconfig": true, "clientkey": true, "privatekey": true}
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if sensitive[strings.ToLower(strings.ReplaceAll(key, "_", ""))] || strings.EqualFold(key, "kind") && strings.EqualFold(fmt.Sprint(child), "Secret") || containsLabSecret(child) {
				return true
			}
		}
	case map[any]any:
		for key, child := range typed {
			if sensitive[strings.ToLower(strings.ReplaceAll(fmt.Sprint(key), "_", ""))] || strings.EqualFold(fmt.Sprint(key), "kind") && strings.EqualFold(fmt.Sprint(child), "Secret") || containsLabSecret(child) {
				return true
			}
		}
	case []any:
		for _, child := range typed {
			if containsLabSecret(child) {
				return true
			}
		}
	}
	return false
}

func fetchLabGitSource(spec labSourceSpec) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), labGitTimeout)
	defer cancel()
	return fetchLabGitSourceWithContext(ctx, spec)
}

func fetchLabGitSourceWithContext(ctx context.Context, spec labSourceSpec) ([]byte, error) {
	return fetchLabGitSourceWithClient(ctx, spec, &http.Client{})
}

func fetchLabGitSourceWithClient(ctx context.Context, spec labSourceSpec, client *http.Client) ([]byte, error) {
	if err := validateLabGitSource(spec); err != nil {
		return nil, err
	}
	u, err := url.Parse(spec.Repository)
	if err != nil {
		return nil, errors.New("pinned source URL is invalid")
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	repository := strings.TrimSuffix(parts[1], ".git")
	archivePath := "/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(repository) + "/legacy.tar.gz/" + strings.ToLower(spec.Commit)
	archiveURL := (&url.URL{Scheme: labHTTPScheme, Host: "codeload.github.com", Path: archivePath}).String()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, archiveURL, http.NoBody)
	if err != nil {
		return nil, errors.New("pinned Git source request failed")
	}
	request.Header.Set("Accept-Encoding", "identity")
	pinnedClient := *client
	pinnedClient.CheckRedirect = labPinnedRedirect(archivePath)
	response, err := pinnedClient.Do(request)
	if err != nil {
		return nil, errors.New("pinned Git source could not be downloaded")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("pinned Git source could not be downloaded")
	}
	compressed, err := io.ReadAll(io.LimitReader(response.Body, labSourceMaxBytes+1))
	if err != nil || len(compressed) > labSourceMaxBytes || ctx.Err() != nil {
		return nil, errors.New("pinned Git download exceeds 1 MiB or timed out")
	}
	gz, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, errors.New("pinned Git archive is invalid")
	}
	tarData, err := io.ReadAll(io.LimitReader(gz, labSourceMaxBytes+1))
	closeErr := gz.Close()
	if err != nil || closeErr != nil || len(tarData) > labSourceMaxBytes || ctx.Err() != nil {
		return nil, errors.New("expanded Git archive exceeds 1 MiB or timed out")
	}
	return readLabTar(tarData, spec.Subdirectory)
}

func labPinnedRedirect(archivePath string) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != labHTTPScheme || req.URL.Host != "codeload.github.com" || req.URL.EscapedPath() != archivePath || req.URL.RawQuery != "" || req.URL.Fragment != "" || req.URL.User != nil || len(via) > 3 {
			return errors.New("pinned source redirect rejected")
		}
		return nil
	}
}

func readLabTar(data []byte, subdirectory string) ([]byte, error) {
	reader := tar.NewReader(bytes.NewReader(data))
	root := ""
	var files []labArchiveFile
	seen := make(map[string]struct{})
	entryCount := 0
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errors.New("archive contains an invalid entry")
		}
		entryCount++
		if entryCount > labArchiveMaxEntries {
			return nil, errors.New("archive contains too many entries")
		}
		name, selectedRoot, nextRoot, selected, err := labTarEntryPath(header.Name, root, subdirectory)
		if err != nil {
			return nil, err
		}
		root = nextRoot
		if !selected {
			continue
		}
		if name == selectedRoot || strings.HasPrefix(selectedRoot, name+"/") {
			if header.Typeflag != tar.TypeDir {
				return nil, errors.New("archive selected path has a non-directory ancestor")
			}
			continue
		}
		if header.Typeflag == tar.TypeDir {
			continue
		}
		if header.Typeflag != tar.TypeReg {
			return nil, errors.New("source subdirectory contains a symlink or special file")
		}
		if !isLabYAML(name) {
			continue
		}
		file, err := readLabTarFile(reader, header, name, selectedRoot)
		if err != nil {
			return nil, err
		}
		if _, duplicate := seen[file.name]; duplicate {
			return nil, errors.New("archive contains duplicate source paths")
		}
		seen[file.name] = struct{}{}
		files = append(files, file)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	var combined bytes.Buffer
	for _, file := range files {
		if combined.Len()+len(file.data)+len("\n---\n") > labSourceMaxBytes {
			return nil, errors.New("source exceeds 1 MiB")
		}
		combined.Write(file.data)
		combined.WriteString("\n---\n")
	}
	if len(files) == 0 {
		return nil, errors.New("source subdirectory has no YAML files")
	}
	return combined.Bytes(), nil
}

func labTarEntryPath(rawName, root, subdirectory string) (name, selectedRoot, nextRoot string, selected bool, err error) {
	name = path.Clean(rawName)
	originalName := strings.TrimSuffix(rawName, "/")
	if name != originalName || strings.Contains(name, "\\") || path.IsAbs(name) || name == "." || name == ".." || strings.HasPrefix(name, "../") {
		return "", "", "", false, errors.New("archive contains an unsafe path")
	}
	parts := strings.Split(name, "/")
	nextRoot = root
	if nextRoot == "" {
		nextRoot = parts[0]
	}
	if parts[0] != nextRoot {
		return "", "", "", false, errors.New("archive contains multiple roots")
	}
	selectedRoot = path.Join(nextRoot, subdirectory)
	selected = name == nextRoot || name == selectedRoot || strings.HasPrefix(selectedRoot, name+"/") || strings.HasPrefix(name, selectedRoot+"/")
	return name, selectedRoot, nextRoot, selected, nil
}

func readLabTarFile(reader io.Reader, header *tar.Header, name, selectedRoot string) (labArchiveFile, error) {
	if header.Size < 0 || header.Size > labSourceMaxBytes {
		return labArchiveFile{}, errors.New("source exceeds 1 MiB")
	}
	body, err := io.ReadAll(io.LimitReader(reader, labSourceMaxBytes+1))
	if err != nil || len(body) > labSourceMaxBytes {
		return labArchiveFile{}, errors.New("source file exceeds 1 MiB")
	}
	return labArchiveFile{name: strings.TrimPrefix(name, selectedRoot+"/"), data: body}, nil
}

func labSourceCachePath(cacheDir string, spec labSourceSpec) string {
	key := sha256.Sum256([]byte(spec.Repository + "\x00" + strings.ToLower(spec.Commit) + "\x00" + spec.Subdirectory + "\x00" + labFixtureContract))
	return filepath.Join(cacheDir, "kubernetes-labs", hex.EncodeToString(key[:])+".json")
}

func loadLabSourceCache(cacheDir string, spec labSourceSpec) (string, bool) {
	if !labSourceCacheAncestors(filepath.Dir(cacheDir)) || !trustedLabSourceCacheDirectory(cacheDir) || !trustedLabSourceCacheDirectory(filepath.Join(cacheDir, "kubernetes-labs")) {
		return "", false
	}
	cache, ok := readLabSourceCacheRecord(labSourceCachePath(cacheDir, spec))
	if !ok {
		return "", false
	}
	return validatedLabSourceCache(cache, spec)
}

func trustedLabSourceCacheDirectory(directory string) bool {
	info, err := os.Lstat(directory)
	return err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 && labSourceCacheOwned(info)
}

func readLabSourceCacheRecord(file string) (labSourceCache, bool) {
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || !labSourceCacheOwned(info) {
		return labSourceCache{}, false
	}
	opened, err := os.Open(file)
	if err != nil {
		return labSourceCache{}, false
	}
	defer opened.Close()
	openedInfo, err := opened.Stat()
	if err != nil || !openedInfo.Mode().IsRegular() || openedInfo.Size() > labSourceCacheMaxBytes || !os.SameFile(info, openedInfo) || !labSourceCacheOwned(openedInfo) {
		return labSourceCache{}, false
	}
	data, err := io.ReadAll(io.LimitReader(opened, labSourceCacheMaxBytes+1))
	if err != nil || len(data) > labSourceCacheMaxBytes {
		return labSourceCache{}, false
	}
	var cache labSourceCache
	if json.Unmarshal(data, &cache) != nil {
		return labSourceCache{}, false
	}
	return cache, true
}

func validatedLabSourceCache(cache labSourceCache, spec labSourceSpec) (string, bool) {
	_, digestErr := hex.DecodeString(cache.Digest)
	if cache.Version != labSourceCacheVersion || cache.Contract != labFixtureContract || cache.Repository != spec.Repository || !strings.EqualFold(cache.Commit, spec.Commit) || cache.Subdirectory != spec.Subdirectory || len(cache.Digest) != 64 || digestErr != nil || cache.Fixture != labFixtureSelectorMatch && cache.Fixture != labFixtureSelectorBroken {
		return "", false
	}
	return cache.Fixture, true
}

func saveLabSourceCache(cacheDir string, spec labSourceSpec, digest, fixture string) error {
	if !prepareLabSourceCache(cacheDir) {
		return errors.New("private source cache location is untrusted")
	}
	return writeLabSourceCache(cacheDir, spec, digest, fixture)
}

func prepareLabSourceCache(cacheDir string) bool {
	if !labSourceCacheAncestors(filepath.Dir(cacheDir)) {
		return false
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return false
	}
	rootInfo, err := os.Lstat(cacheDir)
	if err != nil || !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 || !labSourceCacheOwned(rootInfo) {
		return false
	}
	cacheRoot := filepath.Join(cacheDir, "kubernetes-labs")
	if err := os.MkdirAll(cacheRoot, 0o700); err != nil {
		return false
	}
	info, err := os.Lstat(cacheRoot)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !labSourceCacheOwned(info) {
		return false
	}
	return true
}

func writeLabSourceCache(cacheDir string, spec labSourceSpec, digest, fixture string) error {
	file := labSourceCachePath(cacheDir, spec)
	data, err := json.Marshal(labSourceCache{Version: labSourceCacheVersion, Repository: spec.Repository, Commit: strings.ToLower(spec.Commit), Subdirectory: spec.Subdirectory, Digest: digest, Fixture: fixture, Contract: labFixtureContract})
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(file), ".source-cache-*")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name)
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(name, file)
}

func labSourceCacheRoot(contentDir string) string {
	if contentDir == "" {
		contentDir = "."
	}
	return filepath.Join(contentDir, ".markata-cache")
}
