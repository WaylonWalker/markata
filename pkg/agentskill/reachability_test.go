package agentskill

import (
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// skillPathReference matches a relative bundle path such as
// topics/roads.md, reference/feed-patterns.md, or a bare sibling name such
// as visual-authoring.md inside a topic.
var skillPathReference = regexp.MustCompile(`[A-Za-z0-9_./-]+\.(?:md|toml|html|json)`)

// TestSiteSkill_EveryFileReachableFromSkillMD walks references starting at
// SKILL.md, the only file an agent is guaranteed to read. A file nothing
// links to is dead weight that agents never discover.
func TestSiteSkill_EveryFileReachableFromSkillMD(t *testing.T) {
	skillFS, err := SiteSkill()
	if err != nil {
		t.Fatal(err)
	}
	files, err := ListFiles()
	if err != nil {
		t.Fatal(err)
	}
	inBundle := make(map[string]bool, len(files))
	for _, f := range files {
		inBundle[f] = true
	}

	reached := map[string]bool{"SKILL.md": true}
	queue := []string{"SKILL.md"}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if !strings.HasSuffix(current, ".md") {
			continue
		}
		data, err := fs.ReadFile(skillFS, current)
		if err != nil {
			t.Fatal(err)
		}
		for _, ref := range skillPathReference.FindAllString(string(data), -1) {
			ref = strings.TrimPrefix(ref, "./")
			for _, candidate := range []string{path.Clean(ref), path.Join(path.Dir(current), ref)} {
				if inBundle[candidate] && !reached[candidate] {
					reached[candidate] = true
					queue = append(queue, candidate)
				}
			}
		}
	}

	var unreachable []string
	for _, f := range files {
		if !reached[f] {
			unreachable = append(unreachable, f)
		}
	}
	sort.Strings(unreachable)
	if len(unreachable) > 0 {
		t.Fatalf("bundled files not referenced from SKILL.md (directly or via a referenced file): %v\n"+
			"Add each one to the routing table in SKILL.md or reference it from a topic.", unreachable)
	}
}

// TestSiteSkill_DescriptionIsScoped keeps the trigger description short and
// anchored on Markata so the skill does not fire for generic chart or
// diagram work in unrelated repositories.
func TestSiteSkill_DescriptionIsScoped(t *testing.T) {
	skillFS, err := SiteSkill()
	if err != nil {
		t.Fatal(err)
	}
	data, err := fs.ReadFile(skillFS, "SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	var description string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "description: ") {
			description = strings.TrimPrefix(line, "description: ")
			break
		}
	}
	if description == "" {
		t.Fatal("SKILL.md frontmatter has no single-line description")
	}
	if len(description) > 400 {
		t.Errorf("description is %d characters; keep it at or under 400", len(description))
	}
	if !strings.HasPrefix(description, "Markata") {
		t.Errorf("description must lead with Markata so it does not trigger on generic visual work: %q", description)
	}
	for _, phrase := range []string{"markata-go.toml", "visualize this session", "visualize this", "make a visual post"} {
		if !strings.Contains(description, phrase) {
			t.Errorf("description is missing %q", phrase)
		}
	}
}
