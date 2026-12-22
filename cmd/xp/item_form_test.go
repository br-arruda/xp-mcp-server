package main_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	xp "github.com/br-arruda/xp-mcp-server/cmd/xp"
	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// presses is a person who presses keys, given as a text with the name of the others between < and >. Nothing of it
// waits: each key comes after all that the one before it made happen.
type presses struct {
	t     *testing.T
	left  []tea.Msg
	model tea.Model
	done  bool
	// What happens elsewhere while the person reads the question about the creation.
	meanwhile func()
	// All that was seen, with the form as it was after each key.
	seen strings.Builder
}

var keyNames = map[string]tea.Key{
	"enter": {Code: tea.KeyEnter}, "tab": {Code: tea.KeyTab}, "back": {Code: tea.KeyTab, Mod: tea.ModShift}, "esc": {Code: tea.KeyEscape},
	"down": {Code: tea.KeyDown}, "right": {Code: tea.KeyRight}, "erase": {Code: tea.KeyBackspace},
	"ctrl+c": {Code: 'c', Mod: tea.ModCtrl}, "ctrl+d": {Code: 'd', Mod: tea.ModCtrl}, "ctrl+e": {Code: 'e', Mod: tea.ModCtrl}, "ctrl+u": {Code: 'u', Mod: tea.ModCtrl},
}

const pasted = "- Two\r\n- Three"

func answeredWith(t *testing.T, keys string) *presses {
	t.Helper()
	p := &presses{t: t}
	for _, one := range regexp.MustCompile(`(?s)<[a-z+]+>|.`).FindAllString(keys, -1) {
		if one == "<paste>" {
			p.left = append(p.left, tea.PasteMsg{Content: pasted})
			continue
		}
		pressed, isNamed := keyNames[strings.Trim(one, "<>")]
		if !isNamed {
			pressed = tea.Key{Text: one, Code: []rune(one)[0]}
		}
		p.left = append(p.left, tea.KeyPressMsg(pressed))
	}
	xp.AnswerForms(t, p.run, &p.seen)
	return p
}

func (p *presses) run(model tea.Model) error {
	if p.model != nil {
		p.t.Error("there is a second program, which the first may take a key from")
	}
	p.model, p.done = model, false
	p.follow(model.Init())
	p.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	p.look()
	for !p.done {
		if len(p.left) == 0 {
			p.t.Errorf("the form still waits after the last key; what was seen ends with\n%s", p.model.View().Content)
			return tea.ErrInterrupted
		}
		next := p.left[0]
		p.left = p.left[1:]
		p.send(next)
		p.look()
	}
	return nil
}

func (p *presses) look() {
	shown := ansi.Strip(p.model.View().Content)
	p.seen.WriteString(shown + "\n")
	if happens := p.meanwhile; happens != nil && strings.Contains(shown, "Create this") {
		p.meanwhile = nil
		happens()
	}
}

func (p *presses) send(msg tea.Msg) {
	if p.done {
		return
	}
	var cmd tea.Cmd
	p.model, cmd = p.model.Update(msg)
	p.follow(cmd)
}

func (p *presses) follow(cmd tea.Cmd) {
	// The cursor blinks by waiting.
	if cmd == nil || strings.Contains(runtime.FuncForPC(reflect.ValueOf(cmd).Pointer()).Name(), "/cursor.") {
		return
	}
	msg := cmd()
	if _, quits := msg.(tea.QuitMsg); quits {
		p.done = true
		return
	}
	// The type of a sequence has no name outside its package.
	if all := reflect.ValueOf(msg); all.Kind() == reflect.Slice && all.Type().Elem() == reflect.TypeFor[tea.Cmd]() {
		for n := range all.Len() {
			p.follow(all.Index(n).Interface().(tea.Cmd))
		}
		return
	}
	p.send(msg)
}

func (p *presses) end() string {
	seen := p.seen.String()
	return seen[max(0, len(seen)-3000):]
}

func (p *presses) checkSeen(parts ...string) {
	p.t.Helper()
	for _, part := range parts {
		if !strings.Contains(p.seen.String(), part) {
			p.t.Errorf("what was seen ends with\n%s\nwant %q in it", p.end(), part)
		}
	}
}

