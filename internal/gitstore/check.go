package gitstore

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/tree"
)

// hooksLimit is for all the times that the hooks run while the lock of the records is held once, and for each time that a
// write lets go of it for them. It counts only the time that they run, so that the rest of a write on a slow machine is
// not counted as theirs; hooks that are themselves slower than it are still refused, with the advice to try again. What
// waits for the lock of the records gives up after lockLimit, which has to be at least this and gitLimit together,
// because a git of the person may be waited for before the hooks run. It is exactly that, with no margin for what else is
// done under the lock.
var hooksLimit = 20 * time.Second

const checkFolder = "xp-check"

// Found is what a hook refuses in a file.
type Found struct {
	records.Problem
	// How many lines the file has, as LinesOf counts them, for who gave only its end.
	Lines int
}

// LinesOf does not count the empty ones at the end, which xp may have put there.
func LinesOf(text string) int { return 1 + strings.Count(strings.TrimRight(text, "\r\n"), "\n") }

// Refused says that the hooks of the records refuse a commit.
type Refused struct {
	Found []Found
	// What the hooks whose places are not known say.
	Others string
	// What is refused is in the folder already, and not in what was asked.
	ByHand bool

	// Where the paths start.
	root string
}

func (r Refused) Error() string {
	text := "the hooks of the records refuse this, so nothing was written:"
	if r.ByHand {
		text = "the hooks of the records refuse what was changed by hand, so nothing is written or sent until it is corrected in the file:"
	}
	for _, found := range r.Found {
		found.Path = filepath.Join(r.root, found.Path)
		text += "\n" + found.Error()
	}
	return strings.TrimSuffix(text+"\n"+r.Others, "\n")
}

// Unable says why the hooks could not run.
type Unable struct{ says string }

func (u Unable) Error() string { return u.says }

func couldNotRun(reason string) error {
	return Unable{"the hooks that the person accepted for the records could not run, so nothing was written: " + reason +
		"\nxp setup --only hooks writes and downloads what they need; to write without them from now on, only with the yes of the person: xp setup --only hooks --decline-hooks"}
}

const correctHooks = hooksFile + ", and run xp setup --only hooks, which asks the person about the change"

// checked is a file as a commit would leave it, and as it is before.
type checked struct {
	file          string
	before, after content
}

func (c checked) isChanged() bool {
	isFile := c.after.mode == link || strings.HasPrefix(c.after.mode, "100")
	return isFile && (c.before.mode == "" || !bytes.Equal(c.before.text, c.after.text))
}

// markdownlint-cli2 obeys the configuration in the folder of each file that it looks at, and runs the one that is a
// program; git obeys a .gitattributes, which could hide the code from gitleaks. In the code of a spike they may have come
// from another host, so the hooks see them under another name.
const asData = ".as-data"

var readBelowRoot = regexp.MustCompile(`(?i)/\.(gitattributes|markdownlint(-cli2)?\.(jsonc?|ya?ml|cjs|mjs))$`)

// check answers what the hooks correct in the files, named from the root.
func (w writer) check(files []checked) (corrected map[string][]byte, err error) {
	if files = slices.DeleteFunc(files, func(c checked) bool { return !c.isChanged() }); !w.checks || len(files) == 0 {
		return nil, nil
	}
	atRoot, err := w.rootOfHooks()
	if err != nil {
		return nil, err
	}
	asked := &question{files, atRoot}
	if w.apart != nil {
		if known, isKnown := w.apart.answerTo(asked); isKnown {
			return known.corrected, known.err
		}
		if !w.apart.isOver {
			return nil, asked
		}
	}
	return w.askHooks(asked, checkFolder, w.lock)
}

