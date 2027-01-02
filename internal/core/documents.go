package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const contractFile = "contract.md"

// Documents are what governs the code. The folder and the branch are of the checkout where they were looked for, since
// who asks the server may be working in another one.
type Documents struct {
	Project   string     `json:"project"`
	Folder    string     `json:"folder"`
	Branch    string     `json:"branch"`
	Documents []Document `json:"documents"`
	// What the settings give and could not be read, each with the reason.
	Missing []string `json:"missing,omitempty"`
	// Of the settings alone, which say where to look.
	Problems []string `json:"problems,omitempty"`
}

type Document struct {
	Name     string `json:"name"`
	Artifact string `json:"artifact"`
	// Only of a decision.
	Number int    `json:"number,omitempty"`
	Title  string `json:"title,omitempty"`
	// As in the settings: relative to the root of the repository, or whole among the records.
	Path string `json:"path"`
	// Only when it was asked for by its name.
	Text string `json:"text,omitempty"`
}

// ReadDocuments answers the documents of the project without their texts, or, with a name or the number of a decision,
// what has it, whole.
func (w Workspace) ReadDocuments(label, name string) (Documents, error) {
	found := Documents{Documents: []Document{}}
	var places []Destination
	var elsewhere string
	err := w.read(label, func(project records.Project, _ fs.FS) error {
		found.Project, places = project.Label, destinationsOf(project)
		elsewhere = w.whyNoDocumentsOf(project)
		found.Problems = w.problemsOfSettings(project)
		return nil
	})
	if err != nil {
		return Documents{}, err
	}
	isInCode := slices.ContainsFunc(places, func(place Destination) bool {
		return place.Artifact != spikesArtifact && place.Storage == storageRepository
	})
	if elsewhere != "" || !isInCode {
		found.Folder, found.Branch = w.pathOf(found.Project), "none, among the records"
	} else if found.Folder, found.Branch, err = checkoutAt(w.workingDir); err != nil {
		return Documents{}, err
	}
	for _, place := range places {
		if place.Artifact == spikesArtifact {
			continue
		}
		if place.Storage == storageRepository && elsewhere != "" {
			found.Missing = append(found.Missing, fmt.Sprintf("%s: %s %s", place.Artifact, place.Path, elsewhere))
			continue
		}
		root := found.Folder
		if place.Storage == storageLocal {
			root = w.pathOf(found.Project)
		}
		found.addFrom(root, place)
	}
	if name == "" {
		for n := range found.Documents {
			found.Documents[n].Text = ""
		}
		return found, nil
	}
	all := found.Documents
	found.Documents = slices.DeleteFunc(slices.Clone(all), func(document Document) bool { return !document.isNamed(name) })
	if len(found.Documents) == 0 {
		return Documents{}, found.hasNo(name, all)
	}
	found.Missing = nil
	return found, nil
}

// whyNoDocumentsOf answers nothing where this checkout is the one that has the documents that the project keeps in a
// repository. One that names no repository has them in any checkout that has no name either, and in the one whose default
// it is. Both are asked again, because the person may have run xp use after this workspace was opened, as the reason says.
func (w Workspace) whyNoDocumentsOf(project records.Project) string {
	const isNotLookedFor = "is not looked for, because "
	switch of := project.Settings.Repository; {
	case of != "" && of == w.identity():
		return ""
	case of != "":
		return "is in the repository " + of + ", and is read only in a checkout of it"
	case len(w.problemsOfSettings(project)) > 0:
		return isNotLookedFor + w.pathOf(project.Path) + ", which may say its repository, has to be corrected first"
	}
	if here, err := findCheckout(w.workingDir); err == nil {
		now := readDefault(here)
		switch {
		case here.unnamed != "":
			return ""
		case now.names(w.organization, project.Label) && now.err != nil:
			return isNotLookedFor + now.err.Error()
		case now.names(w.organization, project.Label):
			return ""
		}
	}
	return "is in the checkout whose default project is " + project.Label + ", and this is not one; run xp use " + project.Label + " in the checkout that has it"
}

