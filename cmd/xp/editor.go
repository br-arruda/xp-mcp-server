package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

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

func keptText(refusal error, path string) error {
	return fmt.Errorf("%v\nNothing was written; your text is kept in %s", refusal, path)
}

// openInEditor answers what was saved without the lines of the reason, which leave the file too.
func openInEditor(path string, text []byte, refused error, named string, stdout io.Writer) ([]byte, error) {
	reason := reasonOf(refused, named)
	if err := os.WriteFile(path, append([]byte(reason), text...), 0o600); err != nil {
		return nil, err
	}
	run := program.Command(context.Background(), "sh", "-c", os.Getenv("EDITOR")+` "$1"`, "sh", path)
	run.Stdin, run.Stdout, run.Stderr = os.Stdin, stdout, os.Stderr
	failed := run.Run()
	if failed != nil {
		failed = fmt.Errorf("the editor failed: %w", failed)
	}
	saved, err := os.ReadFile(path)
	if err != nil || reason == "" {
		return saved, errors.Join(failed, err)
	}
	saved = withoutReason(saved, reason)
	return saved, errors.Join(failed, os.WriteFile(path, saved, 0o600))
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
