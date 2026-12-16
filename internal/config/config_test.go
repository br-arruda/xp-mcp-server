package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func writeConfig(t *testing.T, folder, content string) string {
	t.Helper()
	path := filepath.Join(folder, "xp", "config.toml")
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(content), 0o600)); err != nil {
		t.Fatal(err)
	}
	return path
}

func read(t *testing.T, home string) config.Config {
	t.Helper()
	found, err := config.Read(home)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	return found
}

func TestWithoutTheFileOrWithoutAKeyTheRecordsAreInTheUsualFolderWithoutARemote(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	usual := config.Place{Folder: filepath.Join(home, ".local/share/xp")}

	if got := read(t, home).Of("acme/repo", "sample"); got != usual {
		t.Errorf("Of() without the file = %+v, want %+v", got, usual)
	}
	for _, content := range []string{"", "# nothing\n", "[projects]\n", "[projects.\"acme/repo/sample\"]\n"} {
		writeConfig(t, filepath.Join(home, ".config"), content)
		if got := read(t, home).Of("acme/repo", "sample"); got != usual {
			t.Errorf("Of() with %q = %+v, want %+v", content, got, usual)
		}
	}
	writeConfig(t, filepath.Join(home, ".config"), "remote = \"/backup\"\n")
	if got := read(t, home).Of("acme/repo", "sample"); got.Folder != usual.Folder || got.Remote != "/backup" {
		t.Errorf("Of() with a remote alone = %+v, want it in the usual folder", got)
	}
}

func TestTheFolderAndTheRemoteAreOfEveryProjectExceptOneThatHasItsOwn(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	writeConfig(t, filepath.Join(home, ".config"), `
folder = "~/records/"
remote = "git@example.com:acme/records.git"

[projects."acme/repo/shared"]
folder = "/srv/shared"
remote = "git@example.com:acme/shared.git"

[projects."acme/group/repo/alone"]
folder = "~"

[projects."acme/repo/same"]
folder = "~/records"

[projects."acme/repo/with-shared"]
folder = "/srv/shared/"
`)
	found := read(t, home)

	general := config.Place{Folder: filepath.Join(home, "records"), Remote: "git@example.com:acme/records.git"}
	shared := config.Place{Folder: "/srv/shared", Remote: "git@example.com:acme/shared.git"}
	for project, want := range map[[2]string]config.Place{
		{"acme/repo", "sample"}: general, {"acme/repo", "same"}: general, {"acme/other", "shared"}: general,
		{"acme/repo", "shared"}: shared, {"acme/repo", "with-shared"}: shared, {"acme/group/repo", "alone"}: {Folder: home},
	} {
		if got := found.Of(project[0], project[1]); got != want {
			t.Errorf("Of(%v) = %+v, want %+v", project, got, want)
		}
	}
	if got, want := found.AllOf("acme/repo"), []config.Place{general, shared}; !slices.Equal(got, want) {
		t.Errorf("AllOf() = %+v, want each place once, %+v", got, want)
	}
}

func TestTheFileIsTheOneOfXDGConfigHomeWhenItIsAnAbsolutePath(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	other := t.TempDir()
	writeConfig(t, filepath.Join(home, ".config"), "folder = \"/usual\"\n")
	writeConfig(t, other, "folder = \"/other\"\n")

	for value, want := range map[string]string{other: "/other", "": "/usual", "relative": "/usual"} {
		t.Setenv("XDG_CONFIG_HOME", value)
		if got := read(t, home).Of("acme/repo", "sample").Folder; got != want {
			t.Errorf("folder with XDG_CONFIG_HOME=%q = %q, want %q", value, got, want)
		}
	}
}