func checkoutAt(workingDir string) (folder, branch string, err error) {
	if folder, err = runGit(workingDir, "rev-parse", "--show-toplevel"); err != nil {
		return "", "", err
	}
	if branch, err = runGit(folder, "branch", "--show-current"); err != nil || branch != "" {
		return filepath.FromSlash(folder), branch, err
	}
	commit, err := runGit(folder, "rev-parse", "--short", "HEAD")
	return filepath.FromSlash(folder), "none, at the commit " + commit, err
}

// addFrom reads through os.Root, which follows no link out of the folder.
func (d *Documents) addFrom(folder string, place Destination) {
	file := path.Clean(filepath.ToSlash(place.Path))
	if place.Artifact == contractsArtifact {
		file = path.Join(file, contractFile)
	}
	if !fs.ValidPath(file) {
		d.Missing = append(d.Missing, fmt.Sprintf("%s: %s leads out of %s", place.Artifact, file, folder))
		return
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		d.misses(place, file, folder, err)
		return
	}
	defer func() { _ = root.Close() }()
	files := []string{file}
	if place.Artifact == decisionsArtifact {
		entries, err := fs.ReadDir(root.FS(), file)
		if err != nil {
			d.misses(place, file, folder, err)
			return
		}
		files = nil
		for _, entry := range entries {
			if path.Ext(entry.Name()) == ".md" {
				files = append(files, path.Join(file, entry.Name()))
			}
		}
	}
	for _, file := range files {
		content, err := fs.ReadFile(root.FS(), file)
		if err != nil {
			d.misses(place, file, folder, err)
			continue
		}
		d.Documents = append(d.Documents, documentOf(place, folder, file, string(content)))
	}
}

func (d *Documents) misses(place Destination, file, folder string, err error) {
	why := "cannot be read in " + folder + ": " + err.Error()
	if errors.Is(err, fs.ErrNotExist) {
		why = "does not exist in " + folder
	}
	d.Missing = append(d.Missing, fmt.Sprintf("%s: %s %s", place.Artifact, file, why))
}

var (
	titleLine      = regexp.MustCompile(`(?m)^# +(.*\S)`)
	decisionNumber = regexp.MustCompile(`(?i)^(?:adr-?)?(\d+)(?:\D|$)`)
)

func documentOf(place Destination, folder, file, text string) Document {
	document := Document{Name: strings.TrimSuffix(path.Base(file), ".md"), Artifact: place.Artifact, Path: file, Text: text}
	if place.Storage == storageLocal {
		document.Path = filepath.Join(folder, filepath.FromSlash(file))
	}
	if title := titleLine.FindStringSubmatch(text); title != nil {
		document.Title = title[1]
	}
	if number := decisionNumber.FindStringSubmatch(document.Name); number != nil && place.Artifact == decisionsArtifact {
		document.Number, _ = strconv.Atoi(number[1])
	}
	return document
}

var onlyNumber = regexp.MustCompile(`(?i)^(?:adr-?)?(\d+)$`)

func (d Document) isNamed(name string) bool {
	given, own := onlyNumber.FindStringSubmatch(name), decisionNumber.FindStringSubmatch(d.Name)
	if given != nil && own != nil && d.Artifact == decisionsArtifact {
		number, err := strconv.Atoi(given[1])
		return err == nil && number == d.Number
	}
	return strings.EqualFold(strings.TrimSuffix(strings.ToLower(name), ".md"), d.Name) ||
		d.Artifact != decisionsArtifact && strings.EqualFold(name, d.Artifact)
}

func (d Documents) hasNo(name string, all []Document) error {
	names := make([]string, len(all))
	for n, document := range all {
		names[n] = document.Name
	}
	there := "there is none"
	if len(names) > 0 {
		there = "there are " + strings.Join(names, ", ")
	}
	return errors.New(strings.Join(append([]string{fmt.Sprintf("there is no document %q in %s, on the branch %s; %s", name, d.Folder, d.Branch, there)}, slices.Concat(d.Missing, d.Problems)...), "\n"))
}
