package workbench

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// workspaceChange is intentionally a read-only Git observation. A candidate
// Markdown path is not authorization to publish or discard that path.
type workspaceChange struct {
	Path          string `json:"path"`
	PreviousPath  string `json:"previous_path,omitempty"`
	EditorPath    string `json:"editor_path,omitempty"`
	Status        string `json:"status"`
	Kind          string `json:"kind"`
	ConfirmedSent bool   `json:"confirmed_sent"`
	Staged        bool   `json:"staged"`
	Unstaged      bool   `json:"unstaged"`
	Untracked     bool   `json:"untracked"`
	Workspace     bool   `json:"workspace"`
	Markdown      bool   `json:"markdown"`
}

type workspaceChanges struct {
	Head      string            `json:"head"`
	Entries   []workspaceChange `json:"entries"`
	Total     int               `json:"total"`
	Attention int               `json:"attention"`
	Sent      int               `json:"sent"`
	Staged    int               `json:"staged"`
	Unstaged  int               `json:"unstaged"`
	Untracked int               `json:"untracked"`
	// OriginSync is the hosted origin sync status; absent when sync is off.
	OriginSync *originSyncStatus `json:"origin_sync,omitempty"`
}

// parseWorkspaceChanges decodes -z porcelain v1, including the reversed
// destination/source fields used for rename and copy records. It does not
// split on whitespace: filenames may include spaces, tabs and newlines.
func parseWorkspaceChanges(status, workspacePrefix string) ([]workspaceChange, error) {
	entries := make([]workspaceChange, 0)
	for status != "" {
		record, remainder, ok := strings.Cut(status, "\x00")
		if !ok || len(record) < 4 || record[2] != ' ' {
			return nil, fmt.Errorf("malformed Git status record")
		}
		code, name := record[:2], record[3:]
		if name == "" {
			return nil, fmt.Errorf("empty Git status path")
		}
		status = remainder
		entry := workspaceChange{
			Path: name, Status: code,
			Staged:    code[0] != ' ' && code[0] != '?',
			Unstaged:  code[1] != ' ' && code[1] != '?',
			Untracked: code == "??",
		}
		if strings.ContainsAny(code, "RC") {
			entry.PreviousPath, status, ok = strings.Cut(status, "\x00")
			if !ok || entry.PreviousPath == "" {
				return nil, fmt.Errorf("malformed Git rename/copy source")
			}
		}
		if code == "??" && name == ".markata-notes-source-ready" {
			// This source-volume startup marker is not a writer's draft.
			continue
		}
		entry.Kind = workspaceChangeKind(code)
		// Git status paths are repository-relative, even when the editor
		// workspace is nested inside that repository. Do not omit changes
		// outside the selected site; flag their scope for the UI instead.
		prefix := filepath.ToSlash(workspacePrefix)
		entry.Workspace = prefix == "." || name == prefix || strings.HasPrefix(name, prefix+"/")
		if entry.Workspace {
			entry.EditorPath = name
			if prefix != "." {
				entry.EditorPath = strings.TrimPrefix(name, prefix+"/")
			}
		}
		entry.Markdown = strings.HasSuffix(strings.ToLower(name), ".md")
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, nil
}

// workspaceChangeKind preserves the original Git porcelain status precedence
// while keeping path decoding and workspace scoping easy to audit.
func workspaceChangeKind(code string) string {
	switch {
	case code == "??":
		return "untracked"
	case strings.Contains(code, "U") || code == "AA" || code == "DD":
		return "conflict"
	case strings.Contains(code, "R"):
		return "renamed"
	case strings.Contains(code, "C"):
		return "copied"
	case strings.Contains(code, "D"):
		return "deleted"
	case strings.Contains(code, "A"):
		return "added"
	default:
		return "modified"
	}
}

func (h *Handler) serveWorkspaceChanges(w http.ResponseWriter, r *http.Request) {
	// Only the existing loopback-only /workspace handler mounts this endpoint.
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		fail(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	workspace, err := filepath.Abs(h.root)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, "invalid workspace root")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	root, err := gitOutput(ctx, workspace, "rev-parse", "--show-toplevel")
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, "workspace is not in a Git repository")
		return
	}
	root = strings.TrimSpace(root)
	prefix, err := gitOutput(ctx, workspace, "rev-parse", "--show-prefix")
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, "cannot locate Git workspace")
		return
	}
	prefix = strings.TrimSuffix(strings.TrimSuffix(prefix, "\n"), "/")
	if prefix == "" {
		prefix = "."
	}
	head, err := gitOutput(ctx, root, "rev-parse", "--verify", "HEAD")
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, "repository has no committed baseline")
		return
	}
	porcelain, err := gitOutput(ctx, root, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "cannot enumerate Git changes")
		return
	}
	entries, err := parseWorkspaceChanges(porcelain, prefix)
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "invalid Git change listing")
		return
	}
	result := workspaceChanges{
		Head: strings.TrimSpace(head), Entries: entries, Total: len(entries), Attention: len(entries),
		OriginSync: h.originSyncSnapshot(),
	}
	receipts, receiptErr := workspacePublishReceipts(ctx, root)
	if receiptErr != nil {
		// Keep the full local inventory if optional publication status is unavailable.
		log.Printf("editor changes: cannot inspect confirmed publish receipts: %v", receiptErr)
	}
	for index := range result.Entries {
		entry := &result.Entries[index]
		if !entry.Staged && entry.Workspace && entry.Markdown && entry.EditorPath != "" &&
			(entry.Kind == "modified" || entry.Kind == "untracked") {
			if receipt := receipts[isolatedPublishRef(entry.Path)]; receipt != "" {
				current, readErr := h.workspace.Read(entry.EditorPath)
				confirmed, exists, receiptErr := publishSourceAtRevision(ctx, root, receipt, entry.Path)
				if readErr == nil && receiptErr == nil && exists && current == confirmed {
					entry.ConfirmedSent = true
					result.Sent++
					result.Attention--
				}
			}
		}
		if entry.Staged {
			result.Staged++
		}
		if entry.Unstaged {
			result.Unstaged++
		}
		if entry.Untracked {
			result.Untracked++
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(result); err != nil {
		return
	}
}

func workspacePublishReceipts(ctx context.Context, root string) (map[string]string, error) {
	output, err := publishGitOutput(ctx, root, "for-each-ref", "--format=%(refname) %(objectname)", "refs/markata/published")
	if err != nil {
		return nil, err
	}
	receipts := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && gitHashPattern.MatchString(fields[1]) {
			receipts[fields[0]] = fields[1]
		}
	}
	return receipts, nil
}