// askHooks runs the hooks over the files, and answers the text of those that they correct. It is done in a repository
// apart, so that what is refused touches neither the records nor the objects of their git, and what else is not
// committed is not seen. Its only commit has the files as they were, because some hooks look at what is new.
func (w writer) askHooks(asked *question, folder string, held *os.File) (corrected map[string][]byte, err error) {
	files := slices.Clone(asked.files)
	for n, c := range files {
		if readBelowRoot.MatchString(c.file) {
			files[n].file += asData
		}
	}
	room := writer{Store: New(w.git(folder), "", ""), lock: held, hooks: w.hooks, isThrownAway: true}
	defer func() { err = errors.Join(err, os.RemoveAll(room.root)) }()
	if err := w.furnish(room, files, asked.atRoot); err != nil {
		return nil, err
	}
	if err := room.runHooks(files); err != nil {
		return nil, err
	}
	corrected = map[string][]byte{}
	var asGiven []checked
	for _, c := range files {
		now, err := room.look(c.file)
		if err != nil {
			return nil, err
		}
		if now.mode == "" || bytes.Equal(now.text, c.after.text) {
			continue
		}
		if w.readsTheSame(c.file, c.after.text, now.text) {
			corrected[strings.TrimSuffix(c.file, asData)] = now.text
		} else {
			asGiven = append(asGiven, c)
		}
	}
	return corrected, room.checkAsGiven(asGiven)
}

// checkAsGiven is for the files whose correction is not taken: what will be committed was not there the last time.
func (w writer) checkAsGiven(files []checked) error {
	if len(files) == 0 {
		return nil
	}
	for _, c := range files {
		if err := w.place(c.file, c.after); err != nil {
			return err
		}
	}
	if err := w.stage(); err != nil {
		return err
	}
	if err := w.runHooks(files, ofMarkdown...); err != nil {
		return err
	}
	for _, c := range files {
		if now, err := w.look(c.file); err != nil || !now.is(c.after) {
			return errors.Join(err, couldNotRun("one that is not of xp setup changes in "+c.file+" what xp reads there; correct it in "+correctHooks))
		}
	}
	return nil
}

// What is at the root may be the configuration of a hook.
func (w writer) furnish(room writer, files []checked, atRoot map[string][]byte) error {
	if err := os.Mkdir(room.root, 0o700); err != nil {
		return err
	}
	if _, err := room.initialize(); err != nil {
		return err
	}
	for name, text := range atRoot {
		if err := room.place(name, content{mode: "100644", text: text}); err != nil {
			return err
		}
	}
	for _, c := range files {
		if err := room.place(c.file, c.before); err != nil {
			return err
		}
	}
	if err := room.stage(); err != nil {
		return err
	}
	if _, err := room.run(nil, "commit", "--quiet", "--allow-empty", "--message", "before"); err != nil {
		return err
	}
	for _, c := range files {
		if err := room.place(c.file, c.after); err != nil {
			return err
		}
	}
	if err := room.stage(); err != nil {
		return err
	}
	// The hooks run with what was copied, and the files at the root may have changed right before it.
	return w.refuseOtherHooks(room.Store)
}

func (w writer) place(file string, wanted content) error {
	target := w.Path(file)
	if err := os.RemoveAll(target); err != nil || wanted.mode == "" {
		return err
	}
	return errors.Join(os.MkdirAll(filepath.Dir(target), 0o700), w.create(target, target, wanted))
}

func (w writer) stage() error {
	_, err := w.run(nil, "add", "--force", "--all")
	return err
}

// The text that xp reads in a record is never lost to a correction.
func (w writer) readsTheSame(file string, before, after []byte) bool {
	inside := inProject(file)
	if records.RecordOf(inside) == "" || records.IsCode(inside) {
		return true
	}
	label, _, _ := strings.Cut(inside, "/")
	project := records.ReadProject(os.DirFS(filepath.Join(w.root, strings.TrimSuffix(file, inside))), label)
	return project.ReadsTheSame(inside, before, after)
}

// The hooks of xp setup, by what their failure means. One that a person added refuses.
var (
	searches   = []string{"gitleaks", "detect-private-key", "check-added-large-files", "check-merge-conflict", "check-illegal-windows-names"}
	ofMarkdown = []string{"end-of-file-fixer", "trailing-whitespace", "markdownlint-cli2"}
)

