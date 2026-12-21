package config_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/editor"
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

// onThisSystem has the paths of content, written from /, whole on the system of this host.
func onThisSystem(content string) string {
	return strings.NewReplacer(`"/`, `"`+gittest.Drive()+"/", `'/`, `'`+gittest.Drive()+"/").Replace(content)
}

// wholePath is how the refusal of a relative path says that a whole one starts on this system.
var wholePath = map[bool]string{true: `from its drive, as C:\, or from ~\`, false: "from / or from ~/"}[runtime.GOOS == "windows"]

func read(t *testing.T, home string) config.Config {
	t.Helper()
	found, err := config.Read(home)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	return found
}

func TestWithoutTheFileOrWithoutAKeyTheRecordsAreInTheUsualFolderWithoutARemote(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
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
	home := gittest.IsolateOnANewHost(t)
	writeConfig(t, filepath.Join(home, ".config"), onThisSystem(`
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
`))
	found := read(t, home)

	general := config.Place{Folder: filepath.Join(home, "records"), Remote: "git@example.com:acme/records.git"}
	shared := config.Place{Folder: gittest.Whole("/srv/shared"), Remote: "git@example.com:acme/shared.git"}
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
	home := gittest.IsolateOnANewHost(t)
	other := t.TempDir()
	writeConfig(t, filepath.Join(home, ".config"), onThisSystem("folder = \"/usual\"\n"))
	writeConfig(t, other, onThisSystem("folder = \"/other\"\n"))

	for value, want := range map[string]string{other: gittest.Whole("/other"), "": gittest.Whole("/usual"), "relative": gittest.Whole("/usual")} {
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
		"a relative folder":               {"\nfolder = \"records\"\n", `:2: the folder "records" is relative`, wholePath},
		"the folder of another person":    {"folder = \"~other/records\"\n", `:1: the folder "~other/records" is relative`, wholePath},
		"an empty folder":                 {project + "folder = \"\"\n", `:2: the folder "" is relative`, wholePath},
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
			home := gittest.IsolateOnANewHost(t)
			path := writeConfig(t, filepath.Join(home, ".config"), onThisSystem(test.content))
			says := strings.ReplaceAll(test.says, "the folder /a ", "the folder "+gittest.Whole("/a")+" ")

			_, err := config.Read(home)

			if err == nil || !strings.HasPrefix(err.Error(), path+says) || !strings.Contains(err.Error(), test.write) {
				t.Errorf("Read() error = %v, want %q and %q", err, path+says, test.write)
			}
		})
	}
}

func TestAFileThatCannotBeReadIsRefused(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	path := filepath.Join(home, ".config/xp/config.toml")
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}

	if _, err := config.Read(home); err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("Read() error = %v, want one with %s", err, path)
	}
}

func TestALinkThatLeadsToNoFileIsRefusedAndNotTakenForNoConfiguration(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	path := writeConfig(t, filepath.Join(home, ".config"), "")
	gone := filepath.Join(home, "dotfiles", "config.toml")
	if err := errors.Join(os.Remove(path), os.Symlink(gone, path)); err != nil {
		t.Fatal(err)
	}

	if _, err := config.Read(home); err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), gone) {
		t.Errorf("Read() error = %v, want one with %s and %s", err, path, gone)
	}
}

func TestAFolderIsTakenAsAWholePathOfTheSystemOrFromTheHomeAndARelativeOneIsRefusedWithTheFormsOfTheSystem(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	taken := map[string]string{`'~/records'`: filepath.Join(home, "records"), `"~"`: home}
	refused := []string{`'records'`, `'~other/records'`, `'.\records'`}
	if runtime.GOOS == "windows" {
		taken[`'~\records'`] = filepath.Join(home, "records")
		taken[`'C:\srv\records'`] = `C:\srv\records`
		taken[`'C:/srv/records/'`] = `C:\srv\records`
		taken[`'\\server\share\records'`] = `\\server\share\records`
		refused = append(refused, `'\srv\records'`, `'/srv/records'`, `'C:records'`)
	} else {
		taken[`'/srv/records/'`] = "/srv/records"
		refused = append(refused, `'~\records'`)
	}
	for written, want := range taken {
		writeConfig(t, filepath.Join(home, ".config"), "folder = "+written+"\n")
		if got := read(t, home).Of("acme/repo", "sample").Folder; got != want {
			t.Errorf("the folder written as %s is %q, want %q", written, got, want)
		}
	}
	for _, written := range refused {
		path := writeConfig(t, filepath.Join(home, ".config"), "folder = "+written+"\n")
		says := fmt.Sprintf("%s:1: the folder %q is relative; write its whole path, %s", path, strings.Trim(written, "'"), wholePath)
		if _, err := config.Read(home); err == nil || err.Error() != says {
			t.Errorf("Read() of the folder written as %s error = %v, want %q", written, err, says)
		}
	}
}

func TestTheEditorIsAProgramOfThePATHOrAWholePathWithItsArguments(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	if got := read(t, home).Editor; got.Program != "" || got.Args != nil {
		t.Errorf("the editor with no table is %+v, want none", got)
	}
	for written, want := range map[string]editor.Editor{
		"[editor]\ncommand = \"code\"\nargs = [\"--wait\", \"a b\"]\n": {Program: "code", Args: []string{"--wait", "a b"}},
		"[editor]\ncommand = \"~/bin/ed\"\n":                           {Program: filepath.Join(home, "bin", "ed")},
		onThisSystem("[editor]\ncommand = '/opt/My Editor/ed'\n"):      {Program: gittest.Whole("/opt/My Editor/ed")},
	} {
		writeConfig(t, filepath.Join(home, ".config"), written)
		if got := read(t, home).Editor; got.Program != want.Program || !slices.Equal(got.Args, want.Args) {
			t.Errorf("the editor of %q is %+v, want %+v", written, got, want)
		}
	}
	for written, says := range map[string]string{
		"[editor]\ncommand = \"bin/ed\"\n": `:2: the command "bin/ed" is relative; write a name that the PATH finds, or its whole path, ` + wholePath,
		"[editor]\ncommand = \"\"\n":       `:2: the command of [editor] is empty; write the program of the editor, or take the table out`,
		"[editor]\nargs = [\"-w\"]\n":      `: the table [editor] has args and no command; write the program of the editor in command`,
		"[editor]\nprogram = \"ed\"\n":     `:2: the key "editor.program" is unknown`,
	} {
		path := writeConfig(t, filepath.Join(home, ".config"), written)
		if _, err := config.Read(home); err == nil || !strings.HasPrefix(err.Error(), path+says) {
			t.Errorf("Read() of %q error = %v, want %q", written, err, path+says)
		}
	}
}

func TestAShellThatAnOlderXPConfirmedIsReadWithNoRefusalAndNotUsed(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	writeConfig(t, filepath.Join(home, ".config"), onThisSystem("[programs]\ngit = \"/usr/bin/git\"\nsh = \"sh\"\n"))

	if got := read(t, home).Programs.Kept; len(got) != 1 || got["git"] != gittest.Whole("/usr/bin/git") {
		t.Errorf("the programs kept are %v, want git alone", got)
	}
}
