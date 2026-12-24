package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	gitPublisherRemotePath         = "/v1/remote-head"
	gitPublisherFetchPath          = "/v1/fetch"
	gitPublisherCandidateFetchPath = "/v1/fetch-candidate"
	gitPublisherPushPath           = "/v1/push"
	gitPublisherCandidatePath      = "/v1/push-candidate"
	gitPublisherMaxBody            = 4096
)

var gitPublisherBranchPattern = regexp.MustCompile(`^refs/heads/[A-Za-z0-9][A-Za-z0-9._/-]*$`)
var gitPublisherRepoPartPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// GitPublisher provides the narrow remote operations used by hosted editor
// publication. Implementations must not accept a caller-selected remote.
type GitPublisher interface {
	RemoteHead(context.Context, string, string) (string, error)
	FetchRemote(context.Context, string, string) (string, error)
	FetchCandidate(context.Context, string) (string, error)
	Push(context.Context, string, string) error
	PushCandidate(context.Context, string, string, string, string) error
}

type unixGitPublisher struct {
	socket string
	client *http.Client
}

// NewUnixGitPublisher connects the workbench to a Git publisher over a Unix
// domain socket. The socket path is local deployment configuration.
func NewUnixGitPublisher(socket string) GitPublisher {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}
	return &unixGitPublisher{
		socket: socket,
		client: &http.Client{Transport: transport, Timeout: 35 * time.Second},
	}
}

type gitPublisherRemoteResponse struct {
	Head string `json:"head"`
}

type gitPublisherPushRequest struct {
	Branch string `json:"branch"`
	Commit string `json:"commit"`
}

type gitPublisherCandidateRequest struct {
	Branch string `json:"branch"`
	Commit string `json:"commit"`
	Path   string `json:"path"`
	Blob   string `json:"blob"`
}

func (p *unixGitPublisher) RemoteHead(ctx context.Context, branch, head string) (string, error) {
	if p.socket == "" {
		return "", errors.New("git publisher socket is not configured")
	}
	endpoint := "http://git-publisher" + gitPublisherRemotePath + "?branch=" + url.QueryEscape(branch) + "&head=" + url.QueryEscape(head)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		return "", err
	}
	var response gitPublisherRemoteResponse
	if err := p.do(req, &response); err != nil {
		return "", err
	}
	if !gitHashPattern.MatchString(response.Head) {
		return "", errors.New("git publisher returned an invalid remote revision")
	}
	return response.Head, nil
}

func (p *unixGitPublisher) FetchRemote(ctx context.Context, branch, head string) (string, error) {
	if p.socket == "" {
		return "", errors.New("git publisher socket is not configured")
	}
	endpoint := "http://git-publisher" + gitPublisherFetchPath + "?branch=" + url.QueryEscape(branch) + "&head=" + url.QueryEscape(head)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, http.NoBody)
	if err != nil {
		return "", err
	}
	var response gitPublisherRemoteResponse
	if err := p.do(req, &response); err != nil {
		return "", err
	}
	if !gitHashPattern.MatchString(response.Head) {
		return "", errors.New("git publisher returned an invalid fetched revision")
	}
	return response.Head, nil
}

func (p *unixGitPublisher) FetchCandidate(ctx context.Context, branch string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"http://git-publisher"+gitPublisherCandidateFetchPath+"?branch="+url.QueryEscape(branch), http.NoBody)
	if err != nil {
		return "", err
	}
	var response gitPublisherRemoteResponse
	if err := p.do(req, &response); err != nil {
		return "", err
	}
	if !gitHashPattern.MatchString(response.Head) {
		return "", errors.New("git publisher returned an invalid candidate base")
	}
	return response.Head, nil
}

func (p *unixGitPublisher) Push(ctx context.Context, branch, commit string) error {
	if p.socket == "" {
		return errors.New("git publisher socket is not configured")
	}
	body, err := json.Marshal(gitPublisherPushRequest{Branch: branch, Commit: commit})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://git-publisher"+gitPublisherPushPath, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	var response struct {
		Status string `json:"status"`
		Commit string `json:"commit"`
	}
	if err := p.do(req, &response); err != nil {
		return err
	}
	if response.Status != "pushed" || response.Commit != commit {
		return errors.New("git publisher did not confirm the requested commit")
	}
	return nil
}

