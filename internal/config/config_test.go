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

func TestWithoutTheFileOrWithoutAKeyTheRecordsOfAnOrganizationAreInTheFolderOfItsNameWithoutARemote(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	usual := config.Place{Folder: filepath.Join(home, ".local/share/xp/acme")}

	if got := read(t, home).Of("acme"); got != usual {
		t.Errorf("Of() without the file = %+v, want %+v", got, usual)
	}
	for _, content := range []string{"", "# nothing\n", "[organizations]\n", "[organizations.acme]\n"} {
		writeConfig(t, filepath.Join(home, ".config"), content)
		if got := read(t, home); got.Of("acme") != usual || got.DefaultOrganization != "" {
			t.Errorf("Read() of %q = %+v, want %+v and no default", content, got, usual)
		}
	}
}

func TestEachOrganizationHasItsFolderAndItsRemoteAndOneIsTheDefault(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	writeConfig(t, filepath.Join(home, ".config"), `
folder = "~/records/"
default-organization = "acme"

[organizations.acme]
remote = "git@example.com:acme/records.git"

[organizations."beta/team"]
remote = "git@example.com:beta/records.git"
`)
	found := read(t, home)

	for organization, want := range map[string]config.Place{
		"acme":      {Folder: filepath.Join(home, "records", "acme"), Remote: "git@example.com:acme/records.git"},
		"beta/team": {Folder: filepath.Join(home, "records", "beta", "team"), Remote: "git@example.com:beta/records.git"},
		"other":     {Folder: filepath.Join(home, "records", "other")},
	} {
		if got := found.Of(organization); got != want {
			t.Errorf("Of(%s) = %+v, want %+v", organization, got, want)
		}
	}
	if found.DefaultOrganization != "acme" {
		t.Errorf("the default organization is %q, want acme", found.DefaultOrganization)
	}
}

func TestAProjectWithNoRepositoryIsConfirmedForTheHostOnlyByItsKey(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	for content, want := range map[string]bool{"": false, "create-without-repository = false\n": false, "create-without-repository = true\n": true} {
		writeConfig(t, filepath.Join(home, ".config"), content)
		if got := read(t, home).CreateWithoutRepository; got != want {
			t.Errorf("CreateWithoutRepository of %q = %v, want %v", content, got, want)
		}
	}
}

func TestTheOrganizationsOfAHostAreTheRepositoriesInTheFolderOfTheRecords(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	if names, err := read(t, home).Organizations(); err != nil || names != nil {
		t.Errorf("Organizations() with no folder = %v, %v, want none", names, err)
	}
	folder := filepath.Join(home, ".local/share/xp")
	for _, made := range []string{"beta/.git/HEAD", "acme/.git/HEAD", "notes/read.me", ".old/.git/HEAD", "left/.git/xp-lock"} {
		gittest.WriteFile(t, filepath.Join(folder, made), "")
	}

	if names, err := read(t, home).Organizations(); err != nil || !slices.Equal(names, []string{"acme", "beta"}) {
		t.Errorf("Organizations() = %v, %v, want acme and beta", names, err)
	}
}

func TestTheFileIsTheOneOfXDGConfigHomeWhenItIsAnAbsolutePath(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	other := t.TempDir()
	writeConfig(t, filepath.Join(home, ".config"), onThisSystem("folder = \"/usual\"\n"))
	writeConfig(t, other, onThisSystem("folder = \"/other\"\n"))

	for value, want := range map[string]string{other: gittest.Whole("/other/acme"), "": gittest.Whole("/usual/acme"), "relative": gittest.Whole("/usual/acme")} {
		t.Setenv("XDG_CONFIG_HOME", value)
		if got := read(t, home).Of("acme").Folder; got != want {
			t.Errorf("folder with XDG_CONFIG_HOME=%q = %q, want %q", value, got, want)
		}
	}
}

func TestABrokenFileIsRefusedWithItsPathTheLineAndWhatToWrite(t *testing.T) {
	const notAName = "is not the name of an organization"
	for name, test := range map[string]struct{ content, says, write string }{
		"does not parse":                  {"# mine\nfolder = ~/records\n", ":2: ", `folder = "~/records"`},
		"a key twice":                     {"folder = \"/a\"\nfolder = \"/b\"\n", ":2: ", `folder = "~/records"`},
		"unknown key":                     {"\nfolders = \"/a\"\n", `:2: the key "folders" is unknown`, `folder = "~/records"`},
		"unknown key of an organization":  {"[organizations.acme]\nfolder = \"/a\"\n", `:2: the key "organizations.acme.folder" is unknown`, `[organizations.acme]`},
		"the one remote of before":        {"remote = \"/b\"\n", `:1: the key "remote" is unknown`, "the scripts of the release v0.27.0 of xp"},
		"the table of projects of before": {"[projects.\"acme/repo/sample\"]\n", `:1: the key "projects`, "the scripts of the release v0.27.0 of xp"},
		"a number for a folder":           {"folder = 3\n", ":1: ", `folder = "~/records"`},
		"a relative folder":               {"\nfolder = \"records\"\n", `:2: the folder "records" is relative`, wholePath},
		"the folder of another person":    {"folder = \"~other/records\"\n", `:1: the folder "~other/records" is relative`, wholePath},
		"an empty folder":                 {"folder = \"\"\n", `:1: the folder "" is relative`, wholePath},
		"an empty remote":                 {"[organizations.acme]\nremote = \"\"\n", ":2: the remote is empty", "write its address, or take the key out"},
		"a name with an empty part":       {"[organizations.'acme//team']\n", ": the table [organizations]: ", notAName},
		"a name that is an address":       {"[organizations.'git@example.com:acme']\n", ": the table [organizations]: ", notAName},
		"a name with a space at an end":   {"[organizations.'acme ']\n", ": the table [organizations]: ", notAName},
		"a name that leads out":           {"[organizations.'../acme']\n", ": the table [organizations]: ", notAName},
		"a name with the other slash":     {"[organizations.'acme\\team']\n", ": the table [organizations]: ", notAName},
		"a text for a yes":                {"\ncreate-without-repository = \"yes\"\n", ":2: the value of \"create-without-repository\" is not of the kind it takes; write it as in:", "create-without-repository = true"},
		"a text for an accepted folder":   {"[hooks]\n\"/a\" = \"yes\"\n", ":2: the value of \"hooks." + gittest.Drive() + "/a\" is not of the kind it takes; write it as in:", "[hooks]"},
		"a default that is no name":       {"default-organization = \"/acme\"\n", ": default-organization: ", notAName},
	} {
		t.Run(name, func(t *testing.T) {
			home := gittest.IsolateOnANewHost(t)
			path := writeConfig(t, filepath.Join(home, ".config"), onThisSystem(test.content))

			_, err := config.Read(home)

			if err == nil || !strings.HasPrefix(err.Error(), path+test.says) || !strings.Contains(err.Error(), test.write) {
				t.Errorf("Read() error = %v, want %q and %q", err, path+test.says, test.write)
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
		if got := read(t, home).Of("acme").Folder; got != filepath.Join(want, "acme") {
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
