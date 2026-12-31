package main_test

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/program"
)

// pathOf answers where the PATH finds a program that the test needs. A machine with none fails the test: a test that
// was skipped would say nothing of what it proves.
func pathOf(t *testing.T, name string) string {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Fatalf("this test needs %s, and the PATH finds none: %v", name, err)
	}
	return path
}

func checkSeen(t *testing.T, seen string, status, wantStatus int, parts ...string) {
	t.Helper()
	seen = ansi.Strip(seen)
	for _, part := range parts {
		if !strings.Contains(seen, part) && !strings.Contains(seen, asAtATerminal(part)) {
			t.Errorf("what was seen is\n%s\nwant %q in it", seen, part)
		}
	}
	if status != wantStatus {
		t.Errorf("exit status %d, want %d; what was seen is\n%s", status, wantStatus, seen)
	}
}

func configOf(t *testing.T) string {
	t.Helper()
	return mustRead(t, filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "xp/config.toml"))
}

func TestTheFirstProjectOfAHostAsksAboutEachProgramAndKeepsTheAnswers(t *testing.T) {
	gittest.IsolateOnANewHost(t)
	git := pathOf(t, "git")
	checkout := gittest.NewCheckout(t, origin)
	mine := gittest.GitOfItsOwn(t, checkout)
	// After git, each of the others is confirmed where it was found: Windows has none of them, and names its git with .exe.
	answers, asked, kept := "./none\n./"+filepath.Base(mine)+"\n", []string{"git [" + git + "]: "}, ""
	for _, name := range program.Names() {
		if name != "git" && name != program.PreCommit {
			answers, asked, kept = answers+"\n", append(asked, name+" ["+pathOf(t, name)+"]: "), kept+name+" = "+strconv.Quote(pathOf(t, name))+"\n"
		}
	}
	notThere := "no such file or directory"
	if runtime.GOOS == "windows" {
		notThere = "executable file not found in %PATH%"
	}

	seen, status := atATerminal(t, checkout, answers, "create project feature-a")

	checkSeen(t, seen, status, 0, append(asked, filepath.Join(checkout, "none")+" cannot be git: "+notThere+"\n", saysCreated(t, checkout, "feature-a")+"\n")...)
	want := "[programs]\ngit = " + strconv.Quote(mine) + "\n" + kept + "declined = [" + strconv.Quote(git) + "]\n"
	if got := configOf(t); got != want || strings.Contains(seen, "sh [") {
		t.Errorf("the configuration is %q, want %q, and no question about sh in\n%s", got, want, seen)
	}
	seen, status = atATerminal(t, checkout, "", "create project feature-b")
	if want := saysCreated(t, checkout, "feature-b") + "\n"; !strings.HasSuffix(seen, want) || strings.Contains(seen, "[") || status != 0 {
		t.Errorf("the second project: %q with exit status %d, want no question", seen, status)
	}
}

func TestAQuestionThatIsNotAnsweredStopsTheCommand(t *testing.T) {
	gittest.IsolateOnANewHost(t)
	checkout := gittest.NewCheckout(t, origin)

	seen, status := atATerminal(t, checkout, "", "create project feature-a")

	checkSeen(t, seen, status, 1, "the question was not answered, so nothing was done")
	if _, err := os.Stat(os.Getenv("XDG_CONFIG_HOME")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the configuration: %v, want none", err)
	}
}

// wordsPasted are the words that the shell of this system gives xp for a line that xp printed to paste: a POSIX
// shell, or on Windows PowerShell, where a quote written twice inside single quotes is one.
func wordsPasted(t *testing.T, line string) []string {
	t.Helper()
	var words []string
	var word strings.Builder
	inWord := false
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case c == ' ':
			if inWord {
				words, inWord = append(words, word.String()), false
				word.Reset()
			}
			continue
		case c == '\'' || c == '"':
			for i++; ; i++ {
				if i == len(line) {
					t.Fatalf("%q has a quote that does not end", line)
				}
				if line[i] == c {
					if c != '\'' || runtime.GOOS != "windows" || i+1 == len(line) || line[i+1] != '\'' {
						break
					}
					i++
				}
				word.WriteByte(line[i])
			}
		case c == '\\' && runtime.GOOS != "windows" && i+1 < len(line):
			i++
			word.WriteByte(line[i])
		default:
			word.WriteByte(c)
		}
		inWord = true
	}
	if inWord {
		words = append(words, word.String())
	}
	return words
}