func (p *unixGitPublisher) PushCandidate(ctx context.Context, branch, commit, path, blob string) error {
	body, err := json.Marshal(gitPublisherCandidateRequest{Branch: branch, Commit: commit, Path: path, Blob: blob})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://git-publisher"+gitPublisherCandidatePath, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	var response struct {
		Status string `json:"status"`
		Commit string `json:"commit"`
	}
	if err := p.do(req, &response); err != nil {
		return err
	}
	if response.Status != "pushed" || response.Commit != commit {
		return errors.New("git publisher did not confirm the candidate commit")
	}
	return nil
}

func (p *unixGitPublisher) do(req *http.Request, dst any) error {
	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("contact local Git publisher: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, gitPublisherMaxBody+1))
	if err != nil {
		return fmt.Errorf("read local Git publisher response: %w", err)
	}
	if len(body) > gitPublisherMaxBody {
		return errors.New("local Git publisher response exceeded its limit")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := strings.TrimSpace(string(body))
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return fmt.Errorf("git publisher rejected request (%d): %s", resp.StatusCode, message)
	}
	if dst == nil {
		return nil
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return fmt.Errorf("decode local Git publisher response: %w", err)
	}
	return nil
}

// GitPublisherServerConfig fixes the publisher to one checkout, GitHub
// repository, branch, SSH key, and verified known_hosts file.
type GitPublisherServerConfig struct {
	SourceDir  string
	SocketPath string
	OriginURL  string
	Branch     string
	PrivateKey string
	KnownHosts string
}

// ServeGitPublisher serves the credential-bearing Git operation broker on a
// Unix socket. It never accepts a remote, path, or refspec from a client.
func ServeGitPublisher(ctx context.Context, config GitPublisherServerConfig) error {
	service, err := newGitPublisherService(config)
	if err != nil {
		return err
	}
	if config.SocketPath == "" {
		return errors.New("git publisher socket path is required")
	}
	socket, err := filepath.Abs(config.SocketPath)
	if err != nil {
		return fmt.Errorf("resolve Git publisher socket: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(socket), 0o770); err != nil {
		return fmt.Errorf("create Git publisher socket directory: %w", err)
	}
	if info, err := os.Lstat(socket); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return fmt.Errorf("refusing to replace non-socket path %s", socket)
		}
		if err := os.Remove(socket); err != nil {
			return fmt.Errorf("remove stale Git publisher socket: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect Git publisher socket: %w", err)
	}
	listenConfig := net.ListenConfig{}
	listener, err := listenConfig.Listen(ctx, "unix", socket)
	if err != nil {
		return fmt.Errorf("listen on Git publisher socket: %w", err)
	}
	defer func() {
		_ = listener.Close()
		_ = os.Remove(socket)
	}()
	if err := os.Chmod(socket, 0o660); err != nil {
		return fmt.Errorf("set Git publisher socket permissions: %w", err)
	}
	server := &http.Server{
		Handler:           service.handler(),
		ReadHeaderTimeout: 5 * time.Second,
		MaxHeaderBytes:    8192,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("git publisher shutdown: %v", err)
		}
	}()
	err = server.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) || errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

type gitPublisherService struct {
	root       string
	originURL  string
	pushURL    string
	branch     string
	privateKey string
	knownHosts string
	run        func(context.Context, ...string) (string, error)
}

func newGitPublisherService(config GitPublisherServerConfig) (*gitPublisherService, error) {
	if config.SourceDir == "" || config.PrivateKey == "" || config.KnownHosts == "" {
		return nil, errors.New("git publisher source, private key, and known_hosts paths are required")
	}
	if err := validatePublisherFile(config.PrivateKey, true); err != nil {
		return nil, fmt.Errorf("invalid Git publisher private key: %w", err)
	}
	if err := validatePublisherFile(config.KnownHosts, false); err != nil {
		return nil, fmt.Errorf("invalid Git publisher known_hosts file: %w", err)
	}
	pushURL, err := validateGitPublisherOrigin(config.OriginURL)
	if err != nil {
		return nil, err
	}
	if !gitPublisherBranchPattern.MatchString(config.Branch) || strings.Contains(config.Branch, "..") || strings.Contains(config.Branch, "//") || strings.HasSuffix(config.Branch, ".") {
		return nil, errors.New("git publisher branch must be a valid fully qualified branch")
	}
	root, err := filepath.Abs(config.SourceDir)
	if err != nil {
		return nil, fmt.Errorf("resolve Git publisher source: %w", err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("resolve Git publisher checkout: %w", err)
	}
	return &gitPublisherService{
		root: root, originURL: config.OriginURL, pushURL: pushURL,
		branch: config.Branch, privateKey: config.PrivateKey, knownHosts: config.KnownHosts,
	}, nil
}

func validatePublisherFile(path string, ownerOnly bool) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("must be a regular file")
	}
	if info.Size() == 0 {
		return errors.New("must not be empty")
	}
	if ownerOnly && info.Mode().Perm()&0o077 != 0 {
		return errors.New("private key permissions must be owner-only for OpenSSH")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	return file.Close()
}

func validateGitPublisherOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != secureScheme || u.Host != "github.com" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("git publisher origin must be an HTTPS GitHub repository URL")
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	owner, repo := "", ""
	if len(parts) == 2 {
		owner, repo = parts[0], strings.TrimSuffix(parts[1], ".git")
	}
	if len(parts) != 2 || owner == "." || owner == ".." || repo == "." || repo == ".." || !gitPublisherRepoPartPattern.MatchString(owner) || !gitPublisherRepoPartPattern.MatchString(repo) {
		return "", errors.New("git publisher origin must name one GitHub owner and repository")
	}
	return "ssh://git@github.com/" + strings.TrimPrefix(u.EscapedPath(), "/"), nil
}

func (s *gitPublisherService) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(gitPublisherRemotePath, s.handleRemoteHead)
	mux.HandleFunc(gitPublisherFetchPath, s.handleFetchRemote)
	mux.HandleFunc(gitPublisherCandidateFetchPath, s.handleCandidateFetch)
	mux.HandleFunc(gitPublisherPushPath, s.handlePush)
	mux.HandleFunc(gitPublisherCandidatePath, s.handleCandidatePush)
	return mux
}

func (s *gitPublisherService) handleRemoteHead(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "GET required", http.StatusMethodNotAllowed)
		return
	}
	branch, head := r.URL.Query().Get("branch"), r.URL.Query().Get("head")
	if branch != s.branch || !gitHashPattern.MatchString(head) {
		http.Error(w, "requested branch or revision is invalid", http.StatusUnprocessableEntity)
		return
	}
	localHead, localBranch, err := s.localRevision(r.Context())
	if err != nil || localHead != head || localBranch != branch {
		http.Error(w, "checkout changed; review Git status again", http.StatusConflict)
		return
	}
	if err := s.validateOrigin(r.Context()); err != nil {
		http.Error(w, "configured Git origin does not match the publisher allowlist", http.StatusUnprocessableEntity)
		return
	}
	remote, err := s.remoteHead(r.Context())
	if err != nil {
		http.Error(w, "cannot verify remote Git state", http.StatusServiceUnavailable)
		return
	}
	writePublisherJSON(w, gitPublisherRemoteResponse{Head: remote})
}

func (s *gitPublisherService) handleFetchRemote(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	branch, head := r.URL.Query().Get("branch"), r.URL.Query().Get("head")
	if branch != s.branch || !gitHashPattern.MatchString(head) {
		http.Error(w, "requested branch or revision is invalid", http.StatusUnprocessableEntity)
		return
	}
	localHead, localBranch, err := s.localRevision(r.Context())
	if err != nil || localHead != head || localBranch != branch {
		http.Error(w, "checkout changed; review Git status again", http.StatusConflict)
		return
	}
	if err := s.validateOrigin(r.Context()); err != nil {
		http.Error(w, "configured Git origin does not match the publisher allowlist", http.StatusUnprocessableEntity)
		return
	}
	remote, err := s.fetchRemote(r.Context(), branch)
	if err != nil {
		log.Printf("editor git publisher fetch result=rejected reason=remote_fetch_failed")
		http.Error(w, "cannot fetch remote Git state", http.StatusServiceUnavailable)
		return
	}
	log.Printf("editor git publisher fetch result=confirmed")
	writePublisherJSON(w, gitPublisherRemoteResponse{Head: remote})
}

