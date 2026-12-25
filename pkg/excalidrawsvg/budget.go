package excalidrawsvg

import "fmt"

// A scene can describe far more geometry than its JSON size suggests: a
// closed zigzag line with a hachure fill produces about points²/gap fill
// lines, and the bounds pass generates every linear shape a second time.
// workBudget is shared by the bounds pass and the render pass of one Render
// call, so generation stops early instead of building the whole element and
// checking the SVG size afterwards.
const (
	// bytesPerGeneratedOp sets the geometry budget from Options.MaxBytes.
	// Every generated op serializes to well over 8 bytes, so a scene whose
	// SVG fits MaxBytes stays inside the budget even counting the bounds pass.
	bytesPerGeneratedOp = 8
	// maxWorkSteps bounds the hachure scan-line edge updates and the
	// curve-simplification distance checks of one scene. A 100,000 px tall
	// hachure rectangle uses about 200,000.
	maxWorkSteps = 1 << 24
	// maxFillEdges bounds the vertices of one pattern-filled polygon. Every
	// edge can stay active on every scan line, so the per-line cost grows
	// with the edge count.
	maxFillEdges = 10_000
)

type workBudget struct {
	ops      int // generated fill lines, fill ops, and curve sample points
	steps    int // scan-line edge updates and simplification checks
	exceeded string
}

func newWorkBudget(maxBytes int) *workBudget {
	return &workBudget{ops: maxBytes / bytesPerGeneratedOp, steps: maxWorkSteps}
}

// spend charges n generated items. It returns false once the budget is
// exhausted; callers then stop generating and Render reports the error.
func (b *workBudget) spend(n int) bool {
	if b == nil {
		return true
	}
	if b.exceeded != "" {
		return false
	}
	b.ops -= n
	if b.ops < 0 {
		b.exceeded = "generated geometry"
		return false
	}
	return true
}

// step charges n units of CPU work that produce no geometry by themselves.
func (b *workBudget) step(n int) bool {
	if b == nil {
		return true
	}
	if b.exceeded != "" {
		return false
	}
	b.steps -= n
	if b.steps < 0 {
		b.exceeded = "fill and curve work"
		return false
	}
	return true
}

func (b *workBudget) ok() bool { return b == nil || b.exceeded == "" }

// fail marks the budget exhausted for a reason other than a running count.
func (b *workBudget) fail(reason string) {
	if b != nil && b.exceeded == "" {
		b.exceeded = reason
	}
}

func (b *workBudget) err() error {
	if b == nil || b.exceeded == "" {
		return nil
	}
	return fmt.Errorf("%w: %s exceeds the renderer's work budget", ErrOutputTooLarge, b.exceeded)
}
