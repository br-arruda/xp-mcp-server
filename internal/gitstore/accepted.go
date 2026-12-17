package gitstore

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"unicode"
)

// The configuration that the person accepted, and the last one that they were shown. They are in the folder of git, so
// no other host brings them.
const (
	acceptedHooks = "xp-hooks"
	shownHooks    = "xp-hooks-shown"
)

// OtherHooks says that the configuration of the hooks is not the one that the person accepted on this host.
type OtherHooks struct{ file string }

func (o OtherHooks) Error() string {
	return "the hooks of the records in " + o.file + " are not the ones that the person accepted on this machine, as the file came to be another by a sync or by hand, " +
		"so xp runs none of them and writes nothing; run xp setup, which shows what changed and asks: the person decides, and nobody accepts for them"
}

// RefuseOtherHooks refuses nothing when the hooks are not accepted or have no configuration, since then none runs.
func (s Store) RefuseOtherHooks() error { return s.refuseOtherHooks(s.HooksFile()) }

func (s Store) refuseOtherHooks(file string) error {
	if !s.checks {
		return nil
	}
	now, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	accepted, err := os.ReadFile(s.git(acceptedHooks))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err != nil || !bytes.Equal(now, accepted) {
		return OtherHooks{s.HooksFile()}
	}
	return nil
}

// Shown is the configuration of the hooks as the person is asked about it.
type Shown struct {
	// What is different from the one that they accepted, or else from the one that xp writes.
	Changes string
	// It had been shown before, or nothing is different.
	IsKnown bool

	text []byte
}

func (s Store) ShowHooks() (Shown, error) {
	now, err := os.ReadFile(s.HooksFile())
	if err != nil {
		return Shown{}, err
	}
	base, err := os.ReadFile(s.git(acceptedHooks))
	if errors.Is(err, fs.ErrNotExist) {
		base, err = []byte(defaultHooks), nil
	}
	if err != nil {
		return Shown{}, err
	}
	if bytes.Equal(now, base) {
		return Shown{text: now, IsKnown: true}, nil
	}
	before, err := os.ReadFile(s.git(shownHooks))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Shown{}, err
	}
	if err := os.WriteFile(s.git(shownHooks), now, 0o600); err != nil {
		return Shown{}, err
	}
	// The attributes of the repository could have git say only that the files differ.
	_, err = s.unlocked().run(base, "diff", "--no-index", "--text", "--no-color", "--no-ext-diff", "--no-textconv", "--", "-", s.git(shownHooks))
	different, isDifferent := errors.AsType[gitFailure](err)
	if !isDifferent || different.code != 1 {
		return Shown{}, err
	}
	_, changes, _ := strings.Cut(different.output, "\n@@")
	return Shown{text: now, Changes: printable("@@" + changes), IsKnown: bytes.Equal(before, now)}, nil
}

// printable shows what a terminal would obey, or would not show, in place of giving it to one.
func printable(text string) string {
	var safe strings.Builder
	for _, r := range text {
		if r == '\n' || r == '\t' || unicode.IsPrint(r) {
			safe.WriteRune(r)
		} else {
			safe.WriteString(strings.Trim(strconv.QuoteRune(r), "'"))
		}
	}
	return safe.String()
}

// AcceptHooks downloads what was shown, has git run it at each commit of the person, unless their git looks for the
// hooks elsewhere, and keeps that it was accepted. The download comes first, so that a failure of the network leaves
// no hook that would stop the commits of the person.
func (s Store) AcceptHooks(shown Shown) error {
	// The person took their time to answer, and a sync may have brought another.
	if now, err := os.ReadFile(s.HooksFile()); err != nil || !bytes.Equal(now, shown.text) {
		return errors.Join(err, errors.New(hooksFile+" changed after it was shown"))
	}
	if err := s.DownloadHooks(); err != nil {
		return err
	}
	elsewhere, err := s.HooksElsewhere()
	if err != nil {
		return err
	}
	if elsewhere == "" {
		if err := s.preCommit("install"); err != nil {
			return err
		}
	}
	return os.WriteFile(s.git(acceptedHooks), shown.text, 0o600)
}