// projectToAskIn has the iterations 1 and 2, with the story 1 in the first and the spike 2, in progress, in the second.
func projectToAskIn(t *testing.T) (checkout string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout = gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "create", "iteration", "Second")
	mustRun(t, checkout, "create", "spike", "--iteration", "2", "--uncertainties", "Does it?", "--time-box", "1h", "Spike two")
	mustRun(t, checkout, "status", "2", "in_progress")
	return checkout
}

func readItem(t *testing.T, checkout, number string) core.Item {
	t.Helper()
	workspace, err := core.OpenWorkspace(checkout)
	if err != nil {
		t.Fatal(err)
	}
	item, err := workspace.ReadItem(core.ItemName{Number: number})
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func checkNothingCreated(t *testing.T, checkout string) {
	t.Helper()
	if got := mustRun(t, checkout, "list", "items"); strings.Contains(got, "\n3 ") {
		t.Errorf("xp list items printed\n%s\nwant no third item", got)
	}
	checkDrafts(t)
}

func TestWithNoParameterEachTypeAsksForWhatItNeedsAndThenForTheRest(t *testing.T) {
	for _, test := range []struct {
		itemType, keys, says string
		asks                 []string
		want                 core.Item
	}{
		{"story", "Sign in<enter>- By mail<enter>- By key<tab><enter>" + "<right><enter><right><right><enter>/one<enter>x<enter>Access<enter>Docs, cli,docs<enter>A talk<enter>" + "<enter>",
			"Story 3 created in iteration 2.\n", []string{"New story", "Title", "Acceptance criteria", "Iteration", "Priority", "Points", "Depends on", "Theme", "Tags", "Origin"},
			core.Item{Title: "Sign in", AcceptanceCriteria: "- [ ] By mail\n- [ ] By key", Iteration: 2, Priority: "low", Points: 2, DependsOn: []int{1}, Theme: "Access", Tags: []string{"docs", "cli"}, Origin: "A talk"}},
		{"spike", "Provider<enter>Is it fast?<tab>2h<enter><down><enter>" + "<enter><enter><enter><enter><enter>" + "<enter>",
			"Spike 3 created in iteration 1.\n", []string{"New spike", "Uncertainties", "Time box"},
			core.Item{Title: "Provider", Uncertainties: "Is it fast?", TimeBox: "2h", Iteration: 1}},
		{"bug", "It stops<enter>It says no.<tab><enter>" + "<enter><enter>It goes on<tab><enter><enter><enter>" + "<enter>",
			"Bug 3 created in iteration 2.\n", []string{"New bug", "Evidence", "secrets taken out"},
			core.Item{Title: "It stops", Evidence: "It says no.", AcceptanceCriteria: "- [ ] It goes on", Iteration: 2}},
	} {
		t.Run(test.itemType, func(t *testing.T) {
			checkout := projectToAskIn(t)
			person := answeredWith(t, test.keys)

			stdout, stderr, status := runXP(t, checkout, "create", test.itemType)

			if stdout != test.says || stderr != "" || status != 0 {
				t.Fatalf("xp create %s: printed %q, error output %q, exit status %d; want %q; what was seen ends with\n%s", test.itemType, stdout, stderr, status, test.says, person.end())
			}
			person.checkSeen(append(test.asks, "Create this "+test.itemType+"?")...)
			got := readItem(t, checkout, "3")
			got = core.Item{Title: got.Title, AcceptanceCriteria: got.AcceptanceCriteria, Evidence: got.Evidence, Uncertainties: got.Uncertainties, TimeBox: got.TimeBox,
				Iteration: got.Iteration, Priority: got.Priority, Points: got.Points, DependsOn: got.DependsOn, Theme: got.Theme, Tags: got.Tags, Origin: got.Origin}
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("created\n%+v\nwant\n%+v", got, test.want)
			}
		})
	}
}