func TestTheWordsPastedAreTheOnesThatTheShellGivesXP(t *testing.T) {
	lines := map[string][]string{
		`edit settings --program git=/usr/bin/git --program 'sh=/my tools/it'\''s/sh'`: {"edit", "settings", "--program", "git=/usr/bin/git", "--program", "sh=/my tools/it's/sh"},
	}
	if runtime.GOOS == "windows" {
		lines = map[string][]string{
			`edit settings --program git=C:\git.exe --program "sh=C:\Program Files\sh.exe" --program 'ps=C:\$it''s\ps.exe'`: {"edit", "settings", "--program", `git=C:\git.exe`, "--program", `sh=C:\Program Files\sh.exe`, "--program", `ps=C:\$it's\ps.exe`},
		}
	}
	for line, want := range lines {
		if got := wordsPasted(t, line); !slices.Equal(got, want) {
			t.Errorf("wordsPasted(%q) = %q, want %q", line, got, want)
		}
	}
}

func TestWithoutATerminalTheFirstProjectWaitsForTheCommandThatConfirms(t *testing.T) {
	gittest.HereAndOnWindows(t, func(t *testing.T) {
		gittest.IsolateOnANewHost(t)
		checkout := gittest.NewCheckout(t, origin)
		git := pathOf(t, "git")
		if listed := mustRun(t, checkout, "list", "projects"); strings.Contains(listed, "git") {
			t.Errorf("xp list projects on a host with nothing confirmed printed %q", listed)
		}

		_, stderr, status := runXP(t, checkout, "create", "project", "feature-a")

		var found, flags []string
		for _, name := range program.Names() {
			if name != program.PreCommit {
				found, flags = append(found, name+" at "+pathOf(t, name)), append(flags, program.Flag(name, pathOf(t, name)))
			}
		}
		checkSeen(t, stderr, status, 1, "the PATH finds "+strings.Join(found, ", ")+";", "with the yes of the person, confirm them with: xp edit settings "+strings.Join(flags, " ")+";")
		_, command, _ := strings.Cut(stderr, "with: xp ")
		command, _, _ = strings.Cut(command, "; ")
		// It is of the host, so it needs no repository.
		if shown := mustRun(t, t.TempDir(), wordsPasted(t, command)...); !strings.Contains(unpadded(shown), "| git | yes | "+git+" |\n") {
			t.Errorf("xp %s printed %q, want git confirmed", command, shown)
		}
		if _, stderr, status := runXP(t, checkout, "create", "project", "feature-a"); status != 0 {
			t.Fatal(stderr)
		}
	})
}

