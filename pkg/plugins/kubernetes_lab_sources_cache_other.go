//go:build !unix

package plugins

import "os"

// Do not treat POSIX mode bits as evidence of a private Windows ACL.
func labSourceCachePlatformSupported() bool { return false }

func labSourceCacheOwned(os.FileInfo) bool { return false }

func labSourceCacheAncestors(string) bool { return false }