func TestWhatWasGivenIsFilledInAndCanBeChangedAlsoAfterTheItemIsShown(t *testing.T) {
	checkout := projectToAskIn(t)
	person := answeredWith(t, " now<enter><tab><enter>"+"<enter><enter><enter><enter><enter><enter>"+"<down><enter>"+
		"<ctrl+u>Other<enter><tab><enter>"+"<enter><enter><enter><enter><enter><enter>"+"<enter>")

	stdout, stderr, status := runXP(t, checkout, "create", "story", "--interactive", "--iteration", "it01", "--acceptance-criteria", "One", "--acceptance-criteria", "Two",
		"--points", "5", "--priority", "high", "--depends-on", "S001,9", "--theme", "Access", "--tags", "Docs", "--origin", "A talk", "Sign in")

	if stdout != "Story 3 created in iteration 1.\n" || stderr != "" || status != 0 {
		t.Fatalf("printed %q, error output %q, exit status %d; what was seen ends with\n%s", stdout, stderr, status, person.end())
	}
	person.checkSeen("# Story: Sign in now\n\n- **Iteration:** 1\n- **Status:** pending\n- **Priority:** high\n- **Depends on:** 9, 1\n- **Points:** 5\n- **Theme:** Access\n- **Tags:** docs\n- **Origin:** A talk\n\n"+
		"## Acceptance criteria\n\n- [ ] One\n- [ ] Two\n", "9: not in the records yet", "Story: Other\n")
	if got := readItem(t, checkout, "3"); got.Title != "Other" || got.Points != 5 || !reflect.DeepEqual(got.DependsOn, []int{9, 1}) || got.AcceptanceCriteria != "- [ ] One\n- [ ] Two" {
		t.Errorf("created %+v", got)
	}
}

func TestSomethingMissingIsAskedForOnlyWithTheFlagWhichTheRefusalNames(t *testing.T) {
	checkout := projectToAskIn(t)
	for _, run := range []struct {
		args   []string
		says   string
		status int
	}{
		{[]string{"story", "--iteration", "1"}, "xp create: needs <title>; with --interactive, xp asks for what is missing\n", 2},
		{[]string{"story", "--iteration", "1", "Sign in"}, `xp create: the story is missing the field "acceptance_criteria"; with --interactive, xp asks for what is missing` + "\n", 1},
		{[]string{"bug", "--evidence", "No", "It stops"}, `xp create: the bug is missing the field "iteration"; with --interactive, xp asks for what is missing` + "\n", 1},
		{[]string{"story", "--points", "4", "--iteration", "1", "--acceptance-criteria", "a", "Sign in"}, `xp create: the field "points" is "4"; write 1, 2, 3, 5, 8, 13 or 21` + "\n", 1},
	} {
		answeredWith(t, "")
		stdout, stderr, status := runXP(t, checkout, append([]string{"create"}, run.args...)...)
		if stdout != "" || !strings.HasPrefix(stderr, run.says) || status != run.status {
			t.Errorf("xp create %v: printed %q, error output %q, exit status %d; want nothing, %q and %d", run.args, stdout, stderr, status, run.says, run.status)
		}
	}
	checkNothingCreated(t, checkout)
}

func TestAnInvalidAnswerSaysWhyAndAsksAgainWithTheOthersKept(t *testing.T) {
	checkout := projectToAskIn(t)
	person := answeredWith(t, "<enter>Sign in<enter><tab>## Two<tab>"+strings.Repeat("<erase>", 6)+"It works<tab><enter>"+"<enter><enter><enter><enter><enter><enter>"+"<enter>")

	stdout, _, status := runXP(t, checkout, "create", "story", "--interactive", "--points", "4", "--priority", "urgent", "--iteration", "7", "--depends-on", "x")

	if stdout != "Story 3 created in iteration 2.\n" || status != 0 {
		t.Fatalf("printed %q, exit status %d; what was seen ends with\n%s", stdout, status, person.end())
	}
	person.checkSeen(`the story is missing the field "title"`, `the story is missing the field "acceptance_criteria"`, "cannot be written",
		`the field "points" is "4"`, `the field "priority" is "urgent"`, "iteration 7 does not exist", `"x" is not the number of a story`)
	if got := readItem(t, checkout, "3"); got.Title != "Sign in" || got.AcceptanceCriteria != "- [ ] It works" || got.Points != 0 || got.Priority != "" || got.DependsOn != nil {
		t.Errorf("created %+v", got)
	}
}

