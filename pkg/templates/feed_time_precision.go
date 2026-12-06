package templates

import (
	"regexp"

	"gopkg.in/yaml.v3"

	"github.com/WaylonWalker/markata/pkg/models"
)

var feedClockPattern = regexp.MustCompile(`[Tt ]\d{1,2}:\d{1,3}(:\d{1,3})?`)

// feedTimePrecision uses the source scalar instead of the normalized midnight
// value. It follows the loader's publication date alias precedence.
func feedTimePrecision(p *models.Post) string {
	if p.Date == nil || p.RawFrontmatter == "" {
		return ""
	}
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(p.RawFrontmatter), &node); err != nil || len(node.Content) != 1 {
		return ""
	}
	mapping := node.Content[0]
	if mapping.Kind != yaml.MappingNode {
		return ""
	}
	for _, key := range []string{"publishdate", "date", "pubdate"} {
		for i := 0; i+1 < len(mapping.Content); i += 2 {
			if mapping.Content[i].Value != key {
				continue
			}
			value := mapping.Content[i+1]
			if value.Kind == yaml.AliasNode && value.Alias != nil {
				value = value.Alias
			}
			if value.Tag == "!!null" {
				continue
			}
			if value.Kind != yaml.ScalarNode {
				return ""
			}
			parts := feedClockPattern.FindStringSubmatch(value.Value)
			if len(parts) == 0 {
				return ""
			}
			if parts[1] != "" {
				return "second"
			}
			return "minute"
		}
	}
	return ""
}