func TestABrokenFileIsRefusedWithItsPathTheLineAndWhatToWrite(t *testing.T) {
	const project = "[projects.\"acme/repo/sample\"]\n"
	for name, test := range map[string]struct{ content, says, write string }{
		"does not parse":                  {"# mine\nfolder = ~/records\n", ":2: ", `folder = "~/records"`},
		"a key twice":                     {"folder = \"/a\"\nfolder = \"/b\"\n", ":2: ", `folder = "~/records"`},
		"unknown key":                     {"\nfolders = \"/a\"\n", `:2: the key "folders" is unknown`, `folder = "~/records"`},
		"unknown key of a project":        {project + "path = \"/a\"\n", `:2: the key "projects.acme/repo/sample.path" is unknown`, `folder = "~/records"`},
		"a project without quotes":        {"[projects.acme.repo]\nfolder = \"/a\"\n", ":", `[projects."acme/repo/sample"]`},
		"a number for a folder":           {"folder = 3\n", ":1: ", `folder = "~/records"`},
		"a relative folder":               {"\nfolder = \"records\"\n", `:2: the folder "records" is relative`, "from / or from ~/"},
		"the folder of another person":    {"folder = \"~other/records\"\n", `:1: the folder "~other/records" is relative`, "from / or from ~/"},
		"an empty folder":                 {project + "folder = \"\"\n", `:2: the folder "" is relative`, "from / or from ~/"},
		"an empty remote":                 {"remote = \"\"\n", ":1: the remote is empty", "write its address, or take the key out"},
		"an empty remote of a project":    {project + "folder = \"/a\"\nremote = \"\"\n", ":3: the remote is empty", "take the key out"},
		"a name without the repository":   {"[projects.sample]\nfolder = \"/a\"\n", `: the project "sample"`, `<organization>/<repository>/<project>`},
		"a name with an empty part":       {"[projects.\"acme//sample\"]\nfolder = \"/a\"\n", `: the project "acme//sample"`, `<organization>/<repository>/<project>`},
		"a name that is an address":       {"[projects.\"git@example.com:acme/repo/sample\"]\n", `: the project "git@example.com:acme/repo/sample"`, `<organization>/<repository>/<project>`},
		"a name with .git":                {"[projects.\"acme/repo.git/sample\"]\n", `: the project "acme/repo.git/sample"`, `<organization>/<repository>/<project>`},
		"a name with a space at an end":   {"[projects.\"acme/repo /sample\"]\n", `: the project "acme/repo /sample"`, `<organization>/<repository>/<project>`},
		"a name with a relative part":     {"[projects.\"./acme/repo/sample\"]\n", `: the project "./acme/repo/sample"`, `<organization>/<repository>/<project>`},
		"a name with the other slash":     {"[projects.'acme\\repo/x/sample']\n", `: the project "acme\\repo/x/sample"`, `<organization>/<repository>/<project>`},
		"a remote without a folder":       {project + "remote = \"/b\"\n", `: the project "acme/repo/sample" has a remote and no folder`, "write the folder"},
		"two remotes for the same folder": {"folder = \"/a\"\nremote = \"/b\"\n" + project + "folder = \"/a/\"\nremote = \"/c\"\n", `: the folder /a has two remotes`, "write the same remote"},
		"two projects that do not agree":  {project + "folder = \"/a\"\nremote = \"/b\"\n[projects.\"acme/repo/z\"]\nfolder = \"/a\"\nremote = \"/c\"\n", `: the folder /a has two remotes`, "write the same remote"},
	} {
		t.Run(name, func(t *testing.T) {
			home := gittest.IsolateFromTheUser(t)
			path := writeConfig(t, filepath.Join(home, ".config"), test.content)

			_, err := config.Read(home)

			if err == nil || !strings.HasPrefix(err.Error(), path+test.says) || !strings.Contains(err.Error(), test.write) {
				t.Errorf("Read() error = %v, want %q and %q", err, path+test.says, test.write)
			}
		})
	}
}

func TestAFileThatCannotBeReadIsRefused(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	path := filepath.Join(home, ".config/xp/config.toml")
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}

	if _, err := config.Read(home); err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("Read() error = %v, want one with %s", err, path)
	}
}

func TestALinkThatLeadsToNoFileIsRefusedAndNotTakenForNoConfiguration(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	path := writeConfig(t, filepath.Join(home, ".config"), "")
	gone := filepath.Join(home, "dotfiles", "config.toml")
	if err := errors.Join(os.Remove(path), os.Symlink(gone, path)); err != nil {
		t.Fatal(err)
	}

	if _, err := config.Read(home); err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), gone) {
		t.Errorf("Read() error = %v, want one with %s and %s", err, path, gone)
	}
}
