package gittest

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// Secret is what the gitleaks of FalsePreCommit finds, in a line where nothing allows it.
const Secret = "sesame-" + "1234"

// FalsePreCommit puts first in the PATH one that does, as the real one prints it, what the hooks of the records do: it
// refuses Secret, a private key, a new file of more than 500 KB and a name that Windows cannot have, takes the spaces from the end of a line of markdown,
// and only complains of a COMPLAINT. Of the hooks that are not of xp, the first takes out TIDY and another refuses
// FOREIGN. It obeys SKIP, fail_fast and verbose, and the configuration of git, as the real one, and finds no Secret
// with one of gitleaks in the environment. With a file named broken in the folder answered nothing can run. Each call is a line of the file calls, with the files that it looked at, and so
// is each configuration of markdownlint beside one of them, which the real one would obey.
func FalsePreCommit(t *testing.T) (folder string) {
	t.Helper()
	folder = t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "calls"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	standin.Program(t, filepath.Join(folder, "pre-commit"), func(call *standin.Call) standin.Then {
		defer afterARun()
		return standin.Exit((&falsePreCommit{Call: call, folder: folder}).run())
	})
	t.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))
	return folder
}

// DuringTheHooks does the play in each run of the FalsePreCommit of the folder, after it noted its call and before
// its hooks, as what a person or another program does meanwhile.
func DuringTheHooks(t *testing.T, folder string, play func(call *standin.Call)) {
	t.Helper()
	meanwhile.Store(folder, play)
	t.Cleanup(func() { meanwhile.Delete(folder) })
}

// A test stands here, where a run of the false pre-commit ended: its play goes on after the program was killed.
var afterARun = func() {}

var (
	meanwhile sync.Map
	// noting keeps whole each line of the calls, which two runs at one time may write.
	noting sync.Mutex
)

