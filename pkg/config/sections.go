package config

import (
	"fmt"
	"sort"
	"sync"

	"github.com/WaylonWalker/markata/pkg/models"
)

// CodeIgnoredConfigSection marks the warning for a top-level config table
// that names a markata-go section but sits outside the markata-go wrapper.
const CodeIgnoredConfigSection = "config.ignored_section"

// ignoredSectionsExtraKey holds the ignored section names found at load time.
const ignoredSectionsExtraKey = "ignored_config_sections"

// markataGoSectionKey is the namespace that holds every markata-go setting.
const markataGoSectionKey = "markata-go"

var sectionNameSources struct {
	sync.RWMutex
	next    int
	sources map[int]func() []string
}

// RegisterSectionNameSource adds a source of plugin config section names,
// such as the plugin registry. Plugins read their settings from
// [markata-go.<name>], so a top-level [<name>] table is almost certainly a
// misplaced setting. Sources are called only when a config file has
// top-level tables other than markata-go. The CLI registers the plugin
// registry in Execute; library callers that load config without it only get
// warnings for built-in section names. The returned function removes the
// source, for example in a test cleanup.
func RegisterSectionNameSource(source func() []string) (unregister func()) {
	if source == nil {
		return func() {}
	}
	sectionNameSources.Lock()
	defer sectionNameSources.Unlock()
	if sectionNameSources.sources == nil {
		sectionNameSources.sources = make(map[int]func() []string)
	}
	id := sectionNameSources.next
	sectionNameSources.next++
	sectionNameSources.sources[id] = source
	return func() {
		sectionNameSources.Lock()
		defer sectionNameSources.Unlock()
		delete(sectionNameSources.sources, id)
	}
}

// ignoredTopLevelSections returns, sorted, the top-level tables of a raw
// config wrapper that markata-go would read only under the markata-go key.
// Tables with other names belong to other tools sharing the file and are
// left alone.
func ignoredTopLevelSections(rawWrapper map[string]any) []string {
	var candidates []string
	for key, value := range rawWrapper {
		if key == markataGoSectionKey {
			continue
		}
		if _, isTable := value.(map[string]any); isTable {
			candidates = append(candidates, key)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	known := knownSectionNames()
	ignored := candidates[:0]
	for _, key := range candidates {
		if known[key] {
			ignored = append(ignored, key)
		}
	}
	sort.Strings(ignored)
	return ignored
}

func knownSectionNames() map[string]bool {
	known := make(map[string]bool)
	for _, key := range knownConfigKeyChildren()[""] {
		known[key] = true
	}
	sectionNameSources.RLock()
	sources := make([]func() []string, 0, len(sectionNameSources.sources))
	for _, source := range sectionNameSources.sources {
		sources = append(sources, source)
	}
	sectionNameSources.RUnlock()
	for _, source := range sources {
		for _, key := range source() {
			known[key] = true
		}
	}
	// Tables the loader reads at the top level are in the right place.
	for _, key := range topLevelSectionKeys {
		delete(known, key)
	}
	return known
}

// IsMarkataSectionName reports whether name is a markata-go section or a
// registered plugin section, so a top-level table with that name would be
// ignored. Tables the loader reads at the top level return false.
func IsMarkataSectionName(name string) bool {
	return knownSectionNames()[name]
}

// recordIgnoredSections stores ignored section names for ValidateConfig.
func recordIgnoredSections(config *models.Config, rawWrapper map[string]any) {
	ignored := ignoredTopLevelSections(rawWrapper)
	if len(ignored) == 0 || config == nil {
		return
	}
	if config.Extra == nil {
		config.Extra = make(map[string]any)
	}
	config.Extra[ignoredSectionsExtraKey] = ignored
}

func ignoredSectionWarnings(config *models.Config) []error {
	ignored, ok := config.Extra[ignoredSectionsExtraKey].([]string)
	if !ok {
		return nil
	}
	warnings := make([]error, 0, len(ignored))
	for _, name := range ignored {
		warnings = append(warnings, ValidationError{
			Field: name,
			Code:  CodeIgnoredConfigSection,
			Message: fmt.Sprintf("top-level [%s] table is ignored; markata-go reads it only as [markata-go.%s] (YAML/JSON: under the markata-go key)",
				name, name),
			IsWarn: true,
		})
	}
	return warnings
}