func TestAnotherGitIsAskedAboutOnceAndOnlyByACommandThatWrites(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	mustRun(t, checkout, "create", "project", "feature-a")
	kept, folder := pathOf(t, "git"), t.TempDir()
	other := gittest.GitOfItsOwn(t, folder)
	t.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))
	notice := "the PATH finds git at " + other + ", and xp goes on with " + kept

	seen, status := atATerminal(t, checkout, "", "list projects")
	checkSeen(t, seen, status, 0, "feature-a", "xp: "+notice, program.Flag("git", other)+";", program.Flag("git", kept))
	stdout, stderr, status := runXP(t, checkout, "create", "iteration", "First")
	checkSeen(t, stdout+stderr, status, 0, "Iteration 1 created.", "xp: "+notice)
	var answered struct {
		ProgramNotices []string `json:"program_notices"`
	}
	stdout, stderr, _ = runXP(t, checkout, "show", "settings", "--output", "json")
	if err := json.Unmarshal([]byte(stdout), &answered); err != nil || len(answered.ProgramNotices) != 1 || stderr != "" {
		t.Errorf("as JSON: %v (%v) and %q, want the notice in its field", answered, err, stderr)
	}

	seen, status = atATerminal(t, checkout, "\n", "create iteration Second")

	checkSeen(t, seen, status, 0, "The PATH finds git at "+other+", and xp uses "+kept, "[y/N, or another path]", "Iteration 2 created.")
	if strings.Contains(seen, notice) {
		t.Errorf("what was seen is %q, want no notice after the answer", seen)
	}
	for _, args := range []string{"create iteration Third", "list projects"} {
		if seen, _ := atATerminal(t, checkout, "", args); strings.Contains(seen, other) {
			t.Errorf("xp %s after the answer: %q, want silence", args, seen)
		}
	}
	checkGit(t, checkout, kept)
}

func TestAGitOfAnEntryOfThePATHThatEndsInASeparatorIsDeclinedOnceAndForAll(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	mustRun(t, checkout, "create", "project", "feature-a")
	kept, folder := pathOf(t, "git"), t.TempDir()
	other := gittest.GitOfItsOwn(t, folder)
	t.Setenv("PATH", folder+string(filepath.Separator)+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, stderr, status := runXP(t, checkout, "list", "projects")
	checkSeen(t, stderr, status, 0, "the PATH finds git at "+other+", and xp goes on with "+kept)

	stdout, stderr, status := runXP(t, checkout, "edit", "settings", "--program", "git="+kept)

	if status != 0 || !strings.Contains(configOf(t), "declined = ["+strconv.Quote(other)+"]\n") {
		t.Fatalf("xp edit settings printed %q and %q with exit status %d, and the configuration is %q; want the other git declined at %s", stdout, stderr, status, configOf(t), other)
	}
	for _, args := range [][]string{{"list", "projects"}, {"create", "iteration", "First"}} {
		if _, stderr, status := runXP(t, checkout, args...); status != 0 || strings.Contains(stderr, other) {
			t.Errorf("xp %v after the other git was declined: exit status %d, %q; want no more of it", args, status, stderr)
		}
	}
	checkGit(t, checkout, kept)
}

func checkGit(t *testing.T, checkout, path string) {
	t.Helper()
	if shown := unpadded(mustRun(t, checkout, "show", "settings")); !strings.Contains(shown, "| git | yes | "+path+" |\n") {
		t.Errorf("xp show settings printed %q, want git at %s", shown, path)
	}
}

func TestYesUsesTheOtherGitAndNoKeepsTheConfirmedOneInAnyCase(t *testing.T) {
	for answer, usesTheOther := range map[string]bool{
		"y": true, "Y": true, "yes": true, " YES ": true, "n": false, "N": false, "no": false, " No ": false,
	} {
		t.Run(answer, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			checkout, folder := gittest.NewCheckout(t, origin), t.TempDir()
			mustRun(t, checkout, "create", "project", "feature-a")
			want, other := pathOf(t, "git"), gittest.GitOfItsOwn(t, folder)
			if usesTheOther {
				want = other
			}
			t.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))

			seen, status := atATerminal(t, checkout, answer+"\n", "create iteration First")

			checkSeen(t, seen, status, 0, "Iteration 1 created.")
			checkGit(t, checkout, want)
		})
	}
}

