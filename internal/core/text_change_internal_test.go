package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWhenAFileTakesThePlaceOfTheTextMovedAsideWhatWasMovedBecomesThePreviousCopyAndTheRefusalSaysSo(t *testing.T) {
	for _, read := range []string{"Moved.\n", "Read before it changed.\n"} {
		t.Run(read, func(t *testing.T) {
			folder := t.TempDir()
			path := filepath.Join(folder, "14a.md")
			if err := os.WriteFile(path, []byte("Moved.\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { textMovedAside = func() {} })
			textMovedAside = func() {
				if err := os.WriteFile(path, []byte("Saved in an editor.\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			text := Text{Project: "feature-a", Type: "story", Label: "14a", Path: path}

			err := replaceText(text, []byte("Mine.\n"), versionOf([]byte(read)), false)

			want := "another file took the place of " + path + " while the text was being written, and the text it replaced " +
				"is kept in " + path + ".previous; " + staleText(text, []byte("Saved in an editor.\n"), versionOf([]byte(read))).Error()
			if err == nil || err.Error() != want {
				t.Errorf("replaceText() error = %v, want %q", err, want)
			}
			if got, want := filesIn(t, folder), "14a.md=Saved in an editor.\n|14a.md.previous=Moved.\n"; got != want {
				t.Errorf("the files after the refusal are %q, want %q", got, want)
			}
		})
	}
}

func filesIn(t *testing.T, folder string) string {
	t.Helper()
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, entry := range entries {
		content, err := os.ReadFile(filepath.Join(folder, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, entry.Name()+"="+string(content))
	}
	return strings.Join(files, "|")
}
