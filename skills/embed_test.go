package skills

import (
	"os"
	"strings"
	"testing"
)

// TestCatalogMatchesShippedSkills keeps the embedded catalog and the directory
// honest: every skills/<name>/SKILL.md is installed, and every installed skill
// names itself in its frontmatter.
func TestCatalogMatchesShippedSkills(t *testing.T) {
	shipped := All()
	if len(shipped) == 0 {
		t.Fatal("All() returned no skills")
	}

	catalogued := make(map[string]bool, len(shipped))
	for _, skill := range shipped {
		if skill.Name == "" || skill.Summary == "" || skill.Content == "" {
			t.Fatalf("skill %+v is incomplete", skill)
		}
		if catalogued[skill.Name] {
			t.Fatalf("duplicate skill %q", skill.Name)
		}
		catalogued[skill.Name] = true
		if !strings.HasPrefix(skill.Content, "---\nname: "+skill.Name+"\n") {
			t.Fatalf("skills/%s/SKILL.md does not open with its frontmatter name", skill.Name)
		}
		if !strings.Contains(skill.Content, "\ndescription: ") {
			t.Fatalf("skills/%s/SKILL.md has no frontmatter description", skill.Name)
		}
	}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read skills directory: %v", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if !catalogued[entry.Name()] {
			t.Fatalf("skills/%s is not in the embedded catalog, so setup never installs it", entry.Name())
		}
	}
}
