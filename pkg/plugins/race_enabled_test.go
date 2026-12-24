//go:build race

package plugins

// raceEnabled reports whether tests run under the race detector, which
// slows CPU-bound code by an order of magnitude.
const raceEnabled = true