// runHooks ends with a time that corrects nothing, so that every search saw what is left there, however the hooks before
// it changed the files or stopped the others. What a hook of markdown only complains of passes.
func (w writer) runHooks(files []checked, skip ...string) error {
	seen, err := w.run(nil, "write-tree")
	if err != nil {
		return err
	}
	for range 10 {
		failed, err := w.runHooksOnce(skip)
		if err != nil {
			return err
		}
		isSearch := func(one failure) bool { return slices.Contains(searches, one.hook) }
		if slices.ContainsFunc(failed, isSearch) {
			// The output of the others could show what these refuse.
			return refusedBy(slices.DeleteFunc(failed, func(one failure) bool { return !isSearch(one) }), files)
		}
		// Compared as trees, what a hook puts in the index by itself counts too.
		if _, err := w.run(nil, "add", "--update"); err != nil {
			return err
		}
		was := seen
		if seen, err = w.run(nil, "write-tree"); err != nil {
			return err
		}
		if seen != was {
			continue
		}
		refused := slices.DeleteFunc(slices.Clone(failed), func(one failure) bool { return slices.Contains(ofMarkdown, one.hook) })
		if len(refused) > 0 {
			return refusedBy(refused, files)
		}
		if len(failed) == 0 {
			return nil
		}
		// With fail_fast, the hooks after one that fails did not run, and pre-commit does not say so.
		for _, one := range failed {
			skip = append(skip, one.hook)
		}
	}
	return couldNotRun("they go on changing the files, each time that they run; correct them in " + correctHooks)
}

func (w writer) runHooksOnce(skip []string) ([]failure, error) {
	ctx, stop := w.hooks.spend()
	defer stop()
	cmd := program.Command(ctx, program.PreCommit, "run", "--color=never")
	// Another write may be waiting for this one, so no network is used, and what is not downloaded yet is not here.
	const nowhere = "http://127.0.0.1:1"
	// The configuration of git of the person changes the output that a hook reads, as with a color.ui that is always. The
	// rules of gitleaks come only from the root, where the person is shown them.
	withNoRules := slices.DeleteFunc(inherited(""), func(v string) bool { return strings.HasPrefix(v, "GITLEAKS_") })
	cmd.Dir, cmd.Env = w.root, append(append(withNoRules, withNoConfiguration...),
		"SKIP="+strings.Join(skip, ","), "GIT_ALLOW_PROTOCOL=file", "GOPROXY=off",
		"http_proxy="+nowhere, "https_proxy="+nowhere, "HTTP_PROXY="+nowhere, "HTTPS_PROXY="+nowhere, "no_proxy=", "NO_PROXY=")
	tree.HandLock(cmd, w.lock)
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	err := tree.Run(cmd, tree.Kill)
	if err == nil {
		return nil, nil
	}
	if ctx.Err() != nil {
		return nil, Unable{fmt.Sprintf("the hooks did not end in the %v that they have, so nothing was written; the machine may be busy, so try again", hooksLimit)}
	}
	if _, ran := errors.AsType[*exec.ExitError](err); !ran {
		return nil, couldNotRun(err.Error() + "; pre-commit is installed as https://pre-commit.com/#install says")
	}
	failed := failuresIn(output.String())
	if len(failed) == 0 {
		return nil, couldNotRun("pre-commit says:\n" + strings.TrimSpace(output.String()))
	}
	for _, one := range failed {
		if slices.Contains(ofMarkdown, one.hook) && one.code > 1 {
			return nil, couldNotRun(one.hook + " says:\n" + one.output)
		}
	}
	return failed, nil
}

type failure struct {
	hook, output string
	code         int
}

