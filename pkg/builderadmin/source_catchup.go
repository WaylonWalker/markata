package builderadmin

import (
	"context"
	"fmt"
	"os"
	"time"
)

// publishedSourceBehindCheckout reports whether the live release was built from
// a different source revision than the current checkout. Unknown identities do
// not count as proof that a rebuild is required.
func (s *Service) publishedSourceBehindCheckout() bool {
	head, err := gitHead(s.cfg.SourceDir)
	if err != nil {
		return false
	}
	head = reliableBuilderRevision(head)
	if head == "" {
		return false
	}
	_, live := s.liveReleaseRevisions()
	live = reliableBuilderRevision(live)
	if live == "" {
		return s.currentReleaseID() == ""
	}
	return live != head
}

func (s *Service) buildPending() bool {
	state := s.snapshotState()
	if state.Running != nil && state.Running.Kind == "build" {
		return true
	}
	for _, pending := range state.Queue {
		if pending.Kind == "build" {
			return true
		}
	}
	return false
}

// enqueueStartupSourceCatchUp publishes a checkout that moved while the builder
// was down, including the case where the init container already fast-forwarded
// source before this process started.
func (s *Service) enqueueStartupSourceCatchUp() {
	if !s.cfg.Webhook.Enabled || !s.cfg.SyncSourceBeforeBuild {
		return
	}
	if s.buildPending() {
		return
	}
	if err := s.enqueueSyncBuild("source-catch-up", "Publish source if the live release is behind after leadership"); err != nil {
		fmt.Fprintf(os.Stderr, "builder-admin: enqueue startup source catch-up: %v\n", err)
		return
	}
	fmt.Fprintf(os.Stderr, "builder-admin: queued startup source catch-up\n")
}

func (s *Service) runSourceCatchUp(ctx context.Context) {
	ticker := time.NewTicker(s.cfg.SourceCatchUpInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.enqueuePeriodicSourceCatchUp()
		}
	}
}

func (s *Service) enqueuePeriodicSourceCatchUp() {
	if s.buildPending() {
		return
	}
	if err := s.enqueueSyncBuild("source-catch-up", "Periodic source catch-up for missed push webhooks"); err != nil {
		fmt.Fprintf(os.Stderr, "builder-admin: enqueue periodic source catch-up: %v\n", err)
	}
}
