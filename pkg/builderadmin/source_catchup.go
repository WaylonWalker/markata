package builderadmin

import (
	"context"
	"fmt"
	"os"
	"time"
)

// sourceCatchUpTrigger is the trigger type for startup and periodic source
// catch-up builds.
const sourceCatchUpTrigger = "source-catch-up"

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

// skipUnchangedSyncBuild reports whether a source-sync build can stop after a
// pull that left the checkout unchanged. It still builds when the live release
// is behind the checkout, except when catch-up is held by sourceCatchUpHeld.
func (s *Service) skipUnchangedSyncBuild(req queueRequest) bool {
	if !s.publishedSourceBehindCheckout() {
		return true
	}
	return req.TriggerType == sourceCatchUpTrigger && s.sourceCatchUpHeld()
}

// sourceCatchUpHeld reports whether catch-up must leave the current checkout
// alone until HEAD moves or a webhook, manual, or forced build runs. The most
// recent relevant history record decides:
//   - a successful rollback holds while HEAD equals the HEAD recorded at
//     rollback; a legacy rollback without that revision holds unconditionally
//   - a build with a known source revision holds when it failed at HEAD
//
// Failed rollbacks and records without a revision, such as pull failures, are
// skipped. Build history persists in state, so the hold survives restarts.
func (s *Service) sourceCatchUpHeld() bool {
	head, err := gitHead(s.cfg.SourceDir)
	if err != nil {
		return false
	}
	head = reliableBuilderRevision(head)
	if head == "" {
		return false
	}
	for _, record := range s.snapshotState().Builds {
		if record.Kind == "rollback" || record.RollbackRelease != "" {
			if record.Status != "success" {
				continue
			}
			checkout := reliableBuilderRevision(record.CheckoutCommit)
			return checkout == "" || checkout == head
		}
		revision := reliableBuilderRevision(record.SourceCommit)
		if record.Kind != "build" || revision == "" {
			continue
		}
		return record.Status == "failed" && revision == head
	}
	return false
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
	if err := s.enqueueSyncBuild(sourceCatchUpTrigger, "Publish source if the live release is behind after leadership"); err != nil {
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
	if err := s.enqueueSyncBuild(sourceCatchUpTrigger, "Periodic source catch-up for missed push webhooks"); err != nil {
		fmt.Fprintf(os.Stderr, "builder-admin: enqueue periodic source catch-up: %v\n", err)
	}
}
