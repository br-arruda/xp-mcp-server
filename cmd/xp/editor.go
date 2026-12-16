package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/br-arruda/xp-mcp-server/internal/program"
)

// The text the person saved is kept in its file whenever it is not written, so that it is never lost.
func inEditor(opened []byte, draft func() (*os.File, error), named, otherwise string, stdout io.Writer,
	write func(saved []byte) (printed func() error, err error)) error {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		return errors.New("there is no editor to open; set EDITOR, or " + otherwise)
	}
	if err := settle("sh"); err != nil {
		return err
	}
	if err := program.Find("sh").Err(); err != nil {
		return fmt.Errorf("the editor cannot be opened: %w", err)
	}
	path, saved, err := openInEditor(editor, opened, draft, stdout)
	if path == "" {
		return err
	}
	if err != nil {
		return keptText(err, path)
	}
	if bytes.Equal(saved, opened) {
		if err := os.Remove(path); err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "Nothing changed in %s; nothing was written.\n", named)
		return err
	}
	printed, err := write(saved)
	if err != nil {
		return keptText(err, path)
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return printed()
}

func keptText(refusal error, path string) error {
	return fmt.Errorf("%v\nNothing was written; your text is kept in %s", refusal, path)
}

const draftNote = "What is in the editor is a file of .drafts, in the folder of the records, until it is written."

func openInEditor(editor string, text []byte, draft func() (*os.File, error), stdout io.Writer) (path string, saved []byte, err error) {
	file, err := draft()
	if err != nil {
		return "", nil, err
	}
	if _, err := file.Write(text); err != nil {
		return "", nil, errors.Join(err, file.Close())
	}
	if err := file.Close(); err != nil {
		return "", nil, err
	}
	run := program.Command(context.Background(), "sh", "-c", editor+` "$1"`, "sh", file.Name())
	run.Stdin, run.Stdout, run.Stderr = os.Stdin, stdout, os.Stderr
	if err := run.Run(); err != nil {
		return file.Name(), nil, fmt.Errorf("the editor failed: %w", err)
	}
	saved, err = os.ReadFile(file.Name())
	return file.Name(), saved, err
}
