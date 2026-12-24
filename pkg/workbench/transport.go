package workbench

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// Transport policy for workbench responses. See spec/spec/GO_WORKBENCH.md,
// "Transport".
const (
	immutableAssetCacheControl = "public, max-age=31536000, immutable"
	revalidateCacheControl     = "no-cache"
	// minCompressBytes skips gzip for responses whose known length is too
	// small to benefit from the framing overhead.
	minCompressBytes = 1024
	// maxGzipCacheBytes bounds memoized compressed static assets. The
	// embedded editor and default appearance fit comfortably; the cache
	// resets instead of growing when workspace appearance changes repeatedly.
	maxGzipCacheBytes = 64 << 20
)

// assetVersion is the ?v= token for a versioned asset URL.
func assetVersion(data []byte) string {
	sum := sha256.Sum256(data)
	return assetVersionFromSum(sum)
}

func assetVersionFromSum(sum [32]byte) string { return fmt.Sprintf("%x", sum[:8]) }

// acceptsGzip reports whether the request accepts gzip content coding
// (RFC 9110 section 12.5.3): an explicit gzip entry decides; otherwise a
// wildcard entry does. A q-value of zero refuses the coding.
func acceptsGzip(r *http.Request) bool {
	gzipQ, wildcardQ := -1.0, -1.0
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		coding = strings.ToLower(strings.TrimSpace(coding))
		if coding != "gzip" && coding != "x-gzip" && coding != "*" {
			continue
		}
		q := 1.0
		for _, param := range strings.Split(params, ";") {
			name, value, ok := strings.Cut(strings.TrimSpace(param), "=")
			if !ok || !strings.EqualFold(strings.TrimSpace(name), "q") {
				continue
			}
			parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				parsed = 0
			}
			q = parsed
		}
		if coding == "*" {
			wildcardQ = q
		} else {
			gzipQ = max(gzipQ, q)
		}
	}
	if gzipQ >= 0 {
		return gzipQ > 0
	}
	return wildcardQ > 0
}

// compressibleContentType reports whether a response body is text-like.
func compressibleContentType(contentType string) bool {
	kind, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		kind = strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	}
	switch {
	case strings.HasPrefix(kind, "text/"):
		return true
	case kind == "application/javascript", kind == "application/x-javascript", kind == "application/xml":
		return true
	case strings.HasSuffix(kind, "/json"), strings.HasSuffix(kind, "+json"), strings.HasSuffix(kind, "+xml"):
		return true
	}
	return false
}

func addVary(header http.Header, value string) {
	for _, existing := range header.Values("Vary") {
		for _, field := range strings.Split(existing, ",") {
			if strings.EqualFold(strings.TrimSpace(field), value) {
				return
			}
		}
	}
	header.Add("Vary", value)
}

var gzipWriterPool = sync.Pool{New: func() any {
	writer, err := gzip.NewWriterLevel(nil, gzip.DefaultCompression)
	if err != nil {
		return gzip.NewWriter(nil)
	}
	return writer
}}

// gzipCache memoizes compressed static asset bytes by content hash.
var gzipCache = struct {
	sync.Mutex
	entries map[[32]byte][]byte
	bytes   int
}{entries: map[[32]byte][]byte{}}

func gzipAsset(sum [32]byte, data []byte) []byte {
	gzipCache.Lock()
	compressed, ok := gzipCache.entries[sum]
	gzipCache.Unlock()
	if ok {
		return compressed
	}
	var buffer bytes.Buffer
	writer, err := gzip.NewWriterLevel(&buffer, gzip.BestCompression)
	if err != nil {
		return nil
	}
	if _, err = writer.Write(data); err != nil {
		return nil
	}
	if err = writer.Close(); err != nil {
		return nil
	}
	compressed = buffer.Bytes()
	gzipCache.Lock()
	if gzipCache.bytes+len(compressed) > maxGzipCacheBytes {
		gzipCache.entries, gzipCache.bytes = map[[32]byte][]byte{}, 0
	}
	gzipCache.entries[sum] = compressed
	gzipCache.bytes += len(compressed)
	gzipCache.Unlock()
	return compressed
}

// compressWriter gzips text-like dynamic responses when the client accepts it.
// Responses that already carry a Content-Encoding (precompressed static
// assets), partial content, HEAD responses and bodies known to be small pass
// through unchanged.
type compressWriter struct {
	http.ResponseWriter
	request     *http.Request
	accepts     bool
	gzip        *gzip.Writer
	wroteHeader bool
}

func newCompressWriter(w http.ResponseWriter, r *http.Request) *compressWriter {
	return &compressWriter{ResponseWriter: w, request: r, accepts: acceptsGzip(r)}
}

func (c *compressWriter) WriteHeader(status int) {
	if c.wroteHeader {
		c.ResponseWriter.WriteHeader(status)
		return
	}
	c.wroteHeader = true
	c.start(status)
	c.ResponseWriter.WriteHeader(status)
}

func (c *compressWriter) start(status int) {
	header := c.Header()
	if !compressibleContentType(header.Get("Content-Type")) {
		return
	}
	addVary(header, "Accept-Encoding")
	if !c.accepts || c.request.Method == http.MethodHead || status < http.StatusOK ||
		status == http.StatusNoContent || status == http.StatusNotModified || status == http.StatusPartialContent ||
		header.Get("Content-Encoding") != "" || header.Get("Content-Range") != "" {
		return
	}
	if length := header.Get("Content-Length"); length != "" {
		if n, err := strconv.Atoi(length); err == nil && n < minCompressBytes {
			return
		}
	}
	header.Del("Content-Length")
	header.Del("Accept-Ranges")
	header.Set("Content-Encoding", "gzip")
	if etag := header.Get("ETag"); etag != "" && !strings.HasPrefix(etag, "W/") {
		header.Set("ETag", "W/"+etag)
	}
	writer, ok := gzipWriterPool.Get().(*gzip.Writer)
	if !ok {
		writer = gzip.NewWriter(nil)
	}
	writer.Reset(c.ResponseWriter)
	c.gzip = writer
}

func (c *compressWriter) Write(data []byte) (int, error) {
	if !c.wroteHeader {
		if c.Header().Get("Content-Type") == "" {
			c.Header().Set("Content-Type", http.DetectContentType(data))
		}
		c.WriteHeader(http.StatusOK)
	}
	if c.gzip != nil {
		return c.gzip.Write(data)
	}
	return c.ResponseWriter.Write(data)
}

func (c *compressWriter) Flush() {
	// Flushing commits the headers, so decide the encoding first.
	if !c.wroteHeader {
		c.WriteHeader(http.StatusOK)
	}
	if c.gzip != nil {
		if err := c.gzip.Flush(); err != nil {
			return
		}
	}
	if flusher, ok := c.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// Close finishes the gzip stream. It is safe to call more than once.
func (c *compressWriter) Close() {
	if c.gzip == nil {
		return
	}
	// A failed close means the client went away; there is nothing to report.
	_ = c.gzip.Close()
	c.gzip.Reset(nil)
	gzipWriterPool.Put(c.gzip)
	c.gzip = nil
}

func (c *compressWriter) Unwrap() http.ResponseWriter { return c.ResponseWriter }
