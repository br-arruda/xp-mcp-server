package records_test

import (
	"testing"
	"testing/fstest"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestAProjectIsCreatedWithTheRepositoryItBelongsTo(t *testing.T) {
	file, err := records.NewProject("sample", "example.com/acme/sample", nil)
	checkFile(t, file, err, projectPath, "---\nrepository: example.com/acme/sample\n---\n")

	project := readWithoutProblems(t, fstest.MapFS{file.Path: {Data: file.Content}})

	if project.Settings.Repository != "example.com/acme/sample" {
		t.Errorf("repository = %q, want the one it was created with", project.Settings.Repository)
	}
}

func TestAProjectIsCreatedWithThePlacesOfItsDocuments(t *testing.T) {
	decisions := records.Destination{Storage: "local", Path: "docs/decisions/"}
	file, err := records.NewProject("sample", "", map[string]records.Destination{"decisions": decisions})
	checkFile(t, file, err, projectPath, "---\nstorage:\n  decisions:\n    storage: local\n    path: docs/decisions/\n---\n")

	project := readWithoutProblems(t, fstest.MapFS{file.Path: {Data: file.Content}})

	if project.Settings.Storage["decisions"] != decisions {
		t.Errorf("storage = %+v, want the one it was created with", project.Settings.Storage)
	}
}

func TestTheFileOfAProjectIsReadAloneWithItsProblems(t *testing.T) {
	tree := sampleTree()
	tree[projectPath].Data = []byte("---\nlanguage:\n  mode: user\nname: a\n---\n")
	tree[storyPath].Data = []byte("broken")

	project := records.ReadProject(tree, "sample")

	if project.Settings.Language.Mode != "user" || len(project.Iterations) != 0 {
		t.Errorf("project = %+v, want its settings alone", project)
	}
	checkProblems(t, project, []expected{{projectPath, 4, `no field "name"`}})
}

func TestAFileOfTheLayoutSaysTheRecordItBelongsTo(t *testing.T) {
	for path, want := range map[string]string{
		"sample/project.md": "sample/project.md", "sample/iterations/06.md": "sample/iterations/06.md",
		"sample/stories/S066.md": "S066.md", "sample/bugs/B067.md": "B067.md",
		"sample/spikes/K074/README.md": "K074", "sample/spikes/K074/main.go": "K074", "sample/spikes/K074/lib/S066.md": "K074",
		"sample": "", "project.md": "", "sample/xp.db": "", "sample/iterations/6.md": "", "sample/it06/S066.md": "", "sample/bugs/S066.md": "", "sample/stories/B067.md": "", "sample/stories/S66.md": "",
		"sample/spikes/K074": "", "sample/stories/S066.md/README.md": "", "sample/iterations/6/66.md": "", "sample/stories/notes.md": "",
		"other/sample/stories/S066.md": "", "sample/spikes/K074.md": "", "sample/spikes/K074/code/": "",
	} {
		if got := records.RecordOf(path); got != want {
			t.Errorf("RecordOf(%q) = %q, want %q", path, got, want)
		}
	}
}
