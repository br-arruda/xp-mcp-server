package core_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// Git writes both between quotes where it is not asked for them raw.
const projectAtRandom, codeAtRandom = "ação", "código.go"

// manyHosts is several hosts at work on one project, each now with network and now without. What an item
// says alike in all, so only the mark in its title tells which one each word was written to.
type manyHosts struct {
	hosts
	*testing.T
	random *rand.Rand
	online map[string]bool
	items  int
	// Each word, with the mark of the item that it was written to.
	words map[string]string
	// The marks of the items that each one was said to depend on, by its own.
	needs   map[string][]string
	written int
	merges  int
	// What each host was told of the starts that it lost, and the joins already looked at for them.
	told              map[string]bool
	looked            map[string]bool
	lost, interrupted int
}

func TestWhatThreeHostsWriteAtRandomEndsInTheItemItWasWrittenTo(t *testing.T) {
	rounds, seed := 40, uint64(5)
	if asked, err := strconv.Atoi(os.Getenv("CORE_TEST_ROUNDS")); err == nil {
		rounds = asked
	}
	if asked, err := strconv.ParseUint(os.Getenv("CORE_TEST_SEED"), 10, 64); err == nil {
		seed = asked
	}
	m := &manyHosts{hosts: newHosts(t), T: t, random: rand.New(rand.NewPCG(seed, 0)), online: map[string]bool{}, words: map[string]string{}, needs: map[string][]string{},
		told: map[string]bool{}, looked: map[string]bool{}}
	m.homes["elsewhere"] = t.TempDir()
	names := slices.Sorted(maps.Keys(m.homes))
	first := m.on(t, names[0])
	createProject(t, first, projectAtRandom)
	for n := range 3 {
		createIteration(t, first, fmt.Sprint("Iteration ", n))
	}
	for _, name := range names {
		m.online[name] = true
		m.meet(name)
	}

	for round := range rounds {
		name := names[m.random.IntN(len(names))]
		if m.random.IntN(4) == 0 {
			m.online[name] = !m.online[name]
			// The first command with network is the one that joins what was written with none.
			m.interrupt(name, "look")
		}
		if m.random.IntN(2) == 0 {
			m.interrupt(name, "start the item")
		}
		m.act(name)
		if m.online[name] && m.random.IntN(5) == 0 {
			m.meet(name)
		}
		if (round+1)%20 == 0 || round == rounds-1 {
			m.check(names)
		}
		if t.Failed() {
			t.Fatalf("seed %d, round %d", seed, round)
		}
	}
	t.Logf("seed %d: %d rounds, %d items, %d words, %d merges solved, %d starts lost, %d commands interrupted",
		seed, rounds, m.items, len(m.words), m.merges, m.lost, m.interrupted)
}

// interrupt stops a command at any moment, with the git that it runs, as Ctrl-C or the end of the machine does.
func (m *manyHosts) interrupt(name, role string) {
	m.Helper()
	m.as(name)
	var said strings.Builder
	process := exec.Command(os.Args[0], "-test.run=^TestProcessOfARole$")
	process.Dir, process.Stdout = m.checkout, &said
	inAGroupOfItsOwn(process)
	// Few items, so that the hosts start the same ones.
	process.Env = append(os.Environ(), processRole+"="+role, processStart+"=0", processVersion+"="+fmt.Sprint(1+m.random.IntN(2)))
	if err := process.Start(); err != nil {
		m.Fatal(err)
	}
	time.Sleep(time.Duration(m.random.IntN(400)) * time.Millisecond)
	stopWithItsGit(m.T, process, m.random.IntN(2) == 0)
	if err := process.Wait(); err != nil {
		m.interrupted++
	}
	for line := range strings.Lines(said.String()) {
		var one core.AlreadyStarted
		if text, isTold := strings.CutPrefix(line, toldMark); isTold && json.Unmarshal([]byte(text), &one) == nil {
			m.hear(name, one)
		}
	}
}

func toldTo(host string, number int, at string) string { return fmt.Sprint(host, " ", number, " ", at) }

func (m *manyHosts) hear(name string, told ...core.AlreadyStarted) {
	for _, one := range told {
		m.told[toldTo(name, one.Number, one.At)] = true
	}
}

func (m *manyHosts) hearAll(name string, workspace core.Workspace) {
	m.Helper()
	m.hear(name, workspace.AlreadyStarted()...)
	if err := workspace.Told(); err != nil {
		m.Fatal(err)
	}
}

