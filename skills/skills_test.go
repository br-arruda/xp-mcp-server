package skills_test

import (
	"bytes"
	"io/fs"
	"os"
	"testing"

	"github.com/br-arruda/xp-mcp-server/skills"
)

func TestTheBinaryCarriesEveryFileOfTheSkillAsItIsInTheCheckout(t *testing.T) {
	onDisk := os.DirFS(".")
	err := fs.WalkDir(onDisk, "xp", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		want, err := fs.ReadFile(onDisk, path)
		if err != nil {
			return err
		}
		carried, err := fs.ReadFile(skills.XP, path)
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
