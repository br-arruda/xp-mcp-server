package main_test

import (
	"os"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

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
	// All that was seen, with the form as it was after each key, and each of these forms.
	seen  strings.Builder
	forms []string
	size  tea.WindowSizeMsg
}

var keyNames = map[string]tea.Key{
	"enter": {Code: tea.KeyEnter}, "tab": {Code: tea.KeyTab}, "back": {Code: tea.KeyTab, Mod: tea.ModShift}, "esc": {Code: tea.KeyEscape},
	"down": {Code: tea.KeyDown}, "up": {Code: tea.KeyUp}, "right": {Code: tea.KeyRight}, "erase": {Code: tea.KeyBackspace},
	"ctrl+c": {Code: 'c', Mod: tea.ModCtrl}, "ctrl+d": {Code: 'd', Mod: tea.ModCtrl}, "ctrl+e": {Code: 'e', Mod: tea.ModCtrl}, "ctrl+u": {Code: 'u', Mod: tea.ModCtrl},
}

const pasted = "- Two\r\n- Three"

func answeredWith(t *testing.T, keys string) *presses {
	t.Helper()
	p := &presses{t: t, size: tea.WindowSizeMsg{Width: 80, Height: 24}}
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
	p.send(p.size)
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
	p.seen.WriteString(regexp.MustCompile(`(?m) +$`).ReplaceAllString(shown, "") + "\n")
	p.forms = append(p.forms, shown)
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

// before answers the form as it was right before a text was first seen, with no spaces at the end of its lines.
func (p *presses) before(text string) string {
	p.t.Helper()
	at := slices.IndexFunc(p.forms, func(shown string) bool { return strings.Contains(shown, text) })
	if at < 1 {
		p.t.Fatalf("%q was not seen after another form; what was seen ends with\n%s", text, p.end())
	}
	return regexp.MustCompile(`(?m) +$`).ReplaceAllString(p.forms[at-1], "")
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
	workspace, err := core.OpenWorkspace(checkout, "")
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
		{"story", "Sign in<enter><enter>- By mail<enter>- By key<tab>" + "<right><enter><right><right><enter>one<enter><enter>Docs, cli,docs<enter><enter>A talk<enter>" + "<enter>",
			"Story 3 created in iteration 2.\n", []string{"New story", "Title", "Iteration", "Acceptance criteria", "Priority", "Points", "Depends on", "Tags", "Origin"},
			core.Item{Title: "Sign in", AcceptanceCriteria: "- [ ] By mail\n- [ ] By key", Iteration: 2, Priority: "low", Points: 2, DependsOn: []int{1}, Tags: []string{"docs", "cli"}, Origin: "A talk"}},
		{"spike", "Provider<enter><down><enter>Is it fast?<tab>2h<enter>" + "<enter><enter><enter><enter>" + "<enter>",
			"Spike 3 created in iteration 1.\n", []string{"New spike", "Uncertainties", "Time box"},
			core.Item{Title: "Provider", Uncertainties: "Is it fast?", TimeBox: "2h", Iteration: 1}},
		{"bug", "It stops<enter><enter>It says no.<tab>" + "<enter><enter>It goes on<tab><enter><enter>" + "<enter>",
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
				Iteration: got.Iteration, Priority: got.Priority, Points: got.Points, DependsOn: got.DependsOn, Tags: got.Tags, Origin: got.Origin}
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("created\n%+v\nwant\n%+v", got, test.want)
			}
		})
	}
}