// checkStarts looks in each join for what the host that made it had started, the other side had not seen, and
// the join does not have.
func (m *manyHosts) checkStarts(name string) {
	m.Helper()
	for line := range strings.Lines(gittest.Git(m.T, m.root(name), "log", "--merges", "--format=%H %P", "HEAD")) {
		commits := strings.Fields(line)
		if m.looked[commits[0]] {
			continue
		}
		m.looked[commits[0]] = true
		base := strings.TrimSpace(gittest.Git(m.T, m.root(name), "merge-base", commits[1], commits[2]))
		before, ours, joined := m.startsIn(name, base), m.startsIn(name, commits[1]), m.startsIn(name, commits[0])
		for item, started := range ours {
			if started == before[item] || started == joined[item] {
				continue
			}
			m.lost++
			number, err := strconv.Atoi(strings.TrimLeft(item[1:], "0"))
			if err != nil {
				m.Fatal(err)
			}
			if !m.told[toldTo(started.on, number, joined[item].at)] {
				m.Errorf("%s started %s at %s, the join %s has %+v, and it was never told", started.on, item, started.at, commits[0], joined[item])
			}
		}
	}
}

type startOf struct{ on, at string }

var fieldOfStart = regexp.MustCompile(`/([SK]\d+)(?:\.md|/README\.md):started_(on|at): (.*)`)

func (m *manyHosts) startsIn(name, commit string) map[string]startOf {
	m.Helper()
	command := exec.Command("git", "-c", "core.quotePath=false", "grep", "-e", "^started_on: ", "-e", "^started_at: ", commit, "--", "*.md")
	command.Dir = m.root(name)
	// It fails when there is none.
	output, _ := command.Output()
	found := map[string]startOf{}
	for _, field := range fieldOfStart.FindAllStringSubmatch(string(output), -1) {
		start := found[field[1]]
		if field[2] == "on" {
			start.on = field[3]
		} else {
			start.at = field[3]
		}
		found[field[1]] = start
	}
	return found
}

func (m *manyHosts) as(name string) core.Workspace {
	m.Helper()
	allowed := "file"
	if !m.online[name] {
		allowed = "none"
	}
	m.Setenv("GIT_ALLOW_PROTOCOL", allowed)
	return m.on(m.T, name)
}

func (m *manyHosts) root(name string) string { return filepath.Join(m.homes[name], ".local/share/xp") }

var markOfItem = regexp.MustCompile(`item-\d+-`)

// act does one thing, as a person or an assistant would: first it looks, and then it writes. What is
// refused, as a change of what is done, wrote nothing.
func (m *manyHosts) act(name string) {
	m.Helper()
	looking := m.as(name)
	backlog, err := looking.ReadBacklog("")
	if err != nil {
		m.Fatal(err)
	}
	m.hearAll(name, looking)
	var items []core.BacklogItem
	for _, iteration := range backlog.Iterations {
		items = append(items, iteration.Items()...)
	}
	action := m.random.IntN(16)
	if len(items) < 3 || action < 3 && m.items < 10+m.written/3 {
		m.create(name, backlog, action%2 == 0)
		return
	}
	number := fmt.Sprint(items[m.random.IntN(len(items))].Number)
	item, err := m.as(name).ReadItem(core.ItemName{Number: number})
	if err != nil && strings.Contains(err.Error(), "gave another number") {
		return
	}
	if err != nil {
		m.Fatal(err)
	}
	mark, workspace := markOfItem.FindString(item.Title), m.as(name)
	word := fmt.Sprintf("word-%d-", m.written)
	m.written++
	switch action {
	case 3, 4:
		field, text := "acceptance_criteria", item.AcceptanceCriteria
		if item.Type == "spike" {
			field, text = "uncertainties", item.Uncertainties
		}
		_, err = workspace.ChangeItem(core.ItemChange{Number: number, Version: item.Version, Fields: map[string]any{field: text + "\n- " + word}})
	case 5:
		_, err = workspace.ChangeItemStatus(core.StatusChange{Number: number, Version: item.Version, By: "acme",
			Status: []string{"pending", "in_progress", "in_progress"}[m.random.IntN(3)]})
		word = ""
	case 6, 7:
		_, err = workspace.MoveItem(core.ItemMove{Number: number, Version: item.Version, Iteration: fmt.Sprint(1 + m.random.IntN(3))})
		word = ""
	case 8:
		_, err = workspace.ChangeItem(core.ItemChange{Number: number, Version: item.Version, Fields: map[string]any{"priority": "high"}})
		word = ""
	case 13, 14:
		err = m.depend(name, number, mark, fmt.Sprint(items[m.random.IntN(len(items))].Number))
		word = ""
	case 9:
		m.append(item.Path, "\nBy hand, "+word+"\n")
	case 10:
		if item.Type != "spike" {
			word = ""
			break
		}
		m.append(filepath.Join(filepath.Dir(item.Path), codeAtRandom), "// "+word+"\n")
	case 11, 12:
		err = m.editFromAFile(name, number, mark, word)
	default:
		_, err = workspace.ChangeItem(core.ItemChange{Number: number, Version: item.Version, Fields: map[string]any{"points": 5, "tags": []string{"acme"}}})
		word = ""
	}
	if err == nil && word != "" {
		m.words[word] = mark
	}
}