// NoteHookCall adds a line to what HookCalls answers.
func NoteHookCall(folder, line string) error {
	noting.Lock()
	defer noting.Unlock()
	calls, err := os.OpenFile(filepath.Join(folder, "calls"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = calls.WriteString(line + "\n")
	return errors.Join(err, calls.Close())
}

type falsePreCommit struct {
	*standin.Call
	folder string
	// configuration is the .pre-commit-config.yaml of the folder where it runs.
	configuration string
	staged        []string
	failed        bool
}

func (p *falsePreCommit) run() (status int) {
	if command := strings.Join(p.Args[:min(1, len(p.Args))], ""); command != "run" {
		return p.unless(NoteHookCall(p.folder, command))
	}
	if exists(filepath.Join(p.folder, "broken")) {
		p.Say("An unexpected error has occurred: no network\n")
		return 3
	}
	configuration, err := os.ReadFile(p.in(".pre-commit-config.yaml"))
	if err != nil {
		p.Say("An error has occurred: no configuration\n")
		return 1
	}
	p.configuration = string(configuration)
	p.staged = p.filesInDiff("--diff-filter=d")
	// The play goes on after its program was killed, which would have noted no call and done nothing more.
	if p.Gone() {
		return 1
	}
	if err := NoteHookCall(p.folder, "run "+strings.Join(p.staged, " ")); err != nil {
		return p.unless(err)
	}
	if play, told := meanwhile.Load(p.folder); told {
		play.(func(*standin.Call))(p.Call)
	}
	hooks := []struct {
		id    string
		finds func() string
	}{
		{"tidy-of-the-person", func() string {
			return p.rewrite(p.staged, func(line string) string { return strings.Replace(line, "TIDY", "", 1) })
		}},
		{"markdownlint-cli2", p.complain},
		{"gitleaks", p.gitleaks},
		{"detect-private-key", func() string { return p.lastWith(regexp.MustCompile("BEGIN.*PRIVATE KEY"), "Private key found: %s") }},
		{"check-added-large-files", p.large},
		{"check-illegal-windows-names", p.windowsNames},
		{"of-the-person", func() string { return p.lastWith(regexp.MustCompile("FOREIGN"), "%s is foreign") }},
		{"trailing-whitespace", func() string {
			return p.rewrite(slices.DeleteFunc(slices.Clone(p.staged), func(file string) bool { return !strings.HasSuffix(file, ".md") }),
				func(line string) string { return strings.TrimRight(line, " ") })
		}},
		{"markdownlint-cli2", p.complain},
	}
	for at, hook := range hooks {
		if at == 1 && !strings.Contains(p.configuration, "complaints: first") {
			continue
		}
		// What was killed at its limit goes no further.
		if p.Gone() || p.hook(hook.id, hook.finds) {
			return 1
		}
	}
	if p.failed {
		return 1
	}
	return 0
}

// unless ends well, or says why the stand-in could not do its part.
func (p *falsePreCommit) unless(err error) (status int) {
	if err == nil {
		return 0
	}
	p.Complain("the false pre-commit: " + err.Error() + "\n")
	return 97
}

func (p *falsePreCommit) in(file string) string { return filepath.Join(p.Dir, file) }

// filesInDiff asks git where pre-commit runs, with its environment: the index is the one of xp.
func (p *falsePreCommit) filesInDiff(filter string) []string {
	said, err := p.Run("git", "diff", "--cached", "--name-only", "--no-renames", "-z", filter)
	if err != nil {
		p.Complain("the false pre-commit: git diff " + filter + ": " + err.Error() + "\n")
	}
	return strings.FieldsFunc(said, func(r rune) bool { return r == 0 })
}

// hook runs one hook as pre-commit shows it, and says whether all ends there.
func (p *falsePreCommit) hook(id string, finds func() string) (ends bool) {
	if strings.Contains(","+p.Getenv("SKIP")+",", ","+id+",") {
		p.Say(id + "...Skipped\n")
		return false
	}
	found := finds()
	switch {
	case found != "":
		p.failed = true
		p.Say(id + "...Failed\n- hook id: " + id + "\n- exit code: 1\n\n" + found + "\n\n")
		return strings.Contains(p.configuration, "fail_fast: true")
	case strings.Contains(p.configuration, "verbose: true"):
		p.Say(id + "...Passed\n- hook id: " + id + "\n- duration: 0.01s\n")
	default:
		p.Say(id + "...Passed\n")
	}
	return false
}

// rewrite changes each line of the files, and answers what a hook that fixes says of the last one that it changed.
func (p *falsePreCommit) rewrite(files []string, fixed func(line string) string) (found string) {
	for _, file := range files {
		content, err := os.ReadFile(p.in(file))
		if err != nil {
			continue
		}
		lines := strings.Split(string(content), "\n")
		for at, line := range lines {
			lines[at] = fixed(line)
		}
		if after := strings.Join(lines, "\n"); after != string(content) && os.WriteFile(p.in(file), []byte(after), 0o600) == nil {
			found = "Fixing " + file
		}
	}
	return found
}

// lastWith answers the message for the last of the files that has a line as the pattern.
func (p *falsePreCommit) lastWith(pattern *regexp.Regexp, message string) (found string) {
	for _, file := range p.staged {
		if content, err := os.ReadFile(p.in(file)); err == nil && pattern.Match(content) {
			found = fmt.Sprintf(message, file)
		}
	}
	return found
}

func (p *falsePreCommit) gitleaks() (found string) {
	if p.Getenv("GITLEAKS_CONFIG")+p.Getenv("GITLEAKS_CONFIG_TOML") != "" {
		return ""
	}
	leaks := func(line string) bool {
		return strings.Contains(line, Secret) && !strings.Contains(line, "gitleaks:allow")
	}
	for _, file := range p.staged {
		diff, _ := p.Run("git", "diff", "--cached", "-U0", "--", file)
		var added []string
		for line := range strings.Lines(diff) {
			if strings.HasPrefix(line, "+") && leaks(line) {
				added = append(added, strings.TrimSuffix(line, "\n"))
			}
		}
		if len(added) == 0 {
			continue
		}
		at := ""
		content, _ := os.ReadFile(p.in(file))
		for number, line := range strings.Split(string(content), "\n") {
			if leaks(line) {
				at = strconv.Itoa(number + 1)
				break
			}
		}
		found += "\nFinding:     " + strings.Join(added, "\n") + "\nFingerprint: " + file + ":false-rule:" + at
	}
	return found
}

func (p *falsePreCommit) large() (found string) {
	for _, file := range p.filesInDiff("--diff-filter=A") {
		if info, err := os.Stat(p.in(file)); err == nil && info.Size()/1024 > 500 {
			found = fmt.Sprintf("%s (%d KB) exceeds 500 KB.", file, info.Size()/1024)
		}
	}
	return found
}

// The pattern is the one of the hook in pre-commit-hooks v6.0.0.
var illegalOnWindows = regexp.MustCompile(`(?i)((^|/)(CON|PRN|AUX|NUL|COM[\d¹²³]|LPT[\d¹²³])(\.|/|$)|[<>:"\\|?*\x00-\x1F]|/[^/]*[\.\s]/|[^/]*[\.\s]$)`)

func (p *falsePreCommit) windowsNames() (found string) {
	var illegal []string
	for _, file := range p.staged {
		if illegalOnWindows.MatchString(file) {
			illegal = append(illegal, file)
		}
	}
	if len(illegal) == 0 {
		return ""
	}
	return "Illegal Windows filenames detected\n\n" + strings.Join(illegal, "\n")
}

func (p *falsePreCommit) complain() (found string) {
	for _, file := range p.staged {
		for _, end := range []string{".jsonc", ".json", ".yaml", ".yml", ".cjs", ".mjs", "-cli2.jsonc", "-cli2.yaml", "-cli2.cjs", "-cli2.mjs"} {
			configuration := path.Dir(file) + "/.markdownlint" + end
			if info, err := os.Stat(p.in(configuration)); err == nil && info.Mode().IsRegular() {
				_ = NoteHookCall(p.folder, "read "+configuration)
			}
		}
	}
	return p.lastWith(regexp.MustCompile("COMPLAINT"), "%s complains")
}

// AcceptHooks makes the host of IsolateFromTheUser one where the hooks of the records were accepted.
func AcceptHooks(t *testing.T) (preCommit string) {
	t.Helper()
	home := Home()
	config := filepath.Join(home, ".config", "xp", "config.toml")
	content, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	WriteFile(t, config, strings.Replace(string(content), "\"~/.local/share/xp/acme\" = false", "\"~/.local/share/xp/acme\" = true", 1))
	root := filepath.Join(home, ".local", "share", "xp", "acme")
	if hooks := filepath.Join(root, ".pre-commit-config.yaml"); !exists(hooks) {
		WriteFile(t, hooks, "repos: []\n")
	}
	AcceptHooksAsTheyAre(t, root)
	return FalsePreCommit(t)
}

func exists(file string) bool {
	_, err := os.Stat(file)
	return err == nil
}

// AcceptHooksAsTheyAre leaves in the repository of the records what the yes of the person to its hooks leaves.
func AcceptHooksAsTheyAre(t *testing.T, root string) {
	t.Helper()
	accepted := filepath.Join(root, ".git", "xp-hooks")
	if err := os.RemoveAll(accepted); err != nil {
		t.Fatal(err)
	}
	for name := range strings.SplitSeq(Git(t, root, "ls-files", "-z")+".pre-commit-config.yaml\x00.markdownlint.yaml", "\x00") {
		content, err := os.ReadFile(filepath.Join(root, name))
		if err == nil && !strings.Contains(name, "/") && name != ".gitignore" && name != records.ModelFile {
			WriteFile(t, filepath.Join(accepted, name), string(content))
		}
	}
}

// HookCalls answers the calls of FalsePreCommit since the last time.
func HookCalls(t *testing.T, folder string) []string {
	t.Helper()
	calls := filepath.Join(folder, "calls")
	content, err := os.ReadFile(calls)
	if err = errors.Join(err, os.WriteFile(calls, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	return strings.FieldsFunc(string(content), func(r rune) bool { return r == '\n' })
}
