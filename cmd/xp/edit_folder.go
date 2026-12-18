package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func folderFlags(flags *flag.FlagSet) (project *string, output *outputFormat) {
	return projectFlag(flags), outputFlag(flags)
}

const folderNote = "It opens $EDITOR on a copy of the folder, with the names that the files have among the records, and writes all that was saved " +
	"in one commit, or nothing. A new markdown file with a title and the sections of a story is a new story, one with the evidence of a bug and a name such as B9.md a new bug, and a new folder with such a README.md a new spike; " +
	"xp gives the number when the name has none, or one that is taken. Of a file that is gone or has another name, it asks whether to delete the item or to bring the file back. " + draftNote

func editIteration(args []string, stdout io.Writer) error {
	return editFolder("edit iteration", args, []string{numberArgument}, stdout)
}

func editProject(args []string, stdout io.Writer) error {
	return editFolder("edit project", args, nil, stdout)
}

func editFolder(command string, args, arguments []string, stdout io.Writer) error {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	project, output := folderFlags(flags)
	err := parse(flags, args, arguments...)
	if asked, isHelp := errors.AsType[help](err); isHelp {
		asked.note = folderNote
		return asked
	}
	if err != nil {
		return err
	}
	workspace, err := openToChange()
	if err != nil {
		return err
	}
	folder, err := workspace.ReadFolder(*project, flags.Arg(0))
	if err != nil {
		return err
	}
	named, record := "project "+folder.Project, projectType
	if folder.Iteration > 0 {
		named = fmt.Sprintf("%s %d", iterationType, folder.Iteration)
		record = named
	}
	asked := answers{deleted: map[string]bool{}}
	return editing{
		opened: folder.Files, named: named, otherwise: `change each item with the flags of "xp edit <number>"`, stdout: stdout,
		draft: func() (string, error) {
			path, err := workspace.NewDraftFolder(folder.Project, record)
			return path, errors.Join(err, sayLeftOut(folder.Others))
		},
		keep:   func(saved texts) (texts, error) { return workspace.RecordsIn(folder, saved) },
		settle: func(path string, saved texts) (texts, error) { return asked.aboutWhatIsGone(folder, path, saved) },
		write: func(saved texts) (func() error, error) {
			edited, err := workspace.ChangeFolder(folder, saved)
			return func() error {
				return writeRecord(stdout, *output, edited, func() error { return writeEdited(stdout, edited) })
			}, err
		},
	}.run()
}

func sayLeftOut(others []string) error {
	if len(others) == 0 {
		return nil
	}
	_, err := fmt.Fprintf(errorOutput, "Warning: not in the copy, because they are not records: %s\n", strings.Join(others, ", "))
	return err
}

// answers has the files that the person deleted, which stay so when the folder opens again.
type answers struct {
	deleted   map[string]bool
	toldWhere bool
}

// aboutWhatIsGone says first where the copy is, for who leaves at the question, with no ending that says it.
func (a *answers) aboutWhatIsGone(folder core.Folder, path string, saved texts) (texts, error) {
	var files []string
	all := folder.Gone(saved)
	for _, gone := range all {
		files = append(files, gone.Files...)
	}
	if len(files) > 0 && !canAsk() {
		return nil, errors.New("these files are gone or have another name, and there is no terminal to ask whether to delete or to bring back: " + strings.Join(files, ", "))
	}
	for _, gone := range all {
		if a.deleted[strings.Join(gone.Files, "\n")] {
			continue
		}
		if gone.Type != "" && !a.toldWhere {
			if _, err := fmt.Fprintf(errorOutput, "Nothing is written yet; what you saved is in %s\n", path); err != nil {
				return nil, err
			}
			a.toldWhere = true
		}
		deletes, err := askToDelete(gone)
		if err != nil {
			return nil, err
		}
		if deletes {
			a.deleted[strings.Join(gone.Files, "\n")] = true
		} else {
			if saved, err = folder.BroughtBack(gone, saved); err != nil {
				return nil, err
			}
		}
	}
	return saved, nil
}

func askToDelete(gone core.Gone) (deletes bool, err error) {
	files := strings.Join(gone.Files, ", ")
	if gone.Type == "" {
		_, err := fmt.Fprintf(errorOutput, "%s was gone, and is back: it is not of a story, a spike or a bug, so it is not deleted here.\n", files)
		return false, err
	}
	question := fmt.Sprintf("%s is gone. Delete %s %d, as xp delete does, or bring it back?", gone.Files[0], gone.Type, gone.Number)
	if gone.IsCode {
		question = fmt.Sprintf("Gone from the code of spike %d: %s. Delete, or bring back?", gone.Number, files)
	} else if gone.RenamedTo != "" {
		question = fmt.Sprintf("%s has another name, %s, and xp gives the names. Give it its name back, or delete %s %d and make a new one from %[2]s?",
			gone.Files[0], gone.RenamedTo, gone.Type, gone.Number)
	}
	for {
		if _, err := fmt.Fprint(errorOutput, question+" [d to delete, Enter to bring back] "); err != nil {
			return false, err
		}
		answer, err := readLine(os.Stdin)
		if err != nil {
			return false, fmt.Errorf("nobody said whether to delete or to bring back %s: %w", files, err)
		}
		if answer == "" || strings.EqualFold(answer, "d") {
			return answer != "", nil
		}
	}
}

func writeEdited(stdout io.Writer, edited core.Edited) error {
	for _, record := range edited.Records {
		if _, err := fmt.Fprintln(stdout, sentenceOf(edited.Project, record)); err != nil {
			return err
		}
	}
	return nil
}

func sentenceOf(project string, record core.EditedRecord) string {
	named := fmt.Sprintf("%s %d", capitalized(record.Type), record.Number)
	if record.Type == projectType {
		named = "Project " + project
	}
	switch {
	case record.Done == "created":
		return fmt.Sprintf("%s was created in iteration %d, from %s.", named, record.Iteration, record.From)
	case record.Done == "deleted":
		return fmt.Sprintf("%s is now deleted.", named)
	case record.Done == "moved" && record.Changed != "":
		return fmt.Sprintf("%s is now in iteration %d, and changed: %s.", named, record.Iteration, record.Changed)
	case record.Done == "moved":
		return fmt.Sprintf("%s is now in iteration %d.", named, record.Iteration)
	}
	return fmt.Sprintf("%s changed: %s.", named, record.Changed)
}