// The number is looked at where it is written, because what arrives in between may give it to another item.
func (m *manyHosts) depend(name, number, mark, on string) error {
	m.Helper()
	workspace := m.as(name).AsItIsHere()
	item, err := workspace.ReadItem(core.ItemName{Number: number})
	if err != nil || !strings.HasPrefix(item.Title, mark) {
		return errors.New("what was read is another item now")
	}
	other, err := workspace.ReadItem(core.ItemName{Number: on})
	if err != nil {
		m.Fatal(err)
	}
	_, err = workspace.ChangeItem(core.ItemChange{Number: number, Version: item.Version, Fields: map[string]any{"depends_on": []string{on}}})
	if err == nil {
		m.needs[mark] = append(m.needs[mark], markOfItem.FindString(other.Title))
	}
	return err
}

// editFromAFile does what a person does with the text in a file: it is taken from this host and worked on
// while another host writes in the same item, and then it takes the place of what this host has.
func (m *manyHosts) editFromAFile(name, number, mark, word string) error {
	m.Helper()
	asked := core.ItemName{Number: number}
	taken, err := m.as(name).ReadText(asked)
	if err != nil {
		return err
	}
	if item, err := m.as(name).AsItIsHere().ReadItem(asked); err != nil || !strings.HasPrefix(item.Title, mark) {
		return errors.New("what was read is another item now")
	}
	for _, other := range slices.Sorted(maps.Keys(m.homes)) {
		if other != name && m.online[other] {
			m.writeMeanwhile(other, mark)
		}
	}
	// So long after the last one that any reading would fetch.
	if err := os.Remove(filepath.Join(m.root(name), ".git/xp-exchange")); err != nil {
		m.Fatal(err)
	}
	workspace := m.as(name).AsItIsHere()
	now, err := workspace.ReadText(asked)
	if err != nil {
		return err
	}
	_, err = workspace.ChangeText(core.TextChange{Number: number, Version: now.Version, Text: taken.Text + "\nFrom a file, " + word + "\n"})
	return err
}

func (m *manyHosts) writeMeanwhile(name, mark string) {
	m.Helper()
	m.meet(name)
	items, err := m.as(name).ReadItems(core.ItemFilter{})
	if err != nil {
		m.Fatal(err)
	}
	for _, item := range items.Items {
		if strings.HasPrefix(item.Title, mark) {
			word := fmt.Sprintf("word-%d-", m.written)
			m.written++
			text := core.TextChange{Number: fmt.Sprint(item.Number), Append: true, Text: "\n## Meanwhile\n\n" + word + "\n"}
			if _, err := m.as(name).ChangeText(text); err == nil {
				m.words[word] = mark
			}
		}
	}
	m.meet(name)
}

func (m *manyHosts) create(name string, backlog core.Backlog, isStory bool) {
	m.Helper()
	iteration := fmt.Sprint(backlog.Iterations[m.random.IntN(len(backlog.Iterations))].Number)
	m.items++
	mark := fmt.Sprintf("item-%d-", m.items)
	workspace := m.as(name).AsItIsHere()
	dependsOn, err := m.lastItem(workspace, mark)
	if err != nil {
		m.Fatal(err)
	}
	if isStory {
		_, err = workspace.CreateStory(core.NewItem{Iteration: iteration, Title: mark, DependsOn: dependsOn, AcceptanceCriteria: "- [x] It works."})
	} else {
		var spike core.Item
		spike, err = workspace.CreateSpike(core.NewItem{Iteration: iteration, Title: mark, DependsOn: dependsOn, Uncertainties: "- Does it?", TimeBox: "2h"})
		if err == nil {
			m.append(filepath.Join(filepath.Dir(spike.Path), codeAtRandom), "package main\n\nfunc main() {}\n")
		}
	}
	if err != nil {
		m.Fatal(err)
	}
	m.words[mark] = mark
}

// lastItem is the one whose number is most likely to change at the next join, for the new one to depend on.
func (m *manyHosts) lastItem(workspace core.Workspace, mark string) ([]string, error) {
	m.Helper()
	items, err := workspace.ReadItems(core.ItemFilter{})
	if err != nil || len(items.Items) == 0 {
		return nil, err
	}
	last := slices.MaxFunc(items.Items, func(a, b core.ListedItem) int { return a.Number - b.Number })
	m.needs[mark] = append(m.needs[mark], markOfItem.FindString(last.Title))
	return []string{fmt.Sprint(last.Number)}, nil
}

func (m *manyHosts) append(path, text string) {
	m.Helper()
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		m.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if _, err := file.WriteString(text); err != nil {
		m.Fatal(err)
	}
}

