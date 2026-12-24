package plugins

import "sync/atomic"

// browserLaunchObserver lets tests prove that a build never starts or probes
// a browser. Production code leaves it unset.
var browserLaunchObserver atomic.Pointer[func(component string)]

// ObserveBrowserLaunchesForTesting registers fn to run whenever a plugin is
// about to start or probe a browser, or a tool that drives one (mmdc). It
// returns a function that restores the previous observer. Guard tests use it
// to enforce that default builds stay browser-free.
func ObserveBrowserLaunchesForTesting(fn func(component string)) (restore func()) {
	previous := browserLaunchObserver.Swap(&fn)
	return func() { browserLaunchObserver.Store(previous) }
}

func noteBrowserLaunch(component string) {
	if fn := browserLaunchObserver.Load(); fn != nil && *fn != nil {
		(*fn)(component)
	}
}
