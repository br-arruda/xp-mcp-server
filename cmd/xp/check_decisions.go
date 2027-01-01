package main

import (
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/decisions"
	"github.com/br-arruda/xp-mcp-server/internal/handover"
)

const decisionsType = "decisions"

func checkDecisions(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("check "+decisionsType, flag.ContinueOnError)
	arguments := []string{"<file>..."}
	if err := parseFlags(flags, args, arguments); err != nil {
		return err
	}
	if flags.NArg() == 0 {
		return checkCount(nil, arguments)
	}
	workingDir, err := os.Getwd()
	if err != nil {
		return err
	}
	settled := foldersOfDecisions(workingDir)
	var folders []string
	files := map[string][]string{}
	for _, file := range flags.Args() {
		folder := folderOfDecisions(file, settled)
		if files[folder] == nil {
			folders = append(folders, folder)
		}
		files[folder] = append(files[folder], file)
	}
	out := printer{w: stdout}
	var wrong error
	for _, folder := range folders {
		problems, err := checkForm(&out, folder, files[folder])
		if err != nil {
			return err
		}
		if len(problems) > 0 {
			wrong = errToCorrect
		}
	}
	return errors.Join(out.err, wrong)
}

func checkForm(out *printer, folder string, files []string) ([]string, error) {
	form, err := decisions.FormIn(folder)
	if err != nil {
		return nil, err
	}
	if form.File == "" {
		out.printf("No decision in %s has the table `%s` that says the form of the others, so there is nothing to check them against.\n",
			inline(folder), decisions.TableHeader)
		return nil, nil
	}
	var problems []string
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		for _, problem := range form.Problems(file, content) {
			problems = append(problems, file+":"+problem)
		}
	}
	out.printf("The form of the decisions is the table of %s.", inline(form.File))
	if len(problems) == 0 {
		out.printf(" There is nothing to correct in it.\n")
		return nil, nil
	}
	out.printf("\n")
	writeProblems(out, problems)
	return problems, nil
}

// foldersOfDecisions is of the projects whose records are here. Without them, or without a repository, the form is
// looked for beside each file, so to fail to open them is no failure of this command.
func foldersOfDecisions(workingDir string) []string {
	workspace, err := core.OpenWorkspace(workingDir, "")
	if err != nil {
		return nil
	}
	var folders []string
	for _, folder := range workspace.FoldersOfDecisions() {
		if !filepath.IsAbs(folder) {
			folder = filepath.Join(handover.RepositoryOf(workingDir), folder)
		}
		folders = append(folders, folder)
	}
	return folders
}

// folderOfDecisions answers the folder of the file, as the file names it, unless it is only inside settled ones: then it
// is the deepest of them, because the decisions of a project may be inside the folder of another.
func folderOfDecisions(file string, settled []string) string {
	own := filepath.Dir(file)
	folder, deepest := own, ""
	for _, one := range settled {
		real := realPath(one)
		inside, err := filepath.Rel(real, realPath(own))
		if err != nil || !filepath.IsLocal(inside) {
			continue
		}
		if inside == "." {
			return own
		}
		if len(real) > len(deepest) {
			folder, deepest = one, real
		}
	}
	return folder
}

func realPath(path string) string {
	if whole, err := filepath.Abs(path); err == nil {
		path = whole
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}

// checksDecisions is whether args are of xp check decisions, which a hook runs and which promises to write nothing.
func checksDecisions(args []string) bool {
	return len(args) > 1 && args[0] == "check" && args[1] == decisionsType
}