func TestAProjectThatIsRefusedAsksNothingAndKeepsNothing(t *testing.T) {
	gittest.IsolateOnANewHost(t)
	checkout := gittest.NewCheckout(t, origin)
	for _, test := range []struct{ folder, label, says string }{
		{checkout, "recover", "is a word of the command line"},
		{checkout, "a/b", "label"},
		{t.TempDir(), "feature-a", "not inside a git repository"},
		{gittest.NewCheckout(t, ""), "feature-a", "no remote named"},
	} {
		seen, status := atATerminal(t, test.folder, "\n\n\n", "create project "+test.label)

		checkSeen(t, seen, status, 1, test.says)
		if _, err := os.Stat(os.Getenv("XDG_CONFIG_HOME")); strings.Contains(seen, "Enter confirms") || !errors.Is(err, os.ErrNotExist) {
			t.Errorf("xp create project %s: %q, and the configuration: %v; want no question and none", test.label, seen, err)
		}
	}
}

func TestAGitThatIsGoneIsConfirmedAgainBeforeAnythingIsDone(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	// The git that the host confirmed is the one of the machine, which is not the test's to remove.
	ofItsOwn, folder := t.TempDir(), t.TempDir()
	gone, other := gittest.GitOfItsOwn(t, ofItsOwn), gittest.GitOfItsOwn(t, folder)
	t.Setenv("PATH", ofItsOwn+string(os.PathListSeparator)+os.Getenv("PATH"))
	checkout := gittest.NewCheckout(t, origin)
	mustRun(t, checkout, "edit", "settings", "--program", "git="+gone)
	mustRun(t, checkout, "create", "project", "feature-a")
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", folder)
	before := configOf(t)
	for _, args := range [][]string{{"list", "projects"}, {"create", "iteration", "First"}} {
		_, stderr, status := runXP(t, checkout, args...)
		checkSeen(t, stderr, status, 1, "git was confirmed at "+gone+", which is gone", "the PATH finds "+other, "with the yes of the person", program.Flag("git", other)+"\n")
	}
	t.Setenv("PATH", t.TempDir())
	_, stderr, status := runXP(t, checkout, "create", "iteration", "First")
	checkSeen(t, stderr, status, 1, "git was confirmed at "+gone, "finds no other")
	if configOf(t) != before {
		t.Errorf("the configuration is %q, want %q", configOf(t), before)
	}

	t.Setenv("PATH", folder)
	seen, status := atATerminal(t, checkout, "\n", "create iteration First")

	checkSeen(t, seen, status, 0, "git was confirmed at "+gone, "git ["+other+"]: ", "Iteration 1 created.")
	checkGit(t, checkout, other)
}

// throughAnEntry is what is told of a program that came from an entry of the PATH that is not a whole path.
func throughAnEntry(entry, folder string) string {
	return `through the entry "` + entry + `" of the PATH, which is not a whole path: here it means ` + folder + ", and in another folder it may find another program"
}