func TestGivingUpWritesNothingAndHasAStatusOfItsOwn(t *testing.T) {
	checkout := projectToAskIn(t)
	toTheEnd := "Sign in<enter>One<tab><enter><enter><enter><enter><enter><enter><enter>"
	for _, test := range []struct {
		keys string
		asks bool
	}{
		{"<ctrl+c>", false}, {"<esc>", false}, {"<ctrl+d>", false}, {"S<erase><esc>", false}, {toTheEnd + "<down><down><enter>", false},
		{"Sign<ctrl+c><ctrl+c>", true}, {"Sign<ctrl+d><ctrl+d>", true}, {"Sign in<enter>One<esc><down><enter>", true}, {"Sign in<enter>One<tab><ctrl+d><ctrl+c>", true},
		{toTheEnd + "<esc><down><enter>", true}, {toTheEnd + "<down><enter><ctrl+c><ctrl+c>", true},
	} {
		person := answeredWith(t, test.keys)

		stdout, stderr, status := runXP(t, checkout, "create", "story")

		if stdout != "" || stderr != "xp create: given up; nothing was created\n" || status != 130 || len(person.left) > 0 {
			t.Errorf("giving up with %s: printed %q, error output %q, exit status %d, and %d keys left", test.keys, stdout, stderr, status, len(person.left))
		}
		if strings.Contains(person.seen.String(), "Give up? What you wrote is lost") != test.asks {
			t.Errorf("giving up with %s: asked is not %t; what was seen ends with\n%s", test.keys, test.asks, person.end())
		}
	}
	for _, given := range [][]string{nil, {"--iteration", "1", "--depends-on", "1", "--priority", "normal", "--acceptance-criteria", "- a\tb"}} {
		args := slices.Concat([]string{"create", "story", "--interactive"}, given, []string{"Sign\tin"})
		person := answeredWith(t, "<esc>")
		if _, _, status := runXP(t, checkout, args...); status != 130 || len(person.left) > 0 {
			t.Errorf("giving up what was only given, %v: exit status %d; what was seen ends with\n%s", given, status, person.end())
		}
	}
	checkNothingCreated(t, checkout)
}

func TestWhoDoesNotGiveUpAfterAllGoesOnWithWhatWasWritten(t *testing.T) {
	checkout := projectToAskIn(t)
	person := answeredWith(t, "Sign<esc><enter> i<ctrl+c><esc>n<enter>One<tab><enter>"+"<enter><enter><enter><enter><enter><enter>"+"<esc><enter><enter>")

	stdout, _, status := runXP(t, checkout, "create", "story")

	if stdout != "Story 3 created in iteration 2.\n" || status != 0 {
		t.Fatalf("printed %q, exit status %d; what was seen ends with\n%s", stdout, status, person.end())
	}
	if got := readItem(t, checkout, "3"); got.Title != "Sign in" {
		t.Errorf("created %+v", got)
	}
}

func TestARefusalAtTheCreationGoesBackToTheFormWithEverythingFilledIn(t *testing.T) {
	const theRest = "<enter><enter><enter><enter><enter><enter>"
	for _, test := range []struct{ name, keys, says, want string }{
		{"iteration closed", "Sign in<enter>One<tab><down><down><enter>" + theRest + "<enter>" + "<enter><tab><enter>" + theRest + "<enter>",
			"iteration 3 is closed", "Story 3 created in iteration 2.\n"},
		{"records that cannot be written", "Sign in<enter>One<tab><enter>" + theRest + "<enter>" + "<enter><tab><enter>" + theRest + "<enter>",
			"no space left", "Story 3 created in iteration 2.\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			checkout := projectToAskIn(t)
			mustRun(t, checkout, "create", "iteration", "Third")
			person := answeredWith(t, test.keys)
			person.meanwhile = func() {
				if test.name == "iteration closed" {
					if _, stderr, status := runBuiltXP(t, checkout, "close", "iteration", "3"); status != 0 {
						t.Fatal(stderr)
					}
					return
				}
				var failed atomic.Bool
				gittest.BeforeGit(t, "commit", func(call *standin.Call) standin.Then {
					if failed.Swap(true) {
						return standin.GoOn
					}
					return standin.Fail("no space left\n", 1)(call)
				})
			}

			stdout, _, status := runXP(t, checkout, "create", "story")

			person.checkSeen(test.says)
			if _, back, _ := strings.Cut(person.seen.String(), "Not created: "); strings.Count(strings.Split(back, "Title")[0], test.says) != 1 {
				t.Errorf("the refusal is not said once:\n%s", strings.Split(back, "Title")[0])
			}
			if stdout != test.want || status != 0 {
				t.Fatalf("printed %q, exit status %d; what was seen ends with\n%s", stdout, status, person.end())
			}
			if got := readItem(t, checkout, "3"); got.Title != "Sign in" || got.AcceptanceCriteria != "- [ ] One" {
				t.Errorf("created %+v", got)
			}
		})
	}
}

