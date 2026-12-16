package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/program"
)

const draftNote = "What is in the editor is a file of .drafts, in the folder of the records, until it is written."

// The text the person saved is kept in its file whenever it is not written, so that it is never lost.
func inEditor(opened []byte, draft func() (*os.File, error), named, otherwise string, stdout io.Writer,
	write func(saved []byte) (printed func() error, err error)) error {
	if os.Getenv("EDITOR") == "" {
		return errors.New("there is no editor to open; set EDITOR, or " + otherwise)
	}
	if err := settle("sh"); err != nil {
		return err
	}
	if err := program.Find("sh").Err(); err != nil {
		return fmt.Errorf("the editor cannot be opened: %w", err)
	}
	file, err := draft()
	if err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	text, refused := opened, error(nil)
	for {
		saved, err := openInEditor(file.Name(), text, refused, named, stdout)
		switch {
		case errors.Is(err, errFileGone) && refused == nil:
			return fmt.Errorf("%w\nNothing was written", err)
		case errors.Is(err, errFileGone):
			// The text that was refused has no other copy.
			if failed := os.WriteFile(file.Name(), text, 0o600); failed != nil {
				return errors.Join(err, failed)
			}
			return keptText(err, file.Name())
		case err != nil:
			return keptText(err, file.Name())
		case bytes.Equal(saved, opened):
			if err := os.Remove(file.Name()); err != nil {
				return err
			}
			_, err = fmt.Fprintf(stdout, "Nothing changed in %s; nothing was written.\n", named)
			return err
		case refused != nil && bytes.Equal(saved, text):
			return keptText(refused, file.Name())
		}
		printed, err := write(saved)
		if err == nil {
			if err := os.Remove(file.Name()); err != nil {
				return err
			}
			return printed()
		}
		if _, corrects := errors.AsType[core.NotAccepted](err); !corrects || !canAsk() {
			return keptText(err, file.Name())
		}
		text, refused = saved, err
	}
}

var errFileGone = errors.New("the file was gone when the editor closed")

func keptText(refusal error, path string) error {
	return fmt.Errorf("%v\nNothing was written; your text is kept in %s", refusal, path)
}

// openInEditor answers what was saved without the lines of the reason, which leave the file too.
func openInEditor(path string, text []byte, refused error, named string, stdout io.Writer) ([]byte, error) {
	reason := reasonOf(refused, named)
	shown := append([]byte(reason), text...)
	if err := os.WriteFile(path, shown, 0o600); err != nil {
		return nil, err
	}
	run := program.Command(context.Background(), "sh", "-c", os.Getenv("EDITOR")+` "$1"`, "sh", path)
	run.Stdin, run.Stdout, run.Stderr = os.Stdin, stdout, os.Stderr
	started := time.Now()
	failed := run.Run()
	if failed != nil {
		failed = fmt.Errorf("the editor failed: %w", failed)
	}
	saved, err := os.ReadFile(path)
	if failed == nil && bytes.Equal(saved, shown) && time.Since(started) < atOnce && canAsk() {
		failed = waitForEnter(path)
		saved, err = os.ReadFile(path)
	}
	if errors.Is(err, os.ErrNotExist) {
		err = errFileGone
	}
	if err != nil || reason == "" {
		return saved, errors.Join(failed, err)
	}
	saved = withoutReason(saved, reason)
	return saved, errors.Join(failed, os.WriteFile(path, saved, 0o600))
}

// Less than it takes to read an item and leave, and more than an editor with a window takes to start. One that
// did not wait may have nothing saved yet, and its text would be taken for one with no change.
const atOnce = 3 * time.Second

func waitForEnter(path string) error {
	if _, err := fmt.Fprintln(os.Stderr, "The editor returned at once, with nothing changed. When you have saved and closed "+path+
		`, press Enter here (with an EDITOR that waits, such as "codium --wait", there is no need to).`); err != nil {
		return err
	}
	if _, err := readLine(os.Stdin); err != nil {
		return fmt.Errorf("nobody pressed Enter: %w", err)
	}
	return nil
}

const reasonMark = "# xp: "

// reasonOf answers the lines that go above the text, so that they can be read also when its fields are broken.
func reasonOf(refused error, named string) string {
	if refused == nil {
		return ""
	}
	lines := strings.Split(refused.Error(), "\n")
	if wrong, _ := errors.AsType[core.NotAccepted](refused); wrong != nil {
		lines = strings.Split(wrong.Below(len(lines)+1).Error(), "\n")
	}
	return reasonMark + named + " was not written. Correct this and save, or close it as it is to leave, with your text kept. These lines are taken out.\n" +
		reasonMark + strings.Join(lines, "\n"+reasonMark) + "\n"
}

// The person may have written above the reason, or on it.
func withoutReason(saved []byte, reason string) []byte {
	if above, below, whole := bytes.Cut(saved, []byte(reason)); whole {
		return append(bytes.Clone(above), below...)
	}
	for bytes.HasPrefix(saved, []byte(reasonMark)) {
		_, saved, _ = bytes.Cut(saved, []byte("\n"))
	}
	return saved
}