func beforeInThePATH(t *testing.T, entry string) {
	t.Helper()
	t.Setenv("PATH", entry+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestAGitOfAnEntryThatIsNotAWholePathIsConfirmedAtTheTerminalWithTheFolderThatTheEntryMeant(t *testing.T) {
	gittest.IsolateOnANewHost(t)
	checkout := gittest.NewCheckout(t, origin)
	bin := filepath.Join(checkout, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	mine := gittest.GitOfItsOwn(t, bin)
	beforeInThePATH(t, "bin")
	through := throughAnEntry("bin", bin)
	_, stderr, status := runXP(t, checkout, "list", "projects")
	checkSeen(t, stderr, status, 1, mine+" ("+through+")", program.Flag("git", mine))
	_, stderr, status = runXP(t, checkout, "create", "project", "feature-a")
	checkSeen(t, stderr, status, 1, "the PATH finds git at "+mine+" ("+through+")", program.Flag("git", mine))
	question := "git was found " + through + ".\ngit [" + mine + "]: "

	seen, status := atATerminal(t, checkout, "", "create iteration First")
	checkSeen(t, seen, status, 1, "Enter confirms the path that was found, or give another.\n"+question)
	seen, status = atATerminal(t, checkout, "\n\n\n", "create project feature-a")

	checkSeen(t, seen, status, 0, question, "created")
	if strings.Count(ansi.Strip(seen), "was found through") != 1 {
		t.Errorf("what was seen is\n%s\nwant nothing added about what came through a whole path", seen)
	}
	checkGit(t, checkout, mine)
	if seen, status := atATerminal(t, checkout, "", "create iteration First"); strings.Contains(seen, "PATH") || status != 0 {
		t.Errorf("once it is confirmed: %q with exit status %d, want no more of it", seen, status)
	}

	gone := filepath.Join(t.TempDir(), "git")
	mustWrite(t, configFile(), "[programs]\ngit = "+strconv.Quote(gone)+"\n")
	seen, status = atATerminal(t, checkout, "", "create iteration Second")
	checkSeen(t, seen, status, 1, "git was confirmed at "+gone, "or give another path.\n"+question)
}

func TestAnotherGitOfAnEntryThatIsNotAWholePathIsToldWithTheFolderThatTheEntryMeant(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	mustRun(t, checkout, "create", "project", "feature-a")
	other := gittest.GitOfItsOwn(t, checkout)
	beforeInThePATH(t, ".")
	where := other + " (" + throughAnEntry(".", checkout) + ")"
	var answered struct {
		ProgramNotices []string `json:"program_notices"`
	}
	stdout, _, _ := runXP(t, checkout, "show", "settings", "--output", "json")
	if err := json.Unmarshal([]byte(stdout), &answered); err != nil || len(answered.ProgramNotices) != 1 || !strings.Contains(answered.ProgramNotices[0], where) {
		t.Errorf("as JSON: %v (%v), want %q in the notice", answered, err, where)
	}

	seen, status := atATerminal(t, checkout, "n\n", "create iteration First")

	checkSeen(t, seen, status, 0, "The PATH finds git at "+where+", and xp uses ", "Iteration 1 created.")
}

func TestAShellThatAnOlderXPConfirmedIsNeitherAskedAboutNorShownNorUsedToOpenTheEditor(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	written := configOf(t) + "sh = \"/none/sh\"\n"
	mustWrite(t, configFile(), written)
	standInEditor(t)

	stdout, stderr, status := runXP(t, checkout, "edit", "1")
	checkSeen(t, stdout+stderr, status, 0, "Nothing changed in story 1")
	stdout, stderr, status = runXP(t, checkout, "show", "settings")
	if strings.Contains(stdout, "| sh |") || stderr != "" || status != 0 {
		t.Errorf("xp show settings: printed %q, error output %q, exit status %d; want no sh among the programs", stdout, stderr, status)
	}
	_, stderr, status = runXP(t, checkout, "edit", "settings", "--program", "git="+pathOf(t, "git"))
	if configOf(t) != written || stderr != "" || status != 0 {
		t.Errorf("after a confirmation the configuration is %q (error output %q, exit status %d), want it as it was, sh with it", configOf(t), stderr, status)
	}
}

func TestAWrongConfirmationChangesNothing(t *testing.T) {
	gittest.HereAndOnWindows(t, func(t *testing.T) {
		gittest.IsolateFromTheUser(t)
		checkout := gittest.NewCheckout(t, origin)
		before := configOf(t)
		for _, test := range []struct {
			args   []string
			says   string
			status int
		}{
			{[]string{"--program", "git"}, "use <name>=<path>", 2},
			{[]string{"--program", "git=/none/git"}, filepath.FromSlash("/none/git") + " cannot be git: ", 1},
			{[]string{"--program", "make=/bin/sh"}, "give one of " + strings.Join(program.Names(), ", "), 1},
			{[]string{"--program", "sh=/bin/sh"}, `xp does not use a program "sh"`, 1},
			{[]string{"--program", "git=/bin/sh", "--mode", "user", "language"}, "--program is of this host", 2},
		} {
			_, stderr, status := runXP(t, checkout, append([]string{"edit", "settings"}, test.args...)...)
			checkSeen(t, stderr, status, test.status, test.says)
		}
		if configOf(t) != before {
			t.Errorf("the configuration is %q, want %q", configOf(t), before)
		}
	})
}