func TestALongTextGoesOnAndALineEndOfAnotherSystemIsOne(t *testing.T) {
	checkout := projectToAskIn(t)
	standInEditor(t, writes(t, "", "- Zero\r\n- One\r\n"))
	lines := strings.Repeat("<enter>- x", 120)
	person := answeredWith(t, "Sign in<enter><ctrl+e><enter><paste>"+lines+"<tab><enter>"+"<enter><enter><enter><enter><enter><enter>"+"<enter>")

	_, _, status := runXP(t, checkout, "create", "story")

	want := "- [ ] Zero\n- [ ] One\n- [ ] Two\n- [ ] Three" + strings.Repeat("\n- [ ] x", 120)
	if got := readItem(t, checkout, "3").AcceptanceCriteria; status != 0 || got != want {
		t.Errorf("exit status %d, with the criteria\n%q\nwant\n%q; what was seen ends with\n%s", status, got, want, person.end())
	}
}

func TestAnItemThatIsOnlyConfirmedIsTheOneThatTheFlagsCreate(t *testing.T) {
	checkout := projectToAskIn(t)
	const text = "- One:\n\n  ```\n  \tgo\n  ```\n"
	for _, given := range [][]string{{}, {"--priority", "normal"}} {
		args := append([]string{"create", "bug", "--iteration", "1", "--evidence", text, "--acceptance-criteria", text}, given...)
		answeredWith(t, "<enter><tab><enter>"+"<enter><enter><tab><enter><enter><enter>"+"<enter>")
		mustRun(t, checkout, append(args, "It\tstops")...)
		mustRun(t, checkout, append(args, "--interactive", "It\tstops")...)
	}
	dates := regexp.MustCompile(`(?m)^(cre|upd)ated_at: .*$`)
	written := func(number string) string {
		return dates.ReplaceAllString(mustRead(t, recordPath("feature-a/it01/B00"+number+".md")), "")
	}
	for plain, asked := range map[string]string{"3": "4", "5": "6"} {
		if written(plain) != written(asked) {
			t.Errorf("by the flags\n%s\nand by the form\n%s", written(plain), written(asked))
		}
	}
}

func TestEscLeavesTheFilterAndOneThatFindsNothingBreaksNothing(t *testing.T) {
	checkout := projectToAskIn(t)
	person := answeredWith(t, "Sign in<enter>One<tab><enter>"+"<enter><enter>/zzz<down><erase><erase><erase><esc>x<enter><enter><enter><enter>"+"<enter>")

	stdout, _, status := runXP(t, checkout, "create", "story")

	if got := readItem(t, checkout, "3"); stdout != "Story 3 created in iteration 2.\n" || status != 0 || !reflect.DeepEqual(got.DependsOn, []int{2}) {
		t.Errorf("printed %q, exit status %d, created %+v; what was seen ends with\n%s", stdout, status, got, person.end())
	}
}

func TestATitleOfTheRecordsIsShownAndNotObeyed(t *testing.T) {
	checkout := projectToAskIn(t)
	for _, file := range []string{"feature-a/it01/iteration.md", "feature-a/it01/S001.md"} {
		path := recordPath(file)
		mustWrite(t, path, regexp.MustCompile(`title: .*`).ReplaceAllString(mustRead(t, path), `title: "bad \e[31m\n title"`))
	}
	person := answeredWith(t, "Sign in<enter>One<tab><enter><ctrl+c><ctrl+c>")

	runXP(t, checkout, "create", "story")

	if strings.Contains(person.model.View().Content, "\x1b[31m\n") {
		t.Error("the title was obeyed")
	}
	person.checkSeen("1: bad ␛[31m␊ title")
}