// meet synchronizes, and solves what conflicts as a person does that wants to lose nothing.
func (m *manyHosts) meet(name string) {
	m.Helper()
	for range 5 {
		syncing := m.as(name)
		synced, err := syncing.Sync()
		if err != nil {
			m.Fatalf("Sync() on %s = %v", name, err)
		}
		m.hearAll(name, syncing)
		if len(synced.Conflicts) == 0 {
			return
		}
		m.merges++
		for _, file := range synced.Conflicts {
			m.solve(file)
		}
		for _, file := range synced.Conflicts {
			m.leaveInOnePlace(file)
		}
	}
	m.Fatalf("%s does not stop having conflicts", name)
}

// Of a field one value stays, and of a text what both sides have.
func (m *manyHosts) solve(file string) {
	m.Helper()
	content, err := os.ReadFile(file)
	if err != nil {
		m.Fatal(err)
	}
	var kept strings.Builder
	fields, theirs := strings.HasSuffix(file, ".md"), false
	for n, line := range slices.Collect(strings.Lines(string(content))) {
		switch {
		case strings.HasPrefix(line, "<<<<<<< this host"), strings.HasPrefix(line, ">>>>>>> another host"):
			theirs = false
		case line == "=======\n":
			theirs = true
		case !fields || !theirs:
			kept.WriteString(line)
		}
		if n > 0 && line == "---\n" {
			fields = false
		}
	}
	if err := os.WriteFile(file, []byte(kept.String()), 0o600); err != nil {
		m.Fatal(err)
	}
}

func (m *manyHosts) leaveInOnePlace(file string) {
	m.Helper()
	parts := strings.Split(file, "/"+projectAtRandom+"/")
	inside := strings.Split(parts[len(parts)-1], "/")
	if len(inside) < 2 || inside[1] == "iteration.md" {
		return
	}
	places, err := filepath.Glob(filepath.Join(parts[0], projectAtRandom, "it*", inside[1]))
	if err != nil || len(places) < 2 {
		return
	}
	if err := os.RemoveAll(places[m.random.IntN(len(places))]); err != nil {
		m.Fatal(err)
	}
}

func (m *manyHosts) check(names []string) {
	m.Helper()
	online := maps.Clone(m.online)
	for range 2 {
		for _, name := range names {
			m.online[name] = true
			m.meet(name)
		}
	}
	m.online = online
	trees := map[string]string{}
	for _, name := range names {
		trees[gittest.Git(m.T, m.root(name), "rev-parse", "HEAD^{tree}")] = name
		if left := gittest.Git(m.T, m.root(name), "status", "--porcelain"); left != "" {
			m.Errorf("on %s there is still\n%s", name, left)
		}
	}
	if len(trees) != 1 {
		m.Errorf("the hosts ended with %d different records: %v", len(trees), trees)
	}
	m.checkWords(names[0])
	m.checkNeeds(names[0])
	m.checkStarts(names[0])
}

func (m *manyHosts) checkNeeds(name string) {
	m.Helper()
	items, err := m.as(name).AsItIsHere().ReadItems(core.ItemFilter{})
	if err != nil {
		m.Fatal(err)
	}
	marks := map[int]string{}
	for _, item := range items.Items {
		marks[item.Number] = markOfItem.FindString(item.Title)
	}
	for _, item := range items.Items {
		for _, number := range item.Needs {
			if mark := marks[item.Number]; !slices.Contains(m.needs[mark], marks[number]) {
				m.Errorf("%s depends on %d, which is %q, and was written to depend on %v", mark, number, marks[number], m.needs[mark])
			}
		}
	}
}

func (m *manyHosts) checkWords(name string) {
	m.Helper()
	places, err := filepath.Glob(filepath.Join(m.root(name), "*/*", projectAtRandom, "it*/[SK]*"))
	if err != nil {
		m.Fatal(err)
	}
	found := map[string][]string{}
	numbers := map[string]bool{}
	for _, place := range places {
		number := strings.TrimSuffix(filepath.Base(place)[1:], ".md")
		if numbers[number] {
			m.Errorf("two items have the number %s", number)
		}
		numbers[number] = true
		said := ""
		err := filepath.WalkDir(place, func(file string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			content, err := os.ReadFile(file)
			said += string(content)
			return err
		})
		if err != nil {
			m.Fatal(err)
		}
		mark := markOfItem.FindString(said)
		for _, word := range regexp.MustCompile(`(?:word|item)-\d+-`).FindAllString(said, -1) {
			found[word] = append(found[word], mark)
		}
	}
	for word, mark := range m.words {
		if got := found[word]; len(got) != 1 || got[0] != mark {
			m.Errorf("%s was written to %s and is in %v", word, mark, got)
		}
	}
}
