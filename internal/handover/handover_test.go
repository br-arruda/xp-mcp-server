package handover_test

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/handover"
	"github.com/br-arruda/xp-mcp-server/internal/shell"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

const (
	claudeCommand = "claude mcp add --scope user xp -- xp mcp"
	codexCommand  = "codex mcp add xp -- xp mcp"
)

// aMachine has a home and a repository of code of its own, where the PATH finds only what is given.
func aMachine(t *testing.T, inPath ...string) handover.Machine {
	t.Helper()
	return handover.Machine{
		Home: t.TempDir(), Repository: t.TempDir(), Name: "xp", Command: "xp",
		InPath: func(program string) bool {
			for _, one := range inPath {
				if one == program {
					return true
				}
			}
			return false
		},
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func checkSteps(t *testing.T, machine handover.Machine, want ...handover.Step) {
	t.Helper()
	got := machine.Steps()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the steps are\n%#v\nwant\n%#v", got, want)
	}
}

func missing(what, command string) handover.Step {
	return handover.Step{What: what, State: handover.Missing, Command: command}
}

func TestAnAssistantThatIsNotInstalledIsNotListed(t *testing.T) {
	checkSteps(t, aMachine(t))
}

func TestClaudeCodeWithNoServerOfXPIsToldTheCommandThatRegistersIt(t *testing.T) {
	inPath := aMachine(t, "claude")
	checkSteps(t, inPath, missing("register xp in Claude Code", claudeCommand))

	withItsFile := aMachine(t)
	write(t, filepath.Join(withItsFile.Home, ".claude.json"), `{"mcpServers": {"other": {"command": "npx", "args": ["other", "mcp"]}}}`)
	checkSteps(t, withItsFile, missing("register xp in Claude Code", claudeCommand))
}

func TestClaudeCodeIsNotListedWhenAServerRunsThisProgramInAnyPlaceItReads(t *testing.T) {
	for _, test := range []struct{ name, file, content string }{
		{"of the person", ".claude.json", `{"mcpServers": {"records": {"type": "stdio", "command": "xp", "args": ["mcp"]}}}`},
		{"by its full path", ".claude.json", `{"mcpServers": {"xp": {"command": "/opt/bin/xp", "args": ["mcp"]}}}`},
		{"of this repository", ".claude.json", `{"projects": {"REPOSITORY": {"mcpServers": {"xp": {"command": "xp", "args": ["mcp"]}}}}}`},
		{"of the project", "REPOSITORY/.mcp.json", `{"mcpServers": {"xp": {"command": "xp", "args": ["mcp"]}}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			machine := aMachine(t, "claude")
			path := strings.ReplaceAll(filepath.Join(machine.Home, test.file), filepath.Join(machine.Home, "REPOSITORY"), machine.Repository)
			write(t, path, strings.ReplaceAll(test.content, "REPOSITORY", keyOf(machine.Repository)))

			checkSteps(t, machine)
		})
	}
}

func TestAServerOfAnotherProgramOrOfAnotherRepositoryIsNotThisOne(t *testing.T) {
	for _, content := range []string{
		`{"mcpServers": {"xp": {"command": "xp", "args": ["serve"]}}}`,
		`{"mcpServers": {"xp": {"command": "xp-dev", "args": ["mcp"]}}}`,
		`{"mcpServers": {"xp": {"type": "http", "url": "https://example.com/xp"}}}`,
		`{"projects": {"/elsewhere": {"mcpServers": {"xp": {"command": "xp", "args": ["mcp"]}}}}}`,
	} {
		machine := aMachine(t, "claude")
		write(t, filepath.Join(machine.Home, ".claude.json"), content)

		checkSteps(t, machine, missing("register xp in Claude Code", claudeCommand))
	}
}

func TestTheDevelopmentBuildIsRegisteredByItsNameAndByItsPathWhenThePATHDoesNotFindIt(t *testing.T) {
	machine := aMachine(t, "claude")
	machine.Name, machine.Command = "xp-dev", "/home/ana/build/xp-dev"
	write(t, filepath.Join(machine.Home, ".claude.json"), `{"mcpServers": {"xp": {"command": "xp", "args": ["mcp"]}}}`)

	checkSteps(t, machine, missing("register xp-dev in Claude Code", "claude mcp add --scope user xp-dev -- /home/ana/build/xp-dev mcp"))

	write(t, filepath.Join(machine.Home, ".claude.json"), `{"mcpServers": {"xp-dev": {"command": "xp-dev", "args": ["mcp"]}}}`)
	checkSteps(t, machine)
}

func TestOnWindowsAServerThatRunsXPExeByAnyPathAndCaseIsOneOfThisProgram(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	for _, command := range []string{"xp.exe", "XP.EXE", `C:\Program Files\xp\xp.exe`, "C:/tools/Xp.exe"} {
		machine := aMachine(t, "claude")
		write(t, filepath.Join(machine.Home, ".claude.json"), `{"mcpServers": {"records": {"command": `+strconv.Quote(command)+`, "args": ["mcp"]}}}`)

		checkSteps(t, machine)
	}
}

func TestOutsideWindowsAServerThatRunsXPExeIsOfAnotherProgram(t *testing.T) {
	t.Cleanup(system.Pretend(false))
	machine := aMachine(t, "claude")
	write(t, filepath.Join(machine.Home, ".claude.json"), `{"mcpServers": {"records": {"command": "/opt/xp.exe", "args": ["mcp"]}}}`)

	checkSteps(t, machine, missing("register xp in Claude Code", claudeCommand))
}

func TestAFileOfClaudeCodeThatCannotBeReadMakesItsServerUnknown(t *testing.T) {
	machine := aMachine(t)
	file := filepath.Join(machine.Home, ".claude.json")
	write(t, file, `{"mcpServers": `)

	unknown := func(where string) {
		t.Helper()
		steps := machine.Steps()
		if len(steps) != 1 || steps[0].State != handover.Unknown || steps[0].Command != claudeCommand || !strings.HasPrefix(steps[0].Why, file+" cannot be read: ") {
			t.Errorf("%s, the steps are %#v, want one unknown, saying why, with %q", where, steps, claudeCommand)
		}
	}
	unknown("with no server anywhere")

	write(t, filepath.Join(machine.Repository, ".mcp.json"), `{"mcpServers": {"xp": {"command": "xp", "args": ["mcp"]}}}`)
	unknown("with a server of the project, which that file may refuse")

	settings := filepath.Join(machine.Home, ".claude", "settings.json")
	write(t, settings, `{"disabledMcpjsonServers": ["xp"]}`)
	for onWindows, editor := range map[bool]string{true: "notepad ", false: "vi "} {
		t.Cleanup(system.Pretend(onWindows))
		checkSteps(t, machine, handover.Step{What: "open " + settings + " and take the server xp of .mcp.json out of its disabledMcpjsonServers",
			State: handover.Disabled, Command: editor + shell.Word(settings)})
	}
}

func TestCodexIsInstalledWhenThePATHFindsItOrItsHomeHasMoreThanTheAgentsOfXP(t *testing.T) {
	onlyAgents := aMachine(t)
	write(t, filepath.Join(onlyAgents.Home, ".codex", "agents", "xp-writer.toml"), "name = \"xp-writer\"\n")
	checkSteps(t, onlyAgents)

	write(t, filepath.Join(onlyAgents.Home, ".codex", "auth.json"), "{}")
	checkSteps(t, onlyAgents, missing("register xp in Codex", codexCommand))

	checkSteps(t, aMachine(t, "codex"), missing("register xp in Codex", codexCommand))
}

func TestCodexIsNotListedWhenAServerOfItsConfigurationRunsThisProgram(t *testing.T) {
	machine := aMachine(t, "codex")
	machine.CodexHome = filepath.Join(t.TempDir(), "codex")
	write(t, filepath.Join(machine.Home, ".codex", "config.toml"), "[mcp_servers.xp]\ncommand = \"xp\"\nargs = [\"mcp\"]\n")
	checkSteps(t, machine, missing("register xp in Codex", codexCommand))

	write(t, filepath.Join(machine.CodexHome, "config.toml"), "model = \"o9\"\n\n[mcp_servers.records]\ncommand = \"/usr/local/bin/xp\"\nargs = [\"mcp\"]\n")
	checkSteps(t, machine)
}

func TestAConfigurationOfCodexThatCannotBeReadMakesItsServerUnknown(t *testing.T) {
	machine := aMachine(t, "codex")
	file := filepath.Join(machine.Home, ".codex", "config.toml")
	write(t, file, "[mcp_servers.xp\n")

	steps := machine.Steps()

	if len(steps) != 1 || steps[0].State != handover.Unknown || steps[0].Command != codexCommand || !strings.HasPrefix(steps[0].Why, file+" cannot be read: ") {
		t.Errorf("the steps are %#v, want one unknown, saying why, with %q", steps, codexCommand)
	}
}

const miseLines = `[tool_alias]
xp = "github:br-arruda/xp-mcp-server"

[settings]
minimum_release_age_excludes = ["xp"]

[tools.xp]
version = "latest"
bin = "xp"`

func TestTheLinesOfMiseAreTheSameOnEverySystem(t *testing.T) {
	for _, onWindows := range []bool{false, true} {
		t.Cleanup(system.Pretend(onWindows))
		machine := aMachine(t)
		file := filepath.Join(machine.Repository, "mise.toml")
		write(t, file, "[tools]\ngo = \"1.27\"\n")
		// mise takes the xp.exe of the zip of Windows for the bin named xp, as spike 150 saw.
		checkSteps(t, machine, missing("declare xp in "+file+", joining the tables it already has", miseLines))
	}
}

func TestARepositoryWithNoFileOfMiseIsToldNothingOfIt(t *testing.T) {
	outside := aMachine(t)
	outside.Repository = ""
	checkSteps(t, outside)
	checkSteps(t, aMachine(t))
}

func TestAFileOfMiseWithoutXPIsToldTheLinesOfTheREADMEThatItDoesNotHave(t *testing.T) {
	machine := aMachine(t)
	file := filepath.Join(machine.Repository, "mise.toml")
	write(t, file, "[tools]\ngo = \"1.27\"\n")
	what := "declare xp in " + file + ", joining the tables it already has"
	checkSteps(t, machine, missing(what, miseLines))

	write(t, file, "[tool_alias]\nxp = \"github:br-arruda/xp-mcp-server\"\n\n[settings]\nminimum_release_age_excludes = [\"xp\"]\n")
	checkSteps(t, machine, missing(what, "[tools.xp]\nversion = \"latest\"\nbin = \"xp\""))
}

func TestXPDeclaredInAFileOfMiseByAnyNameIsNotListed(t *testing.T) {
	for _, content := range []string{
		"[tools]\nxp = \"latest\"\n",
		"[tools]\n\"github:br-arruda/xp-mcp-server\" = \"0.8.0\"\n",
		"[tool_alias]\nrecords = \"github:br-arruda/xp-mcp-server\"\n\n[tools.records]\nversion = \"latest\"\n",
	} {
		machine := aMachine(t)
		write(t, filepath.Join(machine.Repository, ".mise.toml"), content)

		checkSteps(t, machine)
	}
}

func TestAFileOfMiseThatCannotBeReadMakesXPUnknownThere(t *testing.T) {
	machine := aMachine(t)
	file := filepath.Join(machine.Repository, "mise.toml")
	write(t, file, "[tools\n")

	steps := machine.Steps()

	if len(steps) != 1 || steps[0].State != handover.Unknown || steps[0].Command != miseLines || !strings.HasPrefix(steps[0].Why, file+" cannot be read: ") {
		t.Errorf("the steps are %#v, want one unknown, saying why, with the lines of the README", steps)
	}
}

func TestTheRepositoryOfAFolderIsTheNearestThatHoldsGit(t *testing.T) {
	repository := t.TempDir()
	write(t, filepath.Join(repository, ".git"), "gitdir: /elsewhere/.git/worktrees/one\n")
	inside := filepath.Join(repository, "a", "b")
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}

	if got := handover.RepositoryOf(inside); got != repository {
		t.Errorf("the repository of %s is %q, want %s", inside, got, repository)
	}
	if got := handover.RepositoryOf(t.TempDir()); got != "" {
		t.Errorf("the repository of a folder outside any is %q, want none", got)
	}
}

func TestAPathOrANameThatTheShellWouldSplitIsQuotedInTheCommand(t *testing.T) {
	for _, on := range []struct {
		onWindows       bool
		command, quoted string
	}{
		{false, "/opt/with space/it's/xp-dev", `'/opt/with space/it'\''s/xp-dev'`},
		{false, "/opt/with space/$tools/xp-dev", `'/opt/with space/$tools/xp-dev'`},
		{true, `C:\Users\ana\with space\it's\xp-dev.exe`, `"C:\Users\ana\with space\it's\xp-dev.exe"`},
		{true, `C:\Users\ana\with space\$tools\xp-dev.exe`, `'C:\Users\ana\with space\$tools\xp-dev.exe'`},
	} {
		t.Cleanup(system.Pretend(on.onWindows))
		machine := aMachine(t, "claude", "codex")
		machine.Name, machine.Command = "xp-dev", on.command

		checkSteps(t, machine, missing("register xp-dev in Claude Code", "claude mcp add --scope user xp-dev -- "+on.quoted+" mcp"),
			missing("register xp-dev in Codex", "codex mcp add xp-dev -- "+on.quoted+" mcp"))
	}
}

func TestAnEditorInAFolderWithASpaceIsRunByTheLineOnWindowsToo(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	machine := aMachine(t, "claude")
	machine.Editor = []string{`C:\Program Files\Notepad++\notepad++.exe`, "-multiInst"}
	write(t, filepath.Join(machine.Repository, ".mcp.json"), `{"mcpServers": {"xp": {"command": "xp", "args": ["mcp"]}}}`)
	settings := filepath.Join(machine.Home, ".claude", "settings.json")
	write(t, settings, `{"disabledMcpjsonServers": ["xp"]}`)

	checkSteps(t, machine, handover.Step{What: "open " + settings + " and take the server xp of .mcp.json out of its disabledMcpjsonServers",
		State: handover.Disabled, Command: `& "C:\Program Files\Notepad++\notepad++.exe" -multiInst ` + shell.Word(settings)})
}

func TestAServerOfClaudeCodeThatIsTurnedOffIsToldHowToTurnItOn(t *testing.T) {
	ofThePerson := aMachine(t, "claude")
	write(t, filepath.Join(ofThePerson.Home, ".claude.json"), `{"mcpServers": {"records": {"command": "xp", "args": ["mcp"]}},
		"projects": {"`+keyOf(ofThePerson.Repository)+`": {"disabledMcpServers": ["records"]}}}`)
	checkSteps(t, ofThePerson, handover.Step{What: "turn on the server records of xp, turned off in this project, in the panel of Claude Code",
		State: handover.Disabled, Command: "/mcp"})

	ofTheProject := aMachine(t, "claude")
	write(t, filepath.Join(ofTheProject.Repository, ".mcp.json"), `{"mcpServers": {"xp": {"command": "xp", "args": ["mcp"]}}}`)
	write(t, filepath.Join(ofTheProject.Home, ".claude.json"), `{"projects": {"`+keyOf(ofTheProject.Repository)+`": {"disabledMcpjsonServers": ["xp"]}}}`)
	checkSteps(t, ofTheProject, handover.Step{What: "approve again the server xp of .mcp.json, which you refused, as Claude Code asks at its next start",
		State: handover.Disabled, Command: "claude mcp reset-project-choices"})
}

func TestAServerOfCodexThatIsTurnedOffIsToldTheLineThatTurnsItOn(t *testing.T) {
	machine := aMachine(t, "codex")
	file := filepath.Join(machine.Home, ".codex", "config.toml")
	write(t, file, "[mcp_servers.xp]\ncommand = \"xp\"\nargs = [\"mcp\"]\nenabled = false\n")

	checkSteps(t, machine, handover.Step{What: "turn on xp in Codex, in [mcp_servers.xp] of " + file + " in place of enabled = false",
		State: handover.Disabled, Command: "enabled = true"})
}

const serverOfCodex = "[mcp_servers.xp]\ncommand = \"xp\"\nargs = [\"mcp\"]\n"

// trusted is what the configuration of Codex of the person has of a repository that the person trusts.
func trusted(t *testing.T, repository string) string {
	t.Helper()
	// Codex writes the path with no link in it, and the temporary folder of macOS is under one.
	real, err := filepath.EvalSymlinks(repository)
	if err != nil {
		t.Fatal(err)
	}
	return trustedAsWritten(real)
}

func trustedAsWritten(repository string) string {
	return "\n[projects." + strconv.Quote(repository) + "]\ntrust_level = \"trusted\"\n"
}

// keyOf is the key of a project in .claude.json: Claude Code writes its path with forward slashes, and on Windows
// with its drive.
func keyOf(repository string) string { return filepath.ToSlash(repository) }

func TestTheConfigurationOfCodexOfAProjectThatThePersonTrustsIsReadOverTheirs(t *testing.T) {
	registered := aMachine(t, "codex")
	write(t, filepath.Join(registered.Home, ".codex", "config.toml"), trusted(t, registered.Repository))
	write(t, filepath.Join(registered.Repository, ".codex", "config.toml"), serverOfCodex)
	checkSteps(t, registered)

	turnedOff := aMachine(t, "codex")
	ofTheProject := filepath.Join(turnedOff.Repository, ".codex", "config.toml")
	write(t, filepath.Join(turnedOff.Home, ".codex", "config.toml"), serverOfCodex+trusted(t, turnedOff.Repository))
	write(t, ofTheProject, serverOfCodex+"enabled = false\n")
	checkSteps(t, turnedOff, handover.Step{What: "turn on xp in Codex, in [mcp_servers.xp] of " + ofTheProject + " in place of enabled = false",
		State: handover.Disabled, Command: "enabled = true"})

	onlyTurnedOff := aMachine(t, "codex")
	ofTheProject = filepath.Join(onlyTurnedOff.Repository, ".codex", "config.toml")
	write(t, filepath.Join(onlyTurnedOff.Home, ".codex", "config.toml"), serverOfCodex+trusted(t, onlyTurnedOff.Repository))
	write(t, ofTheProject, "[mcp_servers.xp]\nenabled = false\n")
	checkSteps(t, onlyTurnedOff, handover.Step{What: "turn on xp in Codex, in [mcp_servers.xp] of " + ofTheProject + " in place of enabled = false",
		State: handover.Disabled, Command: "enabled = true"})

	turnedOn := aMachine(t, "codex")
	ofThePerson := filepath.Join(turnedOn.Home, ".codex", "config.toml")
	write(t, ofThePerson, serverOfCodex+"enabled = false\n"+trusted(t, turnedOn.Repository))
	write(t, filepath.Join(turnedOn.Repository, ".codex", "config.toml"), "[mcp_servers.xp]\ncommand = \"/opt/bin/xp\"\n")
	checkSteps(t, turnedOn, handover.Step{What: "turn on xp in Codex, in [mcp_servers.xp] of " + ofThePerson + " in place of enabled = false",
		State: handover.Disabled, Command: "enabled = true"})
	write(t, filepath.Join(turnedOn.Repository, ".codex", "config.toml"), "[mcp_servers.xp]\nenabled = true\n")
	checkSteps(t, turnedOn)

	ofAnother := aMachine(t, "codex")
	write(t, filepath.Join(ofAnother.Home, ".codex", "config.toml"), serverOfCodex+trusted(t, ofAnother.Repository))
	write(t, filepath.Join(ofAnother.Repository, ".codex", "config.toml"), "[mcp_servers.xp]\ncommand = \"other\"\n")
	checkSteps(t, ofAnother, missing("register xp in Codex", codexCommand))
}

func TestTheConfigurationOfCodexOfAProjectThatThePersonDoesNotTrustIsNotRead(t *testing.T) {
	for _, trust := range []string{"", "\n[projects.\"REPOSITORY\"]\ntrust_level = \"untrusted\"\n", "\n[projects.\"/elsewhere\"]\ntrust_level = \"trusted\"\n"} {
		turnedOn := aMachine(t, "codex")
		trust = strings.ReplaceAll(trust, `"REPOSITORY"`, strconv.Quote(turnedOn.Repository))
		ofThePerson := filepath.Join(turnedOn.Home, ".codex", "config.toml")
		write(t, ofThePerson, serverOfCodex+"enabled = false\n"+trust)
		write(t, filepath.Join(turnedOn.Repository, ".codex", "config.toml"), "[mcp_servers.xp]\nenabled = true\n")
		checkSteps(t, turnedOn, handover.Step{What: "turn on xp in Codex, in [mcp_servers.xp] of " + ofThePerson + " in place of enabled = false",
			State: handover.Disabled, Command: "enabled = true"})

		registered := aMachine(t, "codex")
		write(t, filepath.Join(registered.Home, ".codex", "config.toml"), strings.ReplaceAll(trust, strconv.Quote(turnedOn.Repository), strconv.Quote(registered.Repository)))
		write(t, filepath.Join(registered.Repository, ".codex", "config.toml"), serverOfCodex)
		checkSteps(t, registered, missing("register xp in Codex", codexCommand))
	}
}

func linkTo(t *testing.T, folder string) string {
	t.Helper()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(folder, link); err != nil {
		t.Fatal(err)
	}
	return link
}

func TestTheTrustOfCodexIsOfThePathWithNoLinkAsCodexComparesIt(t *testing.T) {
	throughALink := aMachine(t, "codex")
	write(t, filepath.Join(throughALink.Home, ".codex", "config.toml"), trusted(t, throughALink.Repository))
	write(t, filepath.Join(throughALink.Repository, ".codex", "config.toml"), serverOfCodex)
	throughALink.Repository = linkTo(t, throughALink.Repository)
	checkSteps(t, throughALink)

	for name, keyFor := range map[string]func(repository string) string{
		"a link":              func(repository string) string { return linkTo(t, repository) },
		"a slash at the end":  func(repository string) string { return repository + "/" },
		"the folder above it": filepath.Dir,
	} {
		t.Run(name, func(t *testing.T) {
			machine := aMachine(t, "codex")
			write(t, filepath.Join(machine.Home, ".codex", "config.toml"), trustedAsWritten(keyFor(machine.Repository)))
			write(t, filepath.Join(machine.Repository, ".codex", "config.toml"), serverOfCodex)

			checkSteps(t, machine, missing("register xp in Codex", codexCommand))
		})
	}
}

func TestTheTrustOfCodexInTheMainCheckoutIsOfItsWorktreesTooUnlessTheyHaveTheirOwn(t *testing.T) {
	for name, made := range map[string]func(t *testing.T) (main, worktree string){
		"as git makes it": aWorktree,
		"with a relative path": func(t *testing.T) (main, worktree string) {
			main, worktree = aWorktree(t)
			write(t, filepath.Join(worktree, ".git"), "gitdir: "+filepath.ToSlash(relative(t, worktree, filepath.Join(main, ".git", "worktrees", "tree")))+"\n")
			return main, worktree
		},
		"of a bare repository inside the main folder": func(t *testing.T) (main, worktree string) {
			main = t.TempDir()
			gittest.Git(t, "", "clone", "--quiet", "--bare", gittest.NewCheckout(t, ""), filepath.Join(main, ".bare"))
			write(t, filepath.Join(main, ".git"), "gitdir: ./.bare\n")
			worktree = filepath.Join(main, "tree")
			gittest.Git(t, main, "worktree", "add", "--quiet", "-b", "tree", worktree)
			return main, worktree
		},
	} {
		t.Run(name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			machine := aMachine(t, "codex")
			main, worktree := made(t)
			machine.Repository = worktree
			ofThePerson := filepath.Join(machine.Home, ".codex", "config.toml")
			write(t, filepath.Join(worktree, ".codex", "config.toml"), serverOfCodex)

			write(t, ofThePerson, trusted(t, main))
			checkSteps(t, machine)

			write(t, ofThePerson, trusted(t, main)+strings.Replace(trusted(t, worktree), `"trusted"`, `"untrusted"`, 1))
			checkSteps(t, machine, missing("register xp in Codex", codexCommand))
		})
	}
}

func TestTheTrustOfCodexInTheMainCheckoutIsNotOfAWorktreeThatWasMovedByHand(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	machine := aMachine(t, "codex")
	main, worktree := aWorktree(t)
	machine.Repository = worktree + "-moved"
	if err := os.Rename(worktree, machine.Repository); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(machine.Home, ".codex", "config.toml"), trusted(t, main))
	write(t, filepath.Join(machine.Repository, ".codex", "config.toml"), serverOfCodex)

	checkSteps(t, machine, missing("register xp in Codex", codexCommand))
}

func aWorktree(t *testing.T) (main, worktree string) {
	t.Helper()
	main, worktree = gittest.NewCheckout(t, ""), filepath.Join(t.TempDir(), "tree")
	gittest.Git(t, main, "worktree", "add", "--quiet", worktree)
	return main, worktree
}

func relative(t *testing.T, from, to string) string {
	t.Helper()
	var ends [2]string
	for n, path := range []string{from, to} {
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			t.Fatal(err)
		}
		ends[n] = real
	}
	path, err := filepath.Rel(ends[0], ends[1])
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAConfigurationOfCodexOfTheProjectThatCannotBeReadMakesItsServerUnknown(t *testing.T) {
	machine := aMachine(t, "codex")
	file := filepath.Join(machine.Repository, ".codex", "config.toml")
	write(t, filepath.Join(machine.Home, ".codex", "config.toml"), serverOfCodex+trusted(t, machine.Repository))
	write(t, file, "[mcp_servers.xp\n")

	steps := machine.Steps()

	if len(steps) != 1 || steps[0].State != handover.Unknown || steps[0].Command != codexCommand || !strings.HasPrefix(steps[0].Why, file+" cannot be read: ") {
		t.Errorf("the steps are %#v, want one unknown, saying why, with %q", steps, codexCommand)
	}
}

func TestTheProjectOfClaudeCodeIsFoundThroughALinkAndWithASlashAtTheEnd(t *testing.T) {
	machine := aMachine(t, "claude")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(machine.Repository, link); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(machine.Home, ".claude.json"), `{"projects": {"`+keyOf(machine.Repository)+`/": {"mcpServers": {"xp": {"command": "xp", "args": ["mcp"]}}}}}`)
	machine.Repository = link

	checkSteps(t, machine)
}