func TestWhereThereIsNobodyNothingIsAskedAlsoWithTheFlag(t *testing.T) {
	checkout := projectToAskIn(t)
	for _, run := range []struct {
		args []string
		says string
	}{
		{[]string{"story"}, "xp create: needs <title>\n"},
		{[]string{"story", "--interactive"}, "xp create: --interactive asks at a terminal, and there is none here; leave it out, and give what is missing: <title>, --acceptance-criteria, --iteration\n"},
		{[]string{"spike", "--interactive", "--iteration", "1", "Provider"}, "there is none here; leave it out, and give what is missing: --uncertainties, --time-box\n"},
		{[]string{"bug", "--interactive", "--iteration", "1", "--evidence", "No", "It stops"}, "there is none here; leave it out, since nothing is missing\n"},
	} {
		stdout, stderr, status := runBuiltXP(t, checkout, append([]string{"create"}, run.args...)...)
		if stdout != "" || !strings.Contains(stderr, run.says) || status != 2 {
			t.Errorf("xp create %v: printed %q, error output %q, exit status %d; want nothing, %q and 2", run.args, stdout, stderr, status, run.says)
		}
	}
	if seen, status := atATerminal(t, checkout, "", "create story < /dev/null"); status != 2 || !strings.Contains(seen, "needs <title>\n") {
		t.Errorf("with the input of a program: %q, exit status %d", seen, status)
	}
	for _, kind := range []string{"dumb", ""} {
		t.Setenv("TERM", kind)
		seen, status := atATerminal(t, checkout, "", "create story --interactive")
		if want := `--interactive cannot draw at a terminal with TERM="` + kind + `"; leave it out, and give`; status != 2 || !strings.Contains(seen, want) {
			t.Errorf("with TERM=%q: %q, exit status %d; want %q and 2", kind, seen, status, want)
		}
	}
	checkNothingCreated(t, checkout)
}

