package standin_test

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

var mainWithAHome = regexp.MustCompile(`(?s)\nfunc TestMain\(.*standin\.(Main|During)\(`)

func TestEveryPackageWhoseTestsCanStartAProgramRunsThemInAHomeMadeUp(t *testing.T) {
	// go keeps the result until a folder that the test itself read changes, and what go list reads does not count.
	readFolder := func(folder string) {
		if _, err := os.ReadDir(folder); err != nil {
			t.Fatal(err)
		}
	}
	readFolder("..")
	readFolder(filepath.Join("..", "..", "cmd"))
	for _, system := range []string{"linux", "darwin", "windows"} {
		// From the root of the repository go would run this test again whenever a file is created there, as the CI does.
		list := standin.Go("list", "-test", "-json=ForTest,Dir,GoFiles,Deps", "github.com/br-arruda/xp-mcp-server/...")
		list.Env = append(slices.Clone(list.Env), "GOOS="+system)
		var said strings.Builder
		list.Stderr = &said
		listed, err := list.Output()
		if err != nil {
			t.Fatalf("listing the packages of %s: %v\n%s", system, err, said.String())
		}
		madeUp := map[string]bool{}
		for packages := json.NewDecoder(strings.NewReader(string(listed))); ; {
			var tested struct {
				ForTest, Dir  string
				GoFiles, Deps []string
			}
			if err := packages.Decode(&tested); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				t.Fatal(err)
			}
			readFolder(tested.Dir)
			if tested.ForTest == "" || !slices.Contains(tested.Deps, "os/exec") {
				continue
			}
			madeUp[tested.ForTest] = madeUp[tested.ForTest] || slices.ContainsFunc(tested.GoFiles, func(file string) bool {
				content, err := os.ReadFile(filepath.Join(tested.Dir, file))
				if err != nil {
					t.Fatal(err)
				}
				return strings.HasSuffix(file, "_test.go") && mainWithAHome.Match(content)
			})
		}
		if len(madeUp) == 0 {
			t.Errorf("on %s no package was found whose tests can start a program", system)
		}
		for name, has := range madeUp {
			if !has {
				t.Errorf("on %s the tests of %s can start a program in the home of the person: give the package a TestMain that runs them by standin.Main", system, name)
			}
		}
	}
}