func TestXPDeclaredInAnyFileOfMiseOfTheProjectIsNotListed(t *testing.T) {
	for _, file := range []string{"mise.local.toml", ".mise.local.toml", ".config/mise.toml", "mise/config.toml", ".mise/config.toml",
		".config/mise/config.toml", ".config/mise/conf.d/tools.toml"} {
		machine := aMachine(t)
		write(t, filepath.Join(machine.Repository, "mise.toml"), "[tools]\ngo = \"1.27\"\n")
		write(t, filepath.Join(machine.Repository, file), "[tools]\nxp = \"latest\"\n")

		checkSteps(t, machine)
	}
}

func TestATableOfAliasesOfVersionsIsReadAndIsNotXP(t *testing.T) {
	machine := aMachine(t)
	file := filepath.Join(machine.Repository, "mise.toml")
	write(t, file, "[alias.node]\nmine = \"20\"\n\n[tool_alias]\nnode = { version = \"20\" }\n\n[tools]\nnode = \"mine\"\n")

	checkSteps(t, machine, missing("declare xp in "+file+", joining the tables it already has", miseLines))
}

func TestAServerOfTheProjectRefusedInAFileOfSettingsIsToldToBeTakenOutOfEachThatRefusesIt(t *testing.T) {
	machine := aMachine(t, "claude")
	machine.Editor = []string{filepath.Join(machine.Home, "my editor", "code"), "--wait"}
	write(t, filepath.Join(machine.Repository, ".mcp.json"), `{"mcpServers": {"xp": {"command": "xp", "args": ["mcp"]}}}`)
	refused := `{"disabledMcpjsonServers": ["xp"]}`
	local, shared, user := filepath.Join(machine.Repository, ".claude", "settings.local.json"),
		filepath.Join(machine.Repository, ".claude", "settings.json"), filepath.Join(machine.Home, ".claude", "settings.json")
	write(t, local, refused)
	write(t, shared, refused)
	write(t, user, `{"disabledMcpjsonServers": ["other"]}`)

	takeOut := func(file string) handover.Step {
		return handover.Step{What: "open " + file + " and take the server xp of .mcp.json out of its disabledMcpjsonServers",
			State: handover.Disabled, Command: shell.Line(machine.Editor[0], "--wait", file)}
	}
	checkSteps(t, machine, takeOut(local), takeOut(shared))

	write(t, local, `{}`)
	write(t, shared, `{}`)
	write(t, user, refused)
	checkSteps(t, machine, takeOut(user))
}

