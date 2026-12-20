package skills_test

import (
	"bytes"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/skills"
)

func TestTheBinaryCarriesEveryFileOfTheSkillAsItIsInTheCheckout(t *testing.T) {
	assertCarried(t, "xp", skills.XP)
}

func TestTheBinaryCarriesTheBacklogSkillAsItIsInTheCheckout(t *testing.T) {
	assertCarried(t, "xp-backlog", skills.Backlog)
}

func assertCarried(t *testing.T, folder string, carriedSkill fs.FS) {
	t.Helper()
	onDisk := os.DirFS(".")
	err := fs.WalkDir(onDisk, folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		want, err := fs.ReadFile(onDisk, path)
		if err != nil {
			return err
		}
		carried, err := fs.ReadFile(carriedSkill, path)
		if err != nil {
			t.Errorf("the skill file %s is not in the binary: %v", path, err)
		} else if !bytes.Equal(carried, want) {
			t.Errorf("the skill file %s in the binary differs from the one in the checkout", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTheNavigatorTrustsAnAgentByTheOpeningOfTheDescriptionTheBinaryCarries(t *testing.T) {
	navigator, err := os.ReadFile("xp/references/navigator.md")
	if err != nil {
		t.Fatal(err)
	}
	said := strings.Join(strings.Fields(string(navigator)), " ")
	for _, role := range []string{"writer", "reviewer"} {
		quoted := regexp.MustCompile(`"(The ` + role + ` of the XP pair[^"]*)"`).FindStringSubmatch(said)
		carried, err := fs.ReadFile(skills.Agents, "agents/"+role+".md")
		if err != nil {
			t.Fatal(err)
		}
		if quoted == nil || !strings.Contains(string(carried), "\ndescription: "+quoted[1]) {
			t.Errorf("navigator.md quotes %q, which does not open the description of the carried %s", quoted, role)
		}
	}
}
