package gitstore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/lock"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/system"
	"github.com/br-arruda/xp-mcp-server/internal/tree"
)

// They would lead git to another repository, or leave it waiting for an answer.
var notInherited = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
	"GIT_NAMESPACE", "GIT_PREFIX", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS", "GIT_SHALLOW_FILE", "GIT_LITERAL_PATHSPECS",
	"GIT_TERMINAL_PROMPT", "GIT_ASKPASS", "SSH_ASKPASS", "SSH_ASKPASS_REQUIRE", "GCM_INTERACTIVE", "LC_ALL",
}

func ofThePerson() []string {
	return slices.DeleteFunc(os.Environ(), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		return slices.Contains(notInherited, name)
	})
}

func (s Store) overNetwork(remote *allowance, args ...string) error {
	_, err := s.askOverNetwork(remote, args...)
	return err
}

// askOverNetwork runs git with the configuration of the person, where the credentials and the way to the
// remote are, and with nobody to answer a question.
func (s Store) askOverNetwork(remote *allowance, args ...string) (string, error) {
	if remote.denied != nil {
		return "", remote.denied
	}
	variables := append(ofThePerson(), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS=",
		"SSH_ASKPASS_REQUIRE=never", "GCM_INTERACTIVE=never", "GIT_DIR="+s.git(), "GIT_WORK_TREE="+s.root)
	if ssh := s.sshWithoutQuestions(variables); ssh != "" {
		variables = append(variables, "GIT_SSH_COMMAND="+ssh)
	}
	ctx, stop := remote.spend()
	defer stop()
	return s.reach(ctx, variables, args)
}

func (s Store) reach(ctx context.Context, variables, args []string) (string, error) {
	settings := []string{"-c", "core.hooksPath=" + os.DevNull, "-c", "gc.auto=0", "-c", "maintenance.auto=false"}
	cmd := program.Command(ctx, "git", slices.Concat(settings, waitingForTheDisk(), args)...)
	cmd.Dir, cmd.Env = s.root, variables
	answer, err := runUnder(tree.AskThenKill, cmd, args[0])
	if ctx.Err() != nil {
		return "", errNoAnswer
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		return answer, nil
	}
	return answer, err
}

var errNoAnswer = errors.New("the remote did not answer in time")

// The options go after the command of the person, so that what it says is kept.
func (s Store) sshWithoutQuestions(variables []string) string {
	command := strings.TrimSpace(os.Getenv("GIT_SSH_COMMAND"))
	if command == "" {
		command, _ = s.configured("core.sshCommand", variables)
	}
	if given := os.Getenv("GIT_SSH"); command == "" && given != "" {
		return s.sshOfGitSSH(given, variables)
	}
	if command == "" {
		command = "ssh"
	}
	program, read := firstWordForSh(command)
	if !read {
		return command
	}
	return command + s.optionsWithNoQuestion(program, variables)
}

func (s Store) configured(key string, variables []string) (string, bool) {
	cmd := program.Command(context.Background(), "git", "config", "--get", key)
	cmd.Dir, cmd.Env = s.root, variables
	given, err := runCommand(cmd, "config")
	return strings.TrimSpace(given), err == nil
}

// sshOfGitSSH gives the program of GIT_SSH its options through the command that git prefers to it. Only on Windows:
// elsewhere what xp starts under a limit has no terminal, so a program that would ask fails there all the same, while
// on Windows it would wait at a console that nobody sees until the limit. sh takes / where Windows takes \.
func (s Store) sshOfGitSSH(program string, variables []string) string {
	if !system.Windows() {
		return ""
	}
	options := s.optionsWithNoQuestion(program, variables)
	if options == "" {
		return ""
	}
	path := strings.ReplaceAll(program, `\`, "/")
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'" + options
}

// optionsWithNoQuestion answers what keeps the program from asking. They go to the program itself, so an ssh is told by
// its name whatever variant git takes it for; the variant only says which other program is a plink, as git reads it. Of
// tortoiseplink git asks it itself, and a program that xp does not know of is left as it is.
func (s Store) optionsWithNoQuestion(program string, variables []string) string {
	name := system.ProgramName(program)
	switch {
	case name == "ssh":
		return " -o BatchMode=yes"
	case !system.Windows():
		return ""
	}
	if variant, given := s.sshVariant(variables); given {
		name = variant
	}
	if name == "plink" || name == "putty" {
		return " -batch"
	}
	return ""
}

// sshVariant answers the variant that the person names, as git reads it.
func (s Store) sshVariant(variables []string) (string, bool) {
	named, given := os.LookupEnv("GIT_SSH_VARIANT")
	if !given {
		named, given = s.configured("ssh.variant", variables)
	}
	return named, given && named != "auto"
}

// firstWordForSh answers the program that sh starts for the command, as git hands the command to sh; a command
// that sh could not read, also after its first word, is not read.
func firstWordForSh(command string) (string, bool) {
	var word strings.Builder
	first, ended := "", false
	quote, escaped, started := rune(0), false, false
	for _, char := range command {
		started = started || !strings.ContainsRune(" \t\n", char) || quote != 0 || escaped
		switch {
		case escaped:
			if quote == '"' && !strings.ContainsRune("$`\"\\\n", char) {
				word.WriteRune('\\')
			}
			if char != '\n' {
				word.WriteRune(char)
			}
			escaped = false
		case quote == '\'' && char != '\'':
			word.WriteRune(char)
		case char == '\\':
			escaped = true
		case char == quote:
			quote = 0
		case quote == 0 && (char == '"' || char == '\''):
			quote = char
		case quote == 0 && (char == ' ' || char == '\t' || char == '\n'):
			if started && !ended {
				first, ended = word.String(), true
			}
		default:
			word.WriteRune(char)
		}
	}
	if !ended {
		first = word.String()
	}
	return first, quote == 0 && !escaped
}