func TestAFileOfSettingsThatCannotBeReadMakesTheServerOfTheProjectUnknown(t *testing.T) {
	for _, settings := range []string{"REPOSITORY/.claude/settings.local.json", "REPOSITORY/.claude/settings.json", "HOME/.claude/settings.json"} {
		machine := aMachine(t, "claude")
		write(t, filepath.Join(machine.Repository, ".mcp.json"), `{"mcpServers": {"xp": {"command": "xp", "args": ["mcp"]}}}`)
		file := filepath.FromSlash(strings.NewReplacer("REPOSITORY", machine.Repository, "HOME", machine.Home).Replace(settings))
		write(t, file, `{"disabledMcpjsonServers": [`)

		steps := machine.Steps()

		if len(steps) != 1 || steps[0].State != handover.Unknown || steps[0].Command != claudeCommand || !strings.HasPrefix(steps[0].Why, file+" cannot be read: ") {
			t.Errorf("with %s not read, the steps are %#v, want one unknown, saying why, with %q", settings, steps, claudeCommand)
		}

		write(t, file, `{"disabledMcpjsonServers": ["other"]}`)
		checkSteps(t, machine)
	}
}

func TestOfTwoKeysOfTheSameFolderTheOneWrittenAsTheRepositoryIsRead(t *testing.T) {
	machine := aMachine(t, "claude")
	write(t, filepath.Join(machine.Home, ".claude.json"), `{"mcpServers": {"xp": {"command": "xp", "args": ["mcp"]}}, "projects": {
		"`+keyOf(machine.Repository)+`": {"disabledMcpServers": ["xp"]}, "`+keyOf(machine.Repository)+`/": {}}}`)

	for range 20 {
		checkSteps(t, machine, handover.Step{What: "turn on the server xp of xp, turned off in this project, in the panel of Claude Code",
			State: handover.Disabled, Command: "/mcp"})
	}
}

