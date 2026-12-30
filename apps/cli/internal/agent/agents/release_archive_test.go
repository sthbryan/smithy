package agents

import (
	"os"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/skills"
)

func TestReleaseArchiveListsEveryKnownSkill(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("../../../../../tools/scripts/release-build.sh")
	if err != nil {
		t.Fatal(err)
	}
	var line string
	for _, l := range strings.Split(string(b), "\n") {
		if strings.Contains(l, "smithy-skills.tar.gz") && strings.HasPrefix(l, "pack ") {
			line = l
		}
	}
	if line == "" {
		t.Fatal("release-build.sh has no smithy-skills.tar.gz pack line")
	}
	fields := strings.Fields(line)
	for _, k := range skills.Known {
		if !containsField(fields, k) {
			t.Errorf("release archive misses skill %q", k)
		}
	}
}

// Every platform's archive carries the skills, so an install downloads nothing else.
func TestReleaseArchivesCarryTheSkills(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("../../../../../tools/scripts/release-build.sh")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	packed, copied := strings.Index(s, `pack "$out/`+skills.SkillsArchive), strings.Index(s, `cp "$out/`+skills.SkillsArchive+`" "$d/`)
	if packed < 0 || copied < packed || !strings.Contains(s, "ripgrep-LICENSE.txt "+skills.SkillsArchive+`"`) {
		t.Fatal("release-build.sh does not put the skills in the platform archives")
	}
}

func TestReleaseBuildsOnlyArchives(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("../../../../../tools/scripts/release-build.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, legacy := range []string{"smithy-rg-", "gzip ", `"$out/ripgrep-LICENSE.txt"`, `"$out/smithy-$os-$arch.exe"`} {
		if strings.Contains(string(b), legacy) {
			t.Errorf("release-build.sh still writes a pre-0.28 loose asset (%s)", legacy)
		}
	}
}

func containsField(fs []string, s string) bool {
	for _, f := range fs {
		if f == s {
			return true
		}
	}
	return false
}
