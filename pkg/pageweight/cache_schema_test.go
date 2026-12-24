package pageweight

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// cachedLayouts records, per cacheSchema, the layout of every type the page
// cache encodes. When a field of Page, pageCacheEntry, pageCacheFile or
// fileidentity.Identity changes, bump cacheSchema and add its layout here, so
// that caches written by an earlier layout are ignored rather than misread.
var cachedLayouts = map[int]string{
	1: "pageCacheFile{Schema int; Observed int64; Pages map[string]pageweight.pageCacheEntry} " +
		"pageCacheEntry{Identity fileidentity.Identity; Hash [32]uint8; Metrics pageweight.Page} " +
		"Identity{Device uint64; Inode uint64; Size int64; Mode uint32; Modified int64; Changed int64} " +
		"Page{Path string; Kind string; HTMLBytes int; EmbeddedJSONBytes int; InlineJSBytes int; " +
		"InlineCSSBytes int; PostCopyJSONBytes int; SidebarJSONBytes int; GraphAttributeBytes int; " +
		"StylesheetLinks int; ExternalScripts int; ImageElements int; IframeElements int; Findings []pageweight.Finding} " +
		"Finding{Code string; Bytes int; BudgetBytes int; Advice string}",
}

func structLayout(value any) string {
	typ := reflect.TypeOf(value)
	fields := make([]string, 0, typ.NumField())
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		fields = append(fields, fmt.Sprintf("%s %s", field.Name, field.Type))
	}
	return typ.Name() + "{" + strings.Join(fields, "; ") + "}"
}

func TestCacheSchemaPinsCachedLayout(t *testing.T) {
	var entry pageCacheEntry
	got := strings.Join([]string{
		structLayout(pageCacheFile{}),
		structLayout(entry),
		structLayout(entry.Identity),
		structLayout(Page{}),
		structLayout(Finding{}),
	}, " ")
	want, ok := cachedLayouts[cacheSchema]
	if !ok {
		t.Fatalf("cacheSchema %d has no recorded layout; add it to cachedLayouts:\n%s", cacheSchema, got)
	}
	if got != want {
		t.Fatalf("the cached layout changed without a cacheSchema bump.\nBump cacheSchema and record:\n%s\nrecorded for schema %d:\n%s", got, cacheSchema, want)
	}
}