func TestWithNoOpenIterationNothingIsAsked(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	mustRun(t, checkout, "create", "project", "feature-a")
	answeredWith(t, "")

	_, stderr, status := runXP(t, checkout, "create", "story")

	if want := `xp create: there is no open iteration in project "feature-a"; create one first, with xp create iteration <title>` + "\n"; stderr != want || status != 1 {
		t.Errorf("error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
}

// atTheScreen is a person who writes each answer only when the text that comes before it is written on the screen,
// where only what changes is, so an answer waits for one word that was not there.
type atTheScreen struct {
	t       *testing.T
	answers [][2]string
	screen  bytes.Buffer
	keys    io.WriteCloser
}

func (a *atTheScreen) Write(printed []byte) (int, error) {
	a.screen.Write(printed)
	for len(a.answers) > 0 && strings.Contains(ansi.Strip(a.screen.String()), a.answers[0][0]) {
		a.screen.Reset()
		if _, err := io.WriteString(a.keys, a.answers[0][1]); err != nil {
			return 0, err
		}
		a.answers = a.answers[1:]
	}
	return len(printed), nil
}

// atAScreen runs the built xp at a terminal of 80 columns.
func atAScreen(t *testing.T, checkout, args string, answers ...[2]string) (status int) {
	t.Helper()
	script, err := exec.LookPath("script")
	if err != nil || exec.Command(script, "--version").Run() != nil {
		t.Skip("there is no script of util-linux to give a terminal")
	}
	t.Setenv("TERM", "xterm-256color")
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, script, "--quiet", "--return", "--command", "stty cols 80 rows 24; "+binary+" "+args, os.DevNull)
	cmd.Dir = checkout
	keys, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	person := &atTheScreen{t: t, answers: answers, keys: keys}
	cmd.Stdout, cmd.Stderr = person, person
	if err := cmd.Run(); ctx.Err() != nil || len(person.answers) > 0 {
		t.Fatalf("%v, with %q not answered; the screen has\n%s", err, person.answers, ansi.Strip(person.screen.String()))
	}
	return cmd.ProcessState.ExitCode()
}

func TestATextIsWrittenInTheEditorOfThePersonWithItsArguments(t *testing.T) {
	checkout := projectToAskIn(t)
	standInEditor(t, func(call *standin.Call) int {
		if len(call.Args) != 2 || call.Args[0] != "--wait" {
			return 1
		}
		return writes(t, "", "- One\n- Two, with\ta tab\n")(call)
	})
	t.Setenv("EDITOR", os.Getenv("EDITOR")+" --wait")
	person := answeredWith(t, "Sign in<enter>Zero<ctrl+e><tab><enter>"+"<enter><enter><enter><enter><enter><enter>"+"<enter>")

	stdout, _, status := runXP(t, checkout, "create", "story")

	if stdout != "Story 3 created in iteration 2.\n" || status != 0 {
		t.Fatalf("printed %q, exit status %d; what was seen ends with\n%s", stdout, status, person.end())
	}
	if got := readItem(t, checkout, "3"); got.AcceptanceCriteria != "- [ ] One\n- [ ] Two, with\ta tab" {
		t.Errorf("the criteria are %q", got.AcceptanceCriteria)
	}
	checkDrafts(t)
}

func TestAnEditorThatFailsIsToldInTheFormWhichKeepsTheText(t *testing.T) {
	checkout := projectToAskIn(t)
	standInEditor(t, endsWith(3))
	person := answeredWith(t, "Sign in<enter>One<ctrl+e><tab><enter>"+"<enter><enter><enter><enter><enter><enter>"+"<enter>")

	stdout, _, _ := runXP(t, checkout, "create", "story")

	// The path is on a line of its own when a long one has no - to break at, as on Windows.
	person.checkSeen("the editor failed: exit status 3", "your text is kept in")
	if got := readItem(t, checkout, "3"); stdout != "Story 3 created in iteration 2.\n" || got.AcceptanceCriteria != "- [ ] One" {
		t.Errorf("printed %q, and the criteria are %q", stdout, got.AcceptanceCriteria)
	}
}

func TestAnEditorThatTakesTheFileAwayLeavesTheTextInTheForm(t *testing.T) {
	checkout := projectToAskIn(t)
	standInEditor(t, removes(t, ""))
	person := answeredWith(t, "Sign in<enter>One<ctrl+e><tab><enter>"+"<enter><enter><enter><enter><enter><enter>"+"<enter>")

	runXP(t, checkout, "create", "story")

	person.checkSeen("the file was gone when the editor closed; the text here is the one from before")
	if strings.Contains(person.seen.String(), "kept in") {
		t.Errorf("it says where the text is kept, and no file is there:\n%s", person.end())
	}
	if got := readItem(t, checkout, "3"); got.AcceptanceCriteria != "- [ ] One" {
		t.Errorf("the criteria are %q", got.AcceptanceCriteria)
	}
	checkDrafts(t)
}

func TestAtATerminalTheFormIsShownLeavesItsPlaceToTheEditorAndComesBack(t *testing.T) {
	checkout := projectToAskIn(t)
	standInEditor(t, func(call *standin.Call) int {
		if !call.AtATerminal {
			return 1
		}
		return writes(t, "", "Written\n")(call)
	})

	status := atAScreen(t, checkout, "create story", [2]string{"enter next", "Sign in\r"}, [2]string{"ctrl+e your editor", "\x05"},
		[2]string{"Written", "\x03"}, [2]string{"What you wrote is lost", "\x03"})

	if status != 130 {
		t.Errorf("exit status %d, want the one of who gives up", status)
	}
	checkNothingCreated(t, checkout)
}

func TestWithNoEditorTheKeyIsNotOfferedAndTheFormGoesOn(t *testing.T) {
	checkout := projectToAskIn(t)
	t.Setenv("EDITOR", "")
	person := answeredWith(t, "Sign in<enter>One<ctrl+e><tab><enter>"+"<enter><enter><enter><enter><enter><enter>"+"<enter>")

	stdout, _, _ := runXP(t, checkout, "create", "story")

	if stdout != "Story 3 created in iteration 2.\n" || strings.Contains(person.seen.String(), "ctrl+e") {
		t.Errorf("printed %q; what was seen ends with\n%s", stdout, person.end())
	}
}