// fetch brings what is new, and never forces: when the history of the remote was rewritten, the
// branch that says where it was stays, and nothing is joined with it.
func (s Store) fetch(remote *allowance, at position) error {
	at, err := s.onBranchOfRemote(remote, at)
	if err != nil {
		return err
	}
	// The git of a command that was killed, or of a person, may bring the same at the same time.
	for range 3 {
		if err = s.overNetwork(remote, "fetch", "--no-tags", "--no-prune", "--no-recurse-submodules", "--no-write-fetch-head", "--refmap=",
			"origin", "refs/heads/"+at.branch+":"+at.tracking()); !metAnotherGit(err) {
			break
		}
	}
	failure, failed := errors.AsType[gitFailure](err)
	switch {
	case failed && strings.Contains(failure.message, "couldn't find remote ref"):
		if at.tip == "" && at.known == "" {
			return nil
		}
		return stuck{fmt.Errorf("the remote has no longer the branch %s, which this host had already received or sent, so xp neither joins nor sends; "+
			"if it was emptied on purpose, put there what this host has, with git push origin %s in %s, and run xp sync", at.branch, at.branch, s.root)}
	case failed && strings.Contains(failure.message, "non-fast-forward"):
		return s.rewritten(at)
	}
	return err
}

func (s Store) rewritten(at position) error {
	return stuck{fmt.Errorf("the history of the remote was rewritten, and commits that this host had already received or sent are no longer in it, "+
		"so xp neither joins nor sends; choose in %[1]s, after git fetch origin: to take what the remote has, git reset --keep origin/%[2]s, which takes the commits that only "+
		"this host has out of the branch; to put back what this host has, git push --force origin %[2]s; to keep both, "+
		"git merge --allow-unrelated-histories origin/%[2]s and git push origin %[2]s; and then run xp sync", s.root, at.branch)}
}

// refuseRewritten holds before each join and each push. It goes by what xp itself received or sent, kept
// in a reference of its own, because a person who fetches moves the branch that says where the remote
// is. What this host dropped counts no more, and what it already joined is for the person to send; but a
// remote that was only taken back has nothing to join, and xp would put there again what was taken out.
func (w writer) refuseRewritten(at position) error {
	if at.known == "" || at.tip == "" || at.head == "" || at.known == at.tip {
		return nil
	}
	received, err := w.ask("merge-base", "--all", at.known, at.head)
	if err != nil {
		return err
	}
	dropped, err := w.count(at.tip, strings.Fields(received)...)
	if err != nil || dropped == 0 {
		return err
	}
	joined, err := w.isInside(at.tip, at.head)
	if err != nil {
		return err
	}
	takenBack, err := w.isInside(at.tip, at.known)
	if err != nil || joined && !takenBack {
		return err
	}
	return w.rewritten(at)
}

var errRemoteIsAhead = errors.New("the remote has what this host has not")

// push says where the remote is expected to be, so that one that was rewound is not taken for one that
// waits for these commits. The lease would force, so what is sent must have in it what is there.
func (s Store) push(remote *allowance, at position) error {
	branch := "refs/heads/" + at.branch
	err := s.overNetwork(remote, "push", "--porcelain", "--no-verify", "--no-signed", "--no-follow-tags", "--recurse-submodules=no",
		"--force-with-lease="+branch+":"+at.tip, "origin", at.head+":"+branch)
	if failure, failed := errors.AsType[gitFailure](err); metAnotherGit(err) || failed && strings.Contains(failure.message, "[rejected]") {
		return errRemoteIsAhead
	}
	return err
}

func metAnotherGit(err error) bool {
	failure, failed := errors.AsType[gitFailure](err)
	return failed && slices.ContainsFunc([]string{"cannot lock ref", "failed to update ref", "incorrect old value"}, func(says string) bool {
		return strings.Contains(failure.message, says)
	})
}

var (
	userInAddress  = regexp.MustCompile(`://\S*@`)
	queryOfAddress = regexp.MustCompile(`\?[^\s']+`)
	ofNoUse        = regexp.MustCompile(`(?i)^(warning|hint|from |to |done$|error: failed to push|[^!].* -> )`)
)

