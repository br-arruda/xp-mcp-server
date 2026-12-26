package workflow_test

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

const library = "example.com/library@v1.2.3/"

func licences(t *testing.T, library map[string]string) (map[string]string, string, error) {
	t.Helper()
	folder := t.TempDir()
	write(t, filepath.Join(folder, "go.mod"), `module example.com/sample

go 1.27

require example.com/library v1.2.3

replace example.com/library => ./library
`)
	write(t, filepath.Join(folder, "cmd", "xp", "main.go"), `package main

import _ "example.com/library/inside"

func main() {}
`)
	write(t, filepath.Join(folder, "library", "go.mod"), "module example.com/library\n\ngo 1.27\n")
	write(t, filepath.Join(folder, "library", "inside", "inside.go"), "package inside\n\nimport _ \"errors\"\n")
	write(t, filepath.Join(folder, "library", "apart", "apart.go"), "package apart\n")
	for file, content := range library {
		write(t, filepath.Join(folder, "library", filepath.FromSlash(file)), content)
	}
	script, err := filepath.Abs("../../scripts/licences.nu")
	if err != nil {
		t.Fatal(err)
	}
	// Go answers a test from its cache unless a file that the test itself looked at changed, and only nu opens this one.
	if _, err := os.Stat(script); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("nu", script, "out")
	command.Dir = folder
	said, failed := command.CombinedOutput()

	kept := map[string]string{}
	out := filepath.Join(folder, "out")
	if _, err := os.Stat(out); os.IsNotExist(err) {
		return kept, string(said), failed
	}
	if err := filepath.WalkDir(out, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(out, path)
		kept[filepath.ToSlash(name)] = string(content)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return kept, string(said), failed
}

func TestEachLibraryOfAReleaseHasItsLicencesAndNotices(t *testing.T) {
	kept, said, err := licences(t, map[string]string{
		"COPYING":        "the licence",
		"NOTICE.txt":     "the notice",
		"licence.go":     "package library\n",
		"inside/LICENSE": "the licence of what is inside",
		"apart/LICENSE":  "the licence of what is not compiled",
	})
	if err != nil {
		t.Fatalf("%v:\n%s", err, said)
	}
	ofGo := "go@" + strings.TrimPrefix(runtime.Version(), "go") + "/LICENSE"
	if !strings.Contains(kept[ofGo], "The Go Authors") {
		t.Errorf("the licence of Go is not in %s: %q", ofGo, slices.Sorted(maps.Keys(kept)))
	}
	maps.DeleteFunc(kept, func(name, _ string) bool { return strings.HasPrefix(name, "go@") })
	want := map[string]string{
		library + "COPYING":        "the licence",
		library + "NOTICE.txt":     "the notice",
		library + "inside/LICENSE": "the licence of what is inside",
	}
	if !maps.Equal(kept, want) {
		t.Errorf("the libraries have %q, want %q", kept, want)
	}
}

func TestALibraryWithNoLicenceStopsTheRelease(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"nothing":                         {},
		"a notice alone":                  {"NOTICE": "the notice"},
		"a licence of what is not inside": {"apart/LICENSE": "the licence"},
	} {
		t.Run(name, func(t *testing.T) {
			_, said, err := licences(t, files)
			if err == nil {
				t.Error("the script passed")
			}
			contains(t, said, "No licence found", "example.com/library@v1.2.3")
		})
	}
}

// GoReleaser says nothing of a pattern of an archive that finds no file.
func TestTheArchivesTakeTheLicencesFromWhereTheBuildLeavesThem(t *testing.T) {
	content, err := os.ReadFile("../../.goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var release struct {
		Builds []struct {
			Hooks struct{ Post []struct{ Cmd string } }
		}
		Archives []struct{ Files []struct{ Src, Dst string } }
	}
	if err := yaml.Unmarshal(content, &release); err != nil {
		t.Fatal(err)
	}
	if len(release.Builds) != 1 || len(release.Builds[0].Hooks.Post) != 1 || len(release.Archives) != 1 {
		t.Fatalf("not one build with one hook, and one archive: %+v", release)
	}
	folder, found := strings.CutPrefix(release.Builds[0].Hooks.Post[0].Cmd, "nu scripts/licences.nu ")
	if !found {
		t.Fatalf("the build does not run the script: %+v", release.Builds)
	}
	for _, files := range release.Archives[0].Files {
		if files.Dst == "licences" && files.Src == strings.Trim(folder, `"`)+"/**/*" {
			return
		}
	}
	t.Errorf("the archives take nothing from %s: %+v", folder, release.Archives)
}