func TestWhatWasGivenIsFilledInAndCanBeChangedAlsoAfterTheItemIsShown(t *testing.T) {
	checkout := projectToAskIn(t)
	person := answeredWith(t, " now<enter><enter><tab>"+"<enter><enter><enter><enter><enter>"+"<down><enter>"+
		"<ctrl+u>Other<enter><enter><tab>"+"<enter><enter><enter><enter><enter>"+"<enter>")

	stdout, stderr, status := runXP(t, checkout, "create", "story", "--interactive", "--iteration", "it01", "--acceptance-criteria", "One", "--acceptance-criteria", "Two",
		"--points", "5", "--priority", "high", "--depends-on", "S001,9", "--tags", "Docs", "--origin", "A talk", "Sign in")

	if stdout != "Story 3 created in iteration 1.\n" || stderr != "" || status != 0 {
		t.Fatalf("printed %q, error output %q, exit status %d; what was seen ends with\n%s", stdout, stderr, status, person.end())
	}
	person.checkSeen("# Story: Sign in now\n\n- **Iteration:** 1\n- **Status:** pending\n- **Priority:** high\n- **Depends on:** 1, 9\n- **Points:** 5\n- **Tags:** docs\n- **Origin:** A talk\n\n"+
		"## Acceptance criteria\n\n- [ ] One\n- [ ] Two\n", "9: not in the records yet", "Story: Other\n")
	if got := readItem(t, checkout, "3"); got.Title != "Other" || got.Points != 5 || !reflect.DeepEqual(got.DependsOn, []int{1, 9}) || got.AcceptanceCriteria != "- [ ] One\n- [ ] Two" {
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
		{[]string{"bug", "--evidence", "No", "--priority", "insane", "It stops"}, `xp create: the bug is missing the field "iteration": an insane item is always in an iteration; with --interactive, xp asks for what is missing` + "\n", 1},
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
	person := answeredWith(t, "<enter>Sign in<enter><enter><tab>## Two<tab>"+strings.Repeat("<erase>", 6)+"It works<tab>"+"<enter><enter><enter><enter><enter>"+"<enter>")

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
	toTheEnd := "Sign in<enter><enter>One<tab><enter><enter><enter><enter><enter>"
	for _, test := range []struct {
		keys string
		asks bool
	}{
		{"<ctrl+c>", false}, {"<esc>", false}, {"<ctrl+d>", false}, {"S<erase><esc>", false}, {toTheEnd + "<down><down><enter>", false},
		{"Sign<ctrl+c><ctrl+c>", true}, {"Sign<ctrl+d><ctrl+d>", true}, {"Sign in<enter><enter>One<esc><down><enter>", true}, {"Sign in<enter><enter>One<tab><ctrl+d><ctrl+c>", true},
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
	person := answeredWith(t, "Sign<esc><enter> i<ctrl+c><esc>n<enter><enter>One<tab>"+"<enter><enter><enter><enter><enter>"+"<esc><enter><enter>")

	stdout, _, status := runXP(t, checkout, "create", "story")

	if stdout != "Story 3 created in iteration 2.\n" || status != 0 {
		t.Fatalf("printed %q, exit status %d; what was seen ends with\n%s", stdout, status, person.end())
	}
	if got := readItem(t, checkout, "3"); got.Title != "Sign in" {
		t.Errorf("created %+v", got)
	}
}

func TestARefusalAtTheCreationGoesBackToTheFormWithEverythingFilledIn(t *testing.T) {
	const theRest = "<enter><enter><enter><enter><enter>"
	for _, test := range []struct{ name, keys, says, want string }{
		{"iteration closed", "Sign in<enter><down><down><enter>One<tab>" + theRest + "<enter>" + "<enter><enter><tab>" + theRest + "<enter>",
			"iteration 3 is closed", "Story 3 created in iteration 2.\n"},
		{"records that cannot be written", "Sign in<enter><enter>One<tab>" + theRest + "<enter>" + "<enter><enter><tab>" + theRest + "<enter>",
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
	person := answeredWith(t, "Sign in<enter><enter><ctrl+e><enter><paste>"+lines+"<tab>"+"<enter><enter><enter><enter><enter>"+"<enter>")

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
		answeredWith(t, "<enter><enter><tab>"+"<enter><enter><tab><enter><enter><enter>"+"<enter>")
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
	person := answeredWith(t, "Sign in<enter><enter>One<tab>"+"<enter><enter>zzz<down><enter><tab><esc>2<enter><enter><enter><enter>"+"<enter>")

	stdout, _, status := runXP(t, checkout, "create", "story")

	if got := readItem(t, checkout, "3"); stdout != "Story 3 created in iteration 2.\n" || status != 0 || !reflect.DeepEqual(got.DependsOn, []int{2}) {
		t.Errorf("printed %q, exit status %d, created %+v; what was seen ends with\n%s", stdout, status, got, person.end())
	}
	person.checkSeen(`no open item matches "zzz"`)
}

// toTheOptional answers the first page of a story and goes to what it depends on.
const toTheOptional = "Sign in<enter><enter>One<tab><enter><enter>"

func TestTypingNarrowsWhatTheItemDependsOnByNumberAndByWordsOfTheTitle(t *testing.T) {
	checkout := projectToAskIn(t)
	for _, title := range []string{"Sign out by key 4", "Key to the door"} {
		mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", title)
	}
	for _, test := range []struct {
		typed string
		shown []string
	}{
		{"KEY", []string{"3", "4"}}, {"key out", []string{"3"}}, {"4", []string{"4", "3"}}, {"4: key", []string{"4"}}, {"zzz", nil},
	} {
		person := answeredWith(t, toTheOptional+test.typed+"<ctrl+c><ctrl+c>")

		runXP(t, checkout, "create", "story")

		var shown []string
		for _, option := range regexp.MustCompile(`\[.\] (\d+): `).FindAllStringSubmatch(person.before("Give up?"), -1) {
			shown = append(shown, option[1])
		}
		if !slices.Equal(shown, test.shown) {
			t.Errorf("with %q typed the items are %q, want %q; what was seen is\n%s", test.typed, shown, test.shown, person.before("Give up?"))
		}
	}
}

func TestWhatIsInTheBacklogIsOfferedToDependOn(t *testing.T) {
	checkout := projectToAskIn(t)
	mustRun(t, checkout, "create", "story", "Later")
	answeredWith(t, toTheOptional+"later<enter><enter><enter><enter>"+"<enter>")

	mustRun(t, checkout, "create", "story")

	if got := readItem(t, checkout, "4"); !slices.Equal(got.DependsOn, []int{3}) {
		t.Errorf("created %+v, want it to depend on 3", got)
	}
}

func TestTheTagsStayInAlphabeticalOrderWhileTypingNarrowsThemAndEnterChoosesTheOneTypedInFull(t *testing.T) {
	checkout := projectToAskIn(t)
	for _, tags := range []string{"docs,cli", "docs,api-cli"} {
		mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--tags", tags, "Tagged")
	}
	for typed, want := range map[string][]string{
		"": {"  [ ] api-cli", "  [ ] cli", "  [ ] docs"}, "cl": {"> [ ] api-cli", "  [ ] cli", "  [ ] new: cl"}, "CLI": {"  [ ] api-cli", "> [ ] cli"},
		"#": {"> [ ] api-cli", "  [ ] cli", "  [ ] docs", "  [ ] new: #"},
	} {
		person := answeredWith(t, toTheOptional+"<enter>"+typed+"<ctrl+c><ctrl+c>")

		runXP(t, checkout, "create", "story")

		_, tags, _ := strings.Cut(person.before("Give up?"), "┃ Tags")
		if got := regexp.MustCompile(`[> ] \[.\] .+`).FindAllString(tags, -1); !slices.Equal(got, want) {
			t.Errorf("with %q typed the tags are %q, want %q; what was seen is\n%s", typed, got, want, person.before("Give up?"))
		}
	}

	person := answeredWith(t, toTheOptional+"<enter>CLI<enter><tab><enter>"+"<enter>")

	runXP(t, checkout, "create", "story")

	if got := readItem(t, checkout, "5"); !slices.Equal(got.Tags, []string{"cli"}) {
		t.Errorf("created %+v; what was seen ends with\n%s", got, person.end())
	}
}

func TestUpGoesFromTheTagTypedInFullToTheFirstOneFoundAndNoFurther(t *testing.T) {
	checkout := projectToAskIn(t)
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--tags", "a-cli,b-cli,cli", "Tagged")
	for keys, want := range map[string]string{"<up>": "> [ ] b-cli", "<up><up><up>": "> [ ] a-cli", "<up><up><up><down>": "> [ ] b-cli"} {
		person := answeredWith(t, toTheOptional+"<enter>cli"+keys+"<ctrl+c><ctrl+c>")

		runXP(t, checkout, "create", "story")

		if last := person.before("Give up?"); !strings.Contains(last, want) {
			t.Errorf("after %s want %q in\n%s", keys, want, last)
		}
	}
}

func TestWhatWasChosenStaysAndIsSeenWhileTheSearchChangesAndIsTakenBackInTheSameWay(t *testing.T) {
	checkout := projectToAskIn(t)
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--tags", "cli,docs,ux", "Third")
	person := answeredWith(t, toTheOptional+"third<enter>story<enter>third<enter>spike<enter>zzz<ctrl+c><esc><esc><enter>"+
		"cl<tab>ux<tab>doc<enter>ux<tab><tab><enter>"+"<enter>")

	stdout, _, _ := runXP(t, checkout, "create", "story")

	person.checkSeen("Chosen: 3\n", "Chosen: 3, 1\n", "Chosen: 1, 2\n", "Chosen: cli, ux, docs\n")
	if last := person.before("Give up?"); !strings.Contains(last, "Chosen: 1, 2") || strings.Contains(last, "[•]") {
		t.Errorf("what was chosen is not seen apart from what is found:\n%s", last)
	}
	if got := readItem(t, checkout, "4"); stdout != "Story 4 created in iteration 2.\n" || !slices.Equal(got.DependsOn, []int{1, 2}) || !slices.Equal(got.Tags, []string{"cli", "docs"}) {
		t.Errorf("printed %q, created %+v; what was seen ends with\n%s", stdout, got, person.end())
	}
}

func TestWhatEnterActsOnIsSeenHoweverMuchWasChosenInAFieldOfTheSameHeight(t *testing.T) {
	checkout := projectToAskIn(t)
	many := []string{"frontend", "infrastructure", "observability", "accessibility", "documentation", "internationalization", "authentication", "authorization"}
	for _, columns := range []int{80, 40} {
		for typed, want := range map[string]string{"perf": "> [ ] new: perf", "<down>": "> [•] authorization"} {
			person := answeredWith(t, toTheOptional+"<enter>"+strings.Join(many, "<enter>")+"<enter>"+typed+"<ctrl+c><ctrl+c>")
			person.size = tea.WindowSizeMsg{Width: columns, Height: 24}

			runXP(t, checkout, "create", "story")

			last := person.before("Give up?")
			if !strings.Contains(last, want) || !strings.Contains(last, "authorization") {
				t.Errorf("at %d columns, with %s, want %q and the last one chosen in\n%s", columns, typed, want, last)
			}
			for _, form := range person.forms {
				if strings.Contains(form, "┃ Tags") && (strings.Count(form, "\n") != strings.Count(last, "\n") || !strings.HasPrefix(form, "New story: optional")) {
					t.Fatalf("at %d columns the page changed its height, from\n%s\nto\n%s", columns, form, last)
				}
			}
		}
	}
}

func TestGivingUpWithATextTypedInASearchAsksFirst(t *testing.T) {
	checkout := projectToAskIn(t)
	const untouched = "<enter><enter><tab><enter><enter>"
	for keys, asks := range map[string]bool{untouched + "story<ctrl+c><ctrl+c>": true, untouched + "<enter>api<ctrl+c><ctrl+c>": true, untouched + "<enter>api<esc><ctrl+c>": false} {
		person := answeredWith(t, keys)

		runXP(t, checkout, "create", "story", "--interactive", "--iteration", "1", "--acceptance-criteria", "a", "Sign in")

		if strings.Contains(person.seen.String(), "Give up? What you wrote is lost") != asks || len(person.left) > 0 {
			t.Errorf("giving up with %s: asked is not %t, or %d keys are left; what was seen ends with\n%s", keys, asks, len(person.left), person.end())
		}
	}
}

func TestTheItemsAreAlsoNamedAsAListOfNumbersAndFoundWithoutTheirAccents(t *testing.T) {
	checkout := projectToAskIn(t)
	for _, title := range []string{"Número da porta", "Fourth"} {
		mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--tags", "ação", title)
	}
	person := answeredWith(t, toTheOptional+"2, 99<enter><esc>2, #4<enter>#1<enter>numero<enter><enter>"+"acao<enter><enter><enter>"+"<enter>")

	runXP(t, checkout, "create", "story")

	person.checkSeen(`no open item matches "2, 99"`, "> [ ] all of: 2, 4")
	if got := readItem(t, checkout, "5"); !slices.Equal(got.DependsOn, []int{2, 4, 1, 3}) || !slices.Equal(got.Tags, []string{"ação"}) {
		t.Errorf("created %+v; what was seen ends with\n%s", got, person.end())
	}
}

func TestTheOptionsAreAlsoChosenByGoingThroughThem(t *testing.T) {
	checkout := projectToAskIn(t)
	tags := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"}
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--tags", strings.Join(tags, ","), "Third")
	person := answeredWith(t, toTheOptional+"<enter><down><down> <up> <down><down><down><down><down><down><down><down><down><enter><enter><enter>"+"<enter>")

	runXP(t, checkout, "create", "story")

	person.checkSeen("> [ ] i")
	if got := readItem(t, checkout, "4"); !slices.Equal(got.Tags, []string{"b", "a", "i"}) {
		t.Errorf("created %+v; what was seen ends with\n%s", got, person.end())
	}
}

func TestATagThatNoItemHasIsOfferedAsANewOneAndRefusedWithTheRuleOfATag(t *testing.T) {
	checkout := projectToAskIn(t)
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--tags", "docs", "Third")
	person := answeredWith(t, toTheOptional+"<enter>a b<enter><esc>Doc<down><enter>DOCS<enter>doc<enter>perf<enter><enter><enter>"+"<down><enter>"+
		"<enter><enter><tab><enter><enter><enter><enter><enter>"+"<enter>")

	stdout, _, _ := runXP(t, checkout, "create", "story", "--interactive", "--tags", "CLI,two words")

	person.checkSeen(`"two words" is not a tag`, `new: a b`, `"a b" is not a tag; give words of letters and digits`, "[ ] docs\n", "new: Doc", "[•] cli\n")
	if strings.Contains(person.seen.String(), "new: DOCS") {
		t.Errorf("a tag that there is was offered as a new one:\n%s", person.end())
	}
	if got := readItem(t, checkout, "4"); stdout != "Story 4 created in iteration 2.\n" || !slices.Equal(got.Tags, []string{"cli", "docs", "perf"}) {
		t.Errorf("printed %q, created %+v; what was seen ends with\n%s", stdout, got, person.end())
	}
}

func TestTheSearchFitsANarrowAndLowTerminal(t *testing.T) {
	checkout := projectToAskIn(t)
	for range 8 {
		mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "A title that is longer than the line of a terminal with few columns")
	}
	person := answeredWith(t, toTheOptional+strings.Repeat("<down>", 10)+"<ctrl+c><ctrl+c>")
	person.size = tea.WindowSizeMsg{Width: 40, Height: 12}

	runXP(t, checkout, "create", "story")

	last := person.before("Give up?")
	if !strings.Contains(last, "> [ ] 10: A title") || !strings.Contains(last, "Depends on") {
		t.Errorf("the option that the person is at is not seen:\n%s", last)
	}
	for line := range strings.Lines(last) {
		if ansi.StringWidth(strings.TrimRight(line, "\n")) > 40 {
			t.Errorf("%q is wider than the terminal", line)
		}
	}
}

func TestATitleOfTheRecordsIsShownAndNotObeyed(t *testing.T) {
	checkout := projectToAskIn(t)
	for _, file := range []string{"feature-a/it01/iteration.md", "feature-a/it01/S001.md"} {
		path := recordPath(file)
		mustWrite(t, path, regexp.MustCompile(`title: .*`).ReplaceAllString(mustRead(t, path), `title: "bad \e[31m\n title"`))
	}
	person := answeredWith(t, "Sign in<enter><enter>One<tab><ctrl+c><ctrl+c>")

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
		{[]string{"story", "--interactive"}, "xp create: --interactive asks at a terminal, and there is none here; leave it out, and give what is missing: <title>\n"},
		{[]string{"spike", "--interactive", "--iteration", "1", "Provider"}, "there is none here; leave it out, and give what is missing: --uncertainties, --time-box\n"},
		{[]string{"bug", "--interactive", "--iteration", "1", "--evidence", "No", "It stops"}, "there is none here; leave it out, since nothing is missing\n"},
	} {
		stdout, stderr, status := runBuiltXP(t, checkout, append([]string{"create"}, run.args...)...)
		if stdout != "" || !strings.Contains(stderr, run.says) || status != 2 {
			t.Errorf("xp create %v: printed %q, error output %q, exit status %d; want nothing, %q and 2", run.args, stdout, stderr, status, run.says)
		}
	}
	if seen, status := atATerminalWithNoInput(t, checkout, "create story"); status != 2 || !strings.Contains(seen, "needs <title>\n") {
		t.Errorf("with the input of a program: %q, exit status %d", seen, status)
	}
	kinds := []string{"dumb", ""}
	if runtime.GOOS == "windows" {
		// A console sets no TERM, and the form is drawn at it.
		kinds = []string{"dumb"}
	}
	for _, kind := range kinds {
		t.Setenv("TERM", kind)
		seen, status := atATerminal(t, checkout, "", "create story --interactive")
		if want := `--interactive cannot draw at a terminal with TERM="` + kind + `"; leave it out, and give`; status != 2 || !strings.Contains(seen, want) {
			t.Errorf("with TERM=%q: %q, exit status %d; want %q and 2", kind, seen, status, want)
		}
	}
	checkNothingCreated(t, checkout)
}

func TestAnItemForTheBacklogIsAskedForWithNothingNeededButItsTitle(t *testing.T) {
	for name, c := range map[string]struct {
		hasNoneOpen bool
		given       []string
		keys        string
	}{
		"chosen":                 {false, nil, "<down><down>"},
		"given":                  {false, []string{"--interactive", "--iteration", "backlog"}, ""},
		"with no open iteration": {true, nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			checkout := projectToAskIn(t)
			rest := "<enter><enter><enter><enter><enter>"
			if c.hasNoneOpen {
				for _, number := range []string{"1", "2"} {
					mustRun(t, checkout, "status", "--reason", "a", number, "discarded")
					mustRun(t, checkout, "close", "iteration", "--reason", "a", number)
				}
				// Nothing is open that it could depend on.
				rest = "<enter><enter><enter><enter>"
			}
			person := answeredWith(t, "Sign in<enter>"+c.keys+"<enter><tab>"+rest+"<enter>")

			stdout, stderr, status := runXP(t, checkout, append([]string{"create", "story"}, c.given...)...)

			if stdout != "Story 3 created in the backlog. To plan it: xp move --iteration <number> 3\n" || stderr != "" || status != 0 {
				t.Fatalf("printed %q, error output %q, exit status %d; what was seen ends with\n%s", stdout, stderr, status, person.end())
			}
			person.checkSeen("backlog: in no iteration", "- **Iteration:** none; it is in the backlog")
			if got := readItem(t, checkout, "3"); got.Title != "Sign in" || got.Iteration != 0 || got.AcceptanceCriteria != "" {
				t.Errorf("created %+v", got)
			}
		})
	}
}

func TestAnItemToRefineIsAskedForInAnIterationWithNothingNeededButItsTitle(t *testing.T) {
	checkout := projectToAskIn(t)
	person := answeredWith(t, "Sign in<enter><enter><tab>"+"<enter><enter><enter><enter><enter>"+"<enter>")

	stdout, stderr, status := runXP(t, checkout, "create", "story", "--interactive", "--needs-refinement", "--iteration", "1")

	if stdout != "Story 3 created in iteration 1.\n" || stderr != "" || status != 0 {
		t.Fatalf("printed %q, error output %q, exit status %d; what was seen ends with\n%s", stdout, stderr, status, person.end())
	}
	person.checkSeen("[Refine] Sign in")
	if got := readItem(t, checkout, "3"); !got.NeedsRefinement || got.AcceptanceCriteria != "" {
		t.Errorf("created %+v", got)
	}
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
	person := answeredWith(t, "Sign in<enter><enter>Zero<ctrl+e><tab>"+"<enter><enter><enter><enter><enter>"+"<enter>")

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
	person := answeredWith(t, "Sign in<enter><enter>One<ctrl+e><tab>"+"<enter><enter><enter><enter><enter>"+"<enter>")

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
	person := answeredWith(t, "Sign in<enter><enter>One<ctrl+e><tab>"+"<enter><enter><enter><enter><enter>"+"<enter>")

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

	status := atAScreen(t, checkout, "create story", [2]string{"enter next", "Sign in\r"}, [2]string{"┃ Iteration", "\r"}, [2]string{"ctrl+e your editor", "\x05"},
		[2]string{"Written", "\x03"}, [2]string{"What you wrote is lost", "\x03"})

	if status != 130 {
		t.Errorf("exit status %d, want the one of who gives up", status)
	}
	checkNothingCreated(t, checkout)
}

func TestAtATerminalTheTagsAndTheDependenciesAreFoundByTyping(t *testing.T) {
	checkout := projectToAskIn(t)
	t.Setenv("EDITOR", "")

	status := atAScreen(t, checkout, "create story", [2]string{"┃ Title", "Sign in\r"}, [2]string{"┃ Iteration", "\r"}, [2]string{"┃ Acceptance criteria", "One\t"},
		[2]string{"┃ Priority", "\r"}, [2]string{"┃ Points", "\r"}, [2]string{"┃ Depends on", "story"}, [2]string{"┃ > story", "\r"}, [2]string{"┃ Chosen: 1", "\r"},
		[2]string{"┃ Tags", "api"}, [2]string{"new: api", "\r"}, [2]string{"┃ Chosen: api", "\r"}, [2]string{"┃ Origin", "\r"}, [2]string{"Create this story?", "\r"})

	if got := readItem(t, checkout, "3"); status != 0 || !slices.Equal(got.DependsOn, []int{1}) || !slices.Equal(got.Tags, []string{"api"}) {
		t.Errorf("exit status %d, created %+v", status, got)
	}
}

func TestWithNoEditorTheKeyIsNotOfferedAndTheFormGoesOn(t *testing.T) {
	checkout := projectToAskIn(t)
	t.Setenv("EDITOR", "")
	person := answeredWith(t, "Sign in<enter><enter>One<ctrl+e><tab>"+"<enter><enter><enter><enter><enter>"+"<enter>")

	stdout, _, _ := runXP(t, checkout, "create", "story")

	if stdout != "Story 3 created in iteration 2.\n" || strings.Contains(person.seen.String(), "ctrl+e") {
		t.Errorf("printed %q; what was seen ends with\n%s", stdout, person.end())
	}
}