// said answers the first line that says why, without the credentials that the address may have.
func (s Store) said(err error) string {
	text := err.Error()
	if failure, failed := errors.AsType[gitFailure](err); failed {
		text = failure.message
		for line := range strings.Lines(failure.message) {
			line = strings.TrimSpace(line)
			if line != "" && !ofNoUse.MatchString(line) {
				text = line
				break
			}
		}
	}
	for _, prefix := range []string{"fatal: ", "error: ", "remote: ", "! "} {
		text = strings.TrimPrefix(text, prefix)
	}
	for _, secret := range s.secrets() {
		text = strings.ReplaceAll(text, secret, "...")
	}
	// The configuration of the person may put another address in the place of the one of xp.
	text = userInAddress.ReplaceAllString(text, "://")
	text = queryOfAddress.ReplaceAllString(text, "?...")
	return strings.TrimRight(strings.Join(strings.Fields(text), " "), ".")
}

// Git may take an address apart in another place than the person meant, and say a piece of it.
func (s Store) secrets() []string {
	var pieces []string
	_, rest, _ := strings.Cut(s.remote, "://")
	if last := strings.LastIndex(rest, "@"); last > 0 {
		pieces = append(pieces, rest[:last])
		pieces = append(pieces, strings.FieldsFunc(rest[:last], func(r rune) bool { return strings.ContainsRune(":/@?#", r) })...)
	}
	_, query, _ := strings.Cut(s.remote, "?")
	for part := range strings.SplitSeq(query, "&") {
		pieces = append(pieces, part[strings.Index(part, "=")+1:])
	}
	var secrets []string
	for _, piece := range pieces {
		decoded, _ := url.PathUnescape(piece)
		for _, secret := range []string{piece, decoded} {
			// One that is shorter is in too many words.
			if len(secret) > 3 {
				secrets = append(secrets, secret)
			}
		}
	}
	// One may be a part of another, which would then be left in half.
	slices.SortFunc(secrets, func(a, b string) int { return len(b) - len(a) })
	return secrets
}

// Commit is one that a person can go and look at; URL is empty when no web address of it is known.
type Commit struct {
	SHA string `json:"commit"`
	URL string `json:"url,omitempty"`
}

var sshAddress = regexp.MustCompile(`^(?:ssh://(?:[^@/]+@)?([^:/@]+)(?::\d+)?/+|(?:[^@/:]+@)?([^:/@]+):/*)([^/].*)$`)

// The host and the port of ssh do not tell the web address, except where they are known.
var commitPaths = map[string]string{"github.com": "/commit/", "gitlab.com": "/-/commit/", "bitbucket.org": "/commits/"}

// WebAddress answers where the commit of a remote is shown, or nothing when no web address of it is known.
func WebAddress(remote, sha string) string {
	host, repository := "", ""
	if strings.HasPrefix(remote, "https://") {
		address, err := url.Parse(remote)
		if err != nil || address.RawQuery != "" || address.Fragment != "" {
			return ""
		}
		host, repository = address.Host, address.EscapedPath()
	} else if found := sshAddress.FindStringSubmatch(remote); found != nil {
		host, repository = found[1]+found[2], found[3]
		if commitPaths[host] == "" {
			return ""
		}
	}
	repository = strings.TrimSuffix(strings.Trim(repository, "/"), ".git")
	// An @ here is of credentials that were not written as an address needs.
	if host == "" || repository == "" || strings.ContainsFunc(repository, unicode.IsControl) || strings.ContainsAny(repository, "@ ") || strings.Contains(repository, "%40") {
		return ""
	}
	middle := commitPaths[host]
	if middle == "" {
		middle = "/commit/"
	}
	return "https://" + host + "/" + repository + middle + sha
}

// networkLock keeps the network step for one command at a time. One that finds it taken goes on, and
// what it wrote goes with the other, or with the next; only who asked for the step waits for it, as long
// as for the lock of the records.
func (s Store) networkLock(wait bool) (*os.File, error) {
	if err := os.MkdirAll(s.git(), 0o700); err != nil {
		return nil, inuse.Refused(s.git(), err)
	}
	file, err := os.OpenFile(filepath.Join(s.git(), networkFile), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	for deadline := time.Now().Add(lockLimit); ; {
		err := lock.Try(file, lock.Alone)
		if err == nil {
			return file, nil
		}
		if !errors.Is(err, lock.ErrHeld) {
			return nil, errors.Join(err, file.Close())
		}
		if !wait || time.Now().After(deadline) {
			return nil, errors.Join(errBusy, file.Close())
		}
		time.Sleep(retryTime)
	}
}

var (
	errBusy    = errors.New("another command of xp is at work with the remote now")
	errWriting = errors.New("another command of xp is writing in the records now")
)

func isBinary(content []byte) bool { return bytes.IndexByte(content, 0) >= 0 }