func TestEachFileOfAProjectThatMiseReadsCanDeclareXP(t *testing.T) {
	for _, file := range []string{"mise.toml", "mise.local.toml", ".mise.toml", ".mise.local.toml",
		"mise/config.toml", "mise/config.local.toml", "mise/conf.d/one/mise.toml", "mise/conf.d/one.toml",
		".mise/config.toml", ".mise/config.local.toml", ".mise/conf.d/one/mise.toml", ".mise/conf.d/one.toml",
		".config/mise.toml", ".config/mise.local.toml", ".config/mise/mise.toml", ".config/mise/mise.local.toml",
		".config/mise/config.toml", ".config/mise/config.local.toml", ".config/mise/conf.d/one/mise.toml", ".config/mise/conf.d/one.toml",
		"mise/conf.d/one/mise.local.toml", ".mise/conf.d/one/mise.local.toml", ".config/mise/conf.d/one/mise.local.toml"} {
		machine := aMachine(t)
		write(t, filepath.Join(machine.Repository, file), "[tools]\ngo = \"1.27\"\n")
		if steps := machine.Steps(); len(steps) != 1 {
			t.Errorf("with only %s without xp, the steps are %#v, want to declare it", file, steps)
		}

		write(t, filepath.Join(machine.Repository, file), "[tools]\nxp = \"latest\"\n")
		checkSteps(t, machine)
	}
}