func (s *gitPublisherService) handleCandidateFetch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	branch := r.URL.Query().Get("branch")
	if branch != s.branch {
		http.Error(w, "requested branch is not configured", http.StatusUnprocessableEntity)
		return
	}
	if err := s.validateOrigin(r.Context()); err != nil {
		http.Error(w, "configured Git origin does not match the publisher allowlist", http.StatusUnprocessableEntity)
		return
	}
	remote, err := s.fetchRemote(r.Context(), branch)
	if err != nil {
		http.Error(w, "cannot fetch remote Git state", http.StatusServiceUnavailable)
		return
	}
	writePublisherJSON(w, gitPublisherRemoteResponse{Head: remote})
}

func (s *gitPublisherService) handlePush(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, gitPublisherMaxBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request gitPublisherPushRequest
	if err := decoder.Decode(&request); err != nil {
		http.Error(w, "invalid push request", http.StatusBadRequest)
		return
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		http.Error(w, "unexpected additional request data", http.StatusBadRequest)
		return
	}
	if request.Branch != s.branch || !gitHashPattern.MatchString(request.Commit) {
		http.Error(w, "requested branch or commit is invalid", http.StatusUnprocessableEntity)
		return
	}
	if err := s.push(r.Context(), request.Branch, request.Commit); err != nil {
		log.Printf("editor git publisher push result=rejected branch=%q commit=%s reason=%q", request.Branch, request.Commit[:12], err)
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	log.Printf("editor git publisher push result=confirmed branch=%q commit=%s", request.Branch, request.Commit[:12])
	writePublisherJSON(w, map[string]string{"status": "pushed", "commit": request.Commit})
}

func (s *gitPublisherService) handleCandidatePush(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, gitPublisherMaxBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request gitPublisherCandidateRequest
	if err := decoder.Decode(&request); err != nil {
		http.Error(w, "invalid candidate request", http.StatusBadRequest)
		return
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		http.Error(w, "unexpected additional request data", http.StatusBadRequest)
		return
	}
	if request.Branch != s.branch || !gitHashPattern.MatchString(request.Commit) ||
		!gitHashPattern.MatchString(request.Blob) || !filepath.IsLocal(filepath.FromSlash(request.Path)) ||
		!strings.EqualFold(filepath.Ext(request.Path), ".md") {
		http.Error(w, "invalid candidate publication", http.StatusUnprocessableEntity)
		return
	}
	if err := s.pushCandidate(r.Context(), request); err != nil {
		log.Printf("editor git publisher candidate result=rejected reason=%q", err)
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	writePublisherJSON(w, map[string]string{"status": "pushed", "commit": request.Commit})
}

func (s *gitPublisherService) pushCandidate(ctx context.Context, request gitPublisherCandidateRequest) error {
	if err := s.validateOrigin(ctx); err != nil {
		return errors.New("configured Git origin does not match the publisher allowlist")
	}
	var parent string
	if err := s.withObjectGit(ctx, func(objectGit gitRunner) error {
		parents, err := objectGit(ctx, "rev-list", "--parents", "-n", "1", request.Commit)
		if err != nil {
			return errors.New("cannot verify candidate commit")
		}
		fields := strings.Fields(parents)
		if len(fields) != 2 || fields[0] != request.Commit || !gitHashPattern.MatchString(fields[1]) {
			return errors.New("candidate must have exactly one parent")
		}
		changed, err := objectGit(ctx, "diff-tree", "--no-commit-id", "--name-only", "-r", request.Commit)
		if err != nil || changed != request.Path {
			return errors.New("candidate must change only the selected post")
		}
		entry, err := objectGit(ctx, "ls-tree", request.Commit, "--", request.Path)
		if err != nil || entry != "100644 blob "+request.Blob+"\t"+request.Path {
			return errors.New("candidate post blob differs from the reviewed source")
		}
		parent = fields[1]
		return nil
	}); err != nil {
		return err
	}
	return s.pushVerifiedCommit(ctx, request.Branch, request.Commit, parent)
}

func (s *gitPublisherService) push(ctx context.Context, branch, commit string) error {
	parent, err := s.validatePushCommit(ctx, branch, commit)
	if err != nil {
		return err
	}
	return s.pushVerifiedCommit(ctx, branch, commit, parent)
}

func (s *gitPublisherService) pushVerifiedCommit(ctx context.Context, branch, commit, parent string) error {
	remote, err := s.remoteHead(ctx)
	if err != nil {
		return errors.New("cannot verify remote Git state; local commit is retained")
	}
	// A browser can lose the HTTP response after a successful push. Confirming
	// that the exact reviewed commit is already remote makes the retry safe.
	if remote == commit {
		return nil
	}
	if remote != parent {
		return errors.New("remote branch changed; sync and review again")
	}
	if err := s.withRemoteGit(ctx, nil, func(remoteGit gitRunner) error {
		_, err := remoteGit(ctx, "push", "--porcelain", s.pushURL, commit+":"+branch)
		return err
	}); err != nil {
		// Only a moved branch is a race. An unchanged branch means origin
		// refused the update, which retrying cannot fix.
		switch after, readErr := s.remoteHead(ctx); {
		case readErr != nil:
			return errors.New("remote push failed; local commit is retained")
		case after == commit:
			return nil
		case after != parent:
			return errors.New("remote branch changed; sync and review again")
		default:
			return errors.New("origin rejected the push; remote branch is unchanged")
		}
	}
	remote, err = s.remoteHead(ctx)
	if err != nil || remote != commit {
		return errors.New("push completed but the remote revision could not be confirmed")
	}
	return nil
}

func (s *gitPublisherService) fetchRemote(ctx context.Context, branch string) (string, error) {
	if branch != s.branch {
		return "", errors.New("requested branch is not configured")
	}
	ref := gitPublisherSyncRef(branch)
	refspec := "+" + branch + ":" + ref
	// Known checkout revisions bound negotiation and the connectivity check in
	// the isolated Git directory, which starts with no refs of its own.
	var tips []string
	for _, rev := range []string{ref, "HEAD"} {
		if tip, err := s.runGit(ctx, "rev-parse", "--verify", "-q", rev+"^{commit}"); err == nil && gitHashPattern.MatchString(tip) {
			tips = append(tips, tip)
		}
	}
	var remote string
	err := s.withRemoteGit(ctx, tips, func(remoteGit gitRunner) error {
		if _, err := remoteGit(ctx, "fetch", "--no-tags", "--no-write-fetch-head", s.pushURL, refspec); err != nil {
			return errors.New("remote fetch failed")
		}
		var err error
		remote, err = remoteGit(ctx, "rev-parse", "--verify", ref)
		if err != nil || !gitHashPattern.MatchString(remote) {
			return errors.New("cannot read fetched remote revision")
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if _, err := s.runGit(ctx, "update-ref", ref, remote); err != nil {
		return "", errors.New("cannot record fetched remote revision")
	}
	return remote, nil
}

func gitPublisherSyncRef(branch string) string {
	return "refs/markata-sync/" + strings.TrimPrefix(branch, "refs/heads/")
}

func (s *gitPublisherService) validatePushCommit(ctx context.Context, branch, commit string) (string, error) {
	head, localBranch, err := s.localRevision(ctx)
	if err != nil || head != commit || localBranch != branch {
		return "", errors.New("checkout changed; review Git status again")
	}
	if err := s.validateOrigin(ctx); err != nil {
		return "", errors.New("configured Git origin does not match the publisher allowlist")
	}
	var parent string
	err = s.withObjectGit(ctx, func(objectGit gitRunner) error {
		parents, err := objectGit(ctx, "rev-list", "--parents", "-n", "1", commit)
		if err != nil {
			return errors.New("cannot verify publish commit")
		}
		parentFields := strings.Fields(parents)
		if len(parentFields) != 2 || parentFields[0] != commit || !gitHashPattern.MatchString(parentFields[1]) {
			return errors.New("publish commit must have exactly one parent")
		}
		changed, err := objectGit(ctx, "diff-tree", "--no-commit-id", "--name-only", "-r", commit)
		if err != nil {
			return errors.New("cannot inspect publish commit")
		}
		changed = strings.TrimSuffix(changed, "\n")
		if changed == "" || strings.ContainsAny(changed, "\r\n\t\x00\"") || !filepath.IsLocal(filepath.FromSlash(changed)) || !strings.EqualFold(filepath.Ext(changed), ".md") {
			return errors.New("publish commit must change exactly one Markdown file")
		}
		treeEntry, err := objectGit(ctx, "ls-tree", commit, "--", changed)
		if err != nil {
			return errors.New("cannot verify published file type")
		}
		entryParts := strings.SplitN(treeEntry, "\t", 2)
		entryFields := strings.Fields(entryParts[0])
		if len(entryParts) != 2 || entryParts[1] != changed || len(entryFields) != 3 || entryFields[0] != "100644" || entryFields[1] != "blob" {
			return errors.New("publish commit must contain one regular Markdown file")
		}
		parent = parentFields[1]
		return nil
	})
	if err != nil {
		return "", err
	}
	return parent, nil
}

func (s *gitPublisherService) localRevision(ctx context.Context) (head, branch string, err error) {
	head, err = s.runGit(ctx, "rev-parse", "HEAD")
	if err != nil || !gitHashPattern.MatchString(head) {
		return "", "", errors.New("cannot read checkout revision")
	}
	branch, err = s.runGit(ctx, "symbolic-ref", "-q", "HEAD")
	if err != nil || !gitPublisherBranchPattern.MatchString(branch) {
		return "", "", errors.New("checkout must use a named branch")
	}
	return head, branch, nil
}

func (s *gitPublisherService) validateOrigin(ctx context.Context) error {
	// Read the raw fetch URL without Git's url.insteadOf rewriting. Network
	// operations use the fixed SSH URL derived from the configured allowlist,
	// never a remote URL or pushurl from the shared checkout config.
	fetchURL, err := s.runGit(ctx, "config", "--local", "--get", "remote.origin.url")
	if err != nil || fetchURL != s.originURL {
		return errors.New("fetch remote is not allowlisted")
	}
	return nil
}

func (s *gitPublisherService) remoteHead(ctx context.Context) (string, error) {
	var output string
	err := s.withRemoteGit(ctx, nil, func(remoteGit gitRunner) error {
		var err error
		output, err = remoteGit(ctx, "ls-remote", "--heads", s.pushURL, s.branch)
		return err
	})
	if err != nil {
		return "", err
	}
	fields := strings.Fields(output)
	if len(fields) != 2 || fields[1] != s.branch || !gitHashPattern.MatchString(fields[0]) {
		return "", errors.New("remote branch is missing or ambiguous")
	}
	return fields[0], nil
}

// runGit runs local plumbing in the shared checkout. The editor can write that
// checkout's config, so these commands never contact a remote and run with
// the exec-capable settings pinned by gitPublisherEnvironment.
func (s *gitPublisherService) runGit(ctx context.Context, args ...string) (string, error) {
	if s.run != nil {
		return s.run(ctx, args...)
	}
	return s.execGit(ctx, s.root, gitPublisherEnvironment(s.root, s.privateKey, s.knownHosts, s.allowedProtocol()), append([]string{"-C", s.root}, args...))
}

type gitRunner func(context.Context, ...string) (string, error)

// withObjectGit runs commit inspection in the same isolated Git directory as
// the push. The checkout's refs/replace, info/grafts and config could otherwise
// show verification different objects from the ones the push transfers.
func (s *gitPublisherService) withObjectGit(ctx context.Context, fn func(gitRunner) error) error {
	return s.withRemoteGit(ctx, nil, fn)
}

// withRemoteGit gives fn a runner for network commands. It uses a throwaway
// Git directory owned by the publisher that shares only the checkout's object
// store, so editor-writable checkout config (url.*.insteadOf, protocol.*,
// core.alternateRefsCommand, remote.* and includes) is never read while the
// SSH key is in use. tips seed refs that bound fetch negotiation.
func (s *gitPublisherService) withRemoteGit(ctx context.Context, tips []string, fn func(gitRunner) error) error {
	if s.run != nil {
		return fn(s.run)
	}
	paths, err := s.runGit(ctx, "rev-parse", "--path-format=absolute", "--git-path", "objects", "--git-path", "shallow")
	if err != nil {
		return errors.New("cannot locate checkout object store")
	}
	objects, shallow, ok := strings.Cut(paths, "\n")
	if !ok || !filepath.IsAbs(objects) || !filepath.IsAbs(shallow) {
		return errors.New("cannot locate checkout object store")
	}
	dir, err := newPublisherGitDir(shallow, tips)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	env := append(gitPublisherEnvironment(dir, s.privateKey, s.knownHosts, s.allowedProtocol()),
		"GIT_DIR="+dir, "GIT_OBJECT_DIRECTORY="+objects)
	return fn(func(ctx context.Context, args ...string) (string, error) {
		return s.execGit(ctx, dir, env, args)
	})
}

// newPublisherGitDir creates a bare Git directory whose config the publisher
// writes. Automatic maintenance stays off because this directory has none of
// the checkout's refs and would treat the shared objects as unreachable.
func newPublisherGitDir(checkoutShallow string, tips []string) (string, error) {
	dir, err := os.MkdirTemp("", "markata-publisher-git-")
	if err != nil {
		return "", fmt.Errorf("create isolated Git directory: %w", err)
	}
	files := map[string]string{
		"HEAD":   "ref: refs/heads/publisher\n",
		"config": "[core]\n\trepositoryformatversion = 0\n\tbare = true\n[gc]\n\tauto = 0\n[maintenance]\n\tauto = false\n",
	}
	if data, err := os.ReadFile(checkoutShallow); err == nil {
		files["shallow"] = string(data)
	} else if !errors.Is(err, os.ErrNotExist) {
		_ = os.RemoveAll(dir)
		return "", errors.New("cannot read checkout shallow boundary")
	}
	for i, tip := range tips {
		files[filepath.Join("refs", "seed", fmt.Sprint(i))] = tip + "\n"
	}
	for _, sub := range []string{"objects", filepath.Join("refs", "heads"), filepath.Join("refs", "seed")} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			_ = os.RemoveAll(dir)
			return "", fmt.Errorf("create isolated Git directory: %w", err)
		}
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			_ = os.RemoveAll(dir)
			return "", fmt.Errorf("create isolated Git directory: %w", err)
		}
	}
	return dir, nil
}

func (s *gitPublisherService) execGit(ctx context.Context, dir string, env, args []string) (string, error) {
	// #nosec G204 G702 -- Git subcommands and arguments are fixed or validated above; no shell is used.
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = env
	// Keep Git advice on stderr out of the machine-readable response.
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git operation failed: %w", err)
	}
	if len(output) > 2<<20 {
		return "", errors.New("git response exceeds limit")
	}
	return strings.TrimSpace(string(output)), nil
}

// allowedProtocol is the only transport Git may use. Production origins are
// always SSH; tests use a local bare repository.
func (s *gitPublisherService) allowedProtocol() string {
	if strings.HasPrefix(s.pushURL, "ssh://") {
		return "ssh"
	}
	return "file"
}

// gitPublisherEnvironment drops inherited Git and SSH settings and pins the
// settings that can run a command. GIT_ALLOW_PROTOCOL overrides every
// protocol.* setting, and GIT_SSH_COMMAND overrides core.sshCommand; command
// line config overrides the checkout's single-valued keys.
func gitPublisherEnvironment(root, privateKey, knownHosts, protocol string) []string {
	env := make([]string, 0, len(os.Environ())+16)
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		if strings.HasPrefix(key, "GIT_") || strings.HasPrefix(key, "SSH_") {
			continue
		}
		env = append(env, item)
	}
	pinned := [][2]string{
		{"safe.directory", root},
		{"core.hooksPath", "/dev/null"},
		{"core.fsmonitor", "false"},
	}
	sshCommand := "ssh -i " + shellQuote(privateKey) + " -o BatchMode=yes -o ConnectTimeout=10 -o IdentitiesOnly=yes -o IdentityAgent=none -o StrictHostKeyChecking=yes -o UserKnownHostsFile=" + shellQuote(knownHosts) + " -o GlobalKnownHostsFile=/dev/null"
	env = append(env,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		// Replacement refs and grafts change which objects Git reports; keep
		// every publisher command on the real object graph.
		"GIT_NO_REPLACE_OBJECTS=1",
		"GIT_GRAFT_FILE=/dev/null",
		"GIT_ALLOW_PROTOCOL="+protocol,
		"GIT_SSH_COMMAND="+sshCommand,
		"GIT_SSH_VARIANT=ssh",
		"GIT_CONFIG_COUNT="+fmt.Sprint(len(pinned)),
	)
	for i, kv := range pinned {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, kv[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, kv[1]))
	}
	return env
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func writePublisherJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("git publisher response encoding failed: %v", err)
	}
}