var (
	endOfHook  = regexp.MustCompile(`(?m)^.*\.\.\..*(Passed|Skipped|Failed)\n(?:- hook id: (.+)\n(?:- duration: .+\n)?(?:- exit code: (\d+)\n)?)?`)
	leak       = regexp.MustCompile(`(?m)^Fingerprint: (.+):([^:\n]+):(\d+)$`)
	privateKey = regexp.MustCompile(`(?m)^Private key found: (.+)$`)
	largeFile  = regexp.MustCompile(`(?m)^(.+) \((\d+ KB)\) exceeds (\d+ KB)\.$`)
	keyLine    = regexp.MustCompile(`PRIVATE KEY|PuTTY-User-Key-File|OpenVPN Static key`)
	// The hook fails for every file that it is given, and names them below its entry.
	windowsNames = regexp.MustCompile(`(?s)^Illegal Windows filenames detected\n\n(.*)$`)
)

// failuresIn reads what pre-commit prints: a line for each hook and, below it, the id and the output of the one that failed, or
// that is verbose. It hands on what a hook printed as it is, and on Windows a hook in Python ends each line with CRLF.
func failuresIn(output string) []failure {
	output = strings.ReplaceAll(output, "\r\n", "\n")
	var failed []failure
	found := endOfHook.FindAllStringSubmatchIndex(output, -1)
	for n, at := range found {
		if output[at[2]:at[3]] != "Failed" || at[4] < 0 {
			continue
		}
		end := len(output)
		if n+1 < len(found) {
			end = found[n+1][0]
		}
		one := failure{hook: output[at[4]:at[5]], output: strings.TrimSpace(output[at[1]:end])}
		if at[6] >= 0 {
			one.code, _ = strconv.Atoi(output[at[6]:at[7]])
		}
		failed = append(failed, one)
	}
	return failed
}

func refusedBy(failed []failure, files []checked) error {
	texts := map[string]string{}
	for _, c := range files {
		texts[c.file] = string(c.after.text)
	}
	var refused Refused
	var others []string
	for _, one := range failed {
		problems := one.problems(texts)
		for _, problem := range problems {
			lines := LinesOf(texts[problem.Path])
			problem.Path = strings.TrimSuffix(problem.Path, asData)
			refused.Found = append(refused.Found, Found{Problem: problem, Lines: lines})
		}
		if len(problems) == 0 {
			others = append(others, fmt.Sprintf("the hook %s says:\n%s", one.hook, one.output))
		}
	}
	refused.Others = strings.ReplaceAll(strings.Join(others, "\n"), asData, "")
	return refused
}

// problems never repeats the line of a file, because a secret that a hook hides in it may be beside one that it does not.
func (f failure) problems(texts map[string]string) []records.Problem {
	var found []records.Problem
	switch f.hook {
	case "gitleaks":
		for _, at := range leak.FindAllStringSubmatch(f.output, -1) {
			line, _ := strconv.Atoi(at[3])
			found = append(found, records.Problem{Path: at[1], Line: line, Text: "this line has a secret (gitleaks, rule " + at[2] +
				"); take it out; only when the person says that it is none, write gitleaks:allow in the line"})
		}
	case "detect-private-key":
		for _, at := range privateKey.FindAllStringSubmatch(f.output, -1) {
			problem := records.Problem{Path: at[1], Text: "this is a private key (detect-private-key); take it out; " +
				"only when the person says that it is none, add the file to an exclude of that hook in " + correctHooks}
			if key := keyLine.FindStringIndex(texts[at[1]]); key != nil {
				problem.Line = 1 + strings.Count(texts[at[1]][:key[0]], "\n")
			}
			found = append(found, problem)
		}
	case "check-illegal-windows-names":
		if at := windowsNames.FindStringSubmatch(f.output); at != nil {
			for file := range strings.Lines(at[1]) {
				if file = strings.TrimSuffix(file, "\n"); file != "" {
					found = append(found, records.Problem{Path: file, Text: "Windows cannot have this name (check-illegal-windows-names); rename it"})
				}
			}
		}
	case "check-added-large-files":
		for _, at := range largeFile.FindAllStringSubmatch(f.output, -1) {
			found = append(found, records.Problem{Path: at[1], Text: "the file has " + at[2] + ", more than the " + at[3] +
				" that check-added-large-files accepts; keep it out of the records"})
		}
	}
	return found
}

