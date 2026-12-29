// Tests for reference-only skill documentation across --skill and `skill`.
package skill_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli/commands"
	"github.com/promovaweb/termfy-starter-kit-go/internal/skill"
)

func TestReferenceTopicReturnsOnlyGeneratedCommandReference(t *testing.T) {
	root := commands.Root()
	if !slices.Contains(skill.Topics, "reference") {
		t.Fatalf("expected skill.Topics to contain 'reference'")
	}

	got, err := skill.SkillText(root, "reference")
	if err != nil {
		t.Fatalf("SkillText(reference): %v", err)
	}
	want := strings.TrimRight(skill.CommandReference(root), " \t\r\n")
	if got != want {
		t.Fatalf("SkillText(reference) did not match CommandReference")
	}

	p1, err := cli.Parse(root, []string{"--skill", "reference"})
	if err != nil || p1.Options.String("skill") != "reference" {
		t.Fatalf("Parse(--skill reference): %q, %v", p1.Options.String("skill"), err)
	}
	p2, err := cli.Parse(root, []string{"skill", "reference"})
	if err != nil || !slices.Equal(p2.Args, []string{"reference"}) {
		t.Fatalf("Parse(skill reference): %v, %v", p2.Args, err)
	}

	full, err := skill.SkillText(root, "")
	if err != nil {
		t.Fatalf("SkillText(all): %v", err)
	}
	if parts := strings.Split(full, "## Reference generated from the command registry"); len(parts) != 2 {
		t.Fatalf("expected generated reference section exactly once, got %d parts", len(parts))
	}
}
