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

func TestTheBinaryCarriesEverySmallSkillAsItIsInTheCheckout(t *testing.T) {
	small, err := fs.Glob(os.DirFS("."), "xp-*")
	if err != nil || len(small) == 0 {
		t.Fatalf("the small skills of the checkout are %v (%v), want some", small, err)
	}
	for _, folder := range small {
		assertCarried(t, folder, skills.Small)
	}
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

// A checkout on Windows may give every file CRLF, and xp reads by LF what it carries: the front matter of an agent
// that ends in CRLF is none.
func TestNoFileThatTheBinaryCarriesHasCRLF(t *testing.T) {
	for _, carried := range []fs.FS{skills.XP, skills.Agents, skills.Small} {
		err := fs.WalkDir(carried, ".", func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			content, err := fs.ReadFile(carried, path)
			if bytes.Contains(content, []byte("\r\n")) {
				t.Errorf("the carried file %s has CRLF, want LF alone, as .gitattributes asks of every checkout", path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestARefinementInvestigatesAndWritesItInTheItemBeforeItAsks(t *testing.T) {
	content, err := fs.ReadFile(skills.XP, "xp/references/refinement.md")
	if err != nil {
		t.Fatal(err)
	}
	after := string(content)
	for _, step := range []string{"\n## 1. Investigate, with no question\n", "\n## 2. Write it in the item\n", "`change_text`", "\n## 3. Bring the open decisions\n", "recommend"} {
		_, rest, found := strings.Cut(after, step)
		if !found {
			t.Fatalf("refinement.md does not have %q after what comes before it", step)
		}
		after = rest
	}
}