func TestXPInToolVersionsCountsWithTheAliasOfAnotherFile(t *testing.T) {
	machine := aMachine(t)
	write(t, filepath.Join(machine.Repository, "mise.toml"), "[tool_alias]\nrecords = \"github:br-arruda/xp-mcp-server\"\n")
	write(t, filepath.Join(machine.Repository, ".tool-versions"), "# tools\ngo 1.27\nrecords latest\n")
	checkSteps(t, machine)

	write(t, filepath.Join(machine.Repository, ".config", "mise.toml"), "[tools.records]\nversion = \"latest\"\n")
	write(t, filepath.Join(machine.Repository, ".tool-versions"), "go 1.27\n")
	checkSteps(t, machine)
}

func TestARepositoryWithOnlyToolVersionsIsToldNothingOfMise(t *testing.T) {
	machine := aMachine(t)
	write(t, filepath.Join(machine.Repository, ".tool-versions"), "go 1.27\n")
	checkSteps(t, machine)
}

func TestARepositoryWhosePathHasMarksOfAPatternFindsItsFilesOfMise(t *testing.T) {
	names := []string{"re[po]", `re\[po]`}
	if runtime.GOOS != "windows" {
		// Windows takes neither in a name.
		names = append(names, "re*po", "re?po")
	}
	for _, name := range names {
		machine := aMachine(t)
		machine.Repository = filepath.Join(machine.Repository, name)
		write(t, filepath.Join(machine.Repository, "mise.toml"), "[tools]\ngo = \"1.27\"\n")

		if steps := machine.Steps(); len(steps) != 1 {
			t.Errorf("in %s, the steps are %#v, want to declare xp", machine.Repository, steps)
		}
	}
}

func TestTheProjectOfClaudeCodeIsFoundByTheKeyThatClaudeCodeWritesForIt(t *testing.T) {
	machine := aMachine(t, "claude")
	keys := []string{keyOf(machine.Repository)}
	if runtime.GOOS == "windows" {
		// The drive and the folders in another case of their letters are the same on Windows.
		keys = append(keys, strings.ToLower(keyOf(machine.Repository)), strings.ToUpper(keyOf(machine.Repository)))
	}
	for _, key := range keys {
		write(t, filepath.Join(machine.Home, ".claude.json"), `{"projects": {`+strconv.Quote(key)+`: {"mcpServers": {"xp": {"command": "xp", "args": ["mcp"]}}}}}`)
		if steps := machine.Steps(); len(steps) != 0 {
			t.Errorf("with the project kept as %s, the steps are %#v, want none", key, steps)
		}
	}
}