// checkChange puts in the change what the hooks correct.
func (w writer) checkChange(change Change, seen map[string][]byte) error {
	files := make([]checked, len(change.Files))
	for n, file := range change.Files {
		files[n] = checked{file: w.fromRoot(file.Path), after: content{mode: "100644", text: file.Content}}
		if before, existed := seen[change.sourceOf(file.Path)]; existed {
			files[n].before = content{mode: "100644", text: before}
		}
	}
	corrected, err := w.check(files)
	if err != nil {
		refused, isRefused := errors.AsType[Refused](err)
		if !isRefused {
			return err
		}
		refused.root = w.Path()
		for n, found := range refused.Found {
			refused.Found[n].Path = strings.TrimPrefix(found.Path, w.folder+"/")
		}
		return refused
	}
	for n, file := range change.Files {
		if text, isCorrected := corrected[w.fromRoot(file.Path)]; isCorrected {
			change.Files[n].Content = text
		}
	}
	return nil
}

func (w writer) fromRoot(file string) string { return filepath.ToSlash(filepath.Join(w.folder, file)) }

// checkByHand looks at files that are in the folder and will be committed, and corrects them there. The commits have them
// as they were, and the last one that has a file counts. It answers what the hooks let into the commit.
func (w writer) checkByHand(files []string, commits ...string) (map[string]content, error) {
	if !w.checks {
		return nil, nil
	}
	held := entries{}
	for _, commit := range commits {
		known, err := w.ask("rev-parse", "--verify", "--quiet", commit)
		if err != nil {
			return nil, err
		}
		of, err := w.entriesOf(known)
		if err != nil {
			return nil, err
		}
		maps.Copy(held, of)
	}
	root := w.whole()
	all := make([]checked, len(files))
	versions := make([]string, len(files))
	for n, file := range files {
		all[n].file = w.fromRoot(file)
		versions[n] = held[all[n].file]
		// Git holds only the commit of that repository, and what the hooks did not see goes in no commit.
		if strings.HasPrefix(versions[n], submodule) {
			return nil, fmt.Errorf("%s is a git repository inside the records, and it changed or is gone; the hooks cannot look into it, "+
				"so nothing was written; commit what changed inside it, and then the folder itself with git in %s, or restore it as it was, and try again",
				root.Path(all[n].file), w.root)
		}
		after, err := root.look(all[n].file)
		if err != nil {
			return nil, err
		}
		all[n].after = after
	}
	texts, err := w.textsOf(versions...)
	if err != nil {
		return nil, err
	}
	for n := range all {
		mode, _, _ := strings.Cut(versions[n], " ")
		all[n].before = content{mode: mode, text: texts[n]}
	}
	corrected, err := w.check(withoutMoved(all))
	if err != nil {
		if refused, isRefused := errors.AsType[Refused](err); isRefused {
			refused.ByHand, refused.root = true, w.root
			return nil, refused
		}
		return nil, err
	}
	return root.correct(all, corrected)
}

func withoutMoved(files []checked) []checked {
	return slices.DeleteFunc(slices.Clone(files), func(c checked) bool {
		return c.before.mode == "" && slices.ContainsFunc(files, func(other checked) bool {
			return other.after.mode == "" && other.before.is(c.after)
		})
	})
}

// What a person saved while the hooks ran stays as it is, and goes through them in the next write.
func (w writer) correct(files []checked, corrected map[string][]byte) (map[string]content, error) {
	seen := map[string]content{}
	for _, c := range files {
		seen[c.file] = c.after
		if text, isCorrected := corrected[c.file]; isCorrected {
			seen[c.file] = content{mode: c.after.mode, text: text}
			if err := unlessChanged(w.put(c.file, c.after, seen[c.file])); err != nil {
				return nil, err
			}
		}
	}
	return seen, nil
}
