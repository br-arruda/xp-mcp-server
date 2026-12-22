package gitstore

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type repositoryToClean struct {
	loose, packs, kept int
	config             string
	worktreeConfig     bool
}

func (r repositoryToClean) put(t *testing.T) string {
	t.Helper()
	git := t.TempDir()
	files := map[string]string{"config": "[core]\n\trepositoryformatversion = 0\n" + r.config}
	for n := range r.loose {
		files[filepath.Join("objects", "17", fmt.Sprintf("%038x", n))] = ""
	}
	// Neither a temporary object nor another name looks like an object to git.
	files[filepath.Join("objects", "17", "tmp_obj_1")] = ""
	files[filepath.Join("objects", "17", strings.Repeat("A", 38))] = ""
	for n := range r.packs + r.kept {
		name := filepath.Join("objects", "pack", fmt.Sprintf("pack-%040x", n))
		files[name+".pack"], files[name+".idx"] = "", ""
		if n >= r.packs {
			files[name+".keep"] = ""
		}
	}
	if r.worktreeConfig {
		files["config.worktree"] = ""
	}
	for name, text := range files {
		path := filepath.Join(git, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return git
}

// Git cleans by itself when the loose objects that it guesses from those of objects/17 pass gc.auto, 6700 by default, or
// when the packs that are not kept pass gc.autoPackLimit, 50. A setting of the repository may change either.
func TestGitIsAskedToCleanOnlyWhenItWould(t *testing.T) {
	for name, tc := range map[string]struct {
		repository repositoryToClean
		want       bool
	}{
		"a new repository":                      {repositoryToClean{}, false},
		"as many loose objects as git allows":   {repositoryToClean{loose: 27}, false},
		"one loose object more":                 {repositoryToClean{loose: 28}, true},
		"as many packs as git allows":           {repositoryToClean{packs: 50}, false},
		"one pack more":                         {repositoryToClean{packs: 51}, true},
		"one pack more, which is kept":          {repositoryToClean{packs: 50, kept: 1}, false},
		"settings of no cleaning":               {repositoryToClean{config: "[remote \"origin\"]\n\turl = /gc\n"}, false},
		"a setting of the cleaning":             {repositoryToClean{config: "[gc]\n\tauto = 1\n"}, true},
		"a setting of the cleaning in capitals": {repositoryToClean{config: "  [ GC ]\n\tauto = 1\n"}, true},
		"settings of another file":              {repositoryToClean{config: "[include]\n\tpath = more\n"}, true},
		"settings of another file, for a case":  {repositoryToClean{config: "[includeIf \"onbranch:main\"]\n\tpath = more\n"}, true},
		"settings of the worktree":              {repositoryToClean{worktreeConfig: true}, true},
	} {
		t.Run(name, func(t *testing.T) {
			if got := wouldClean(tc.repository.put(t)); got != tc.want {
				t.Errorf("wouldClean() = %v, want %v", got, tc.want)
			}
		})
	}
}
