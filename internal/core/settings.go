package core

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const (
	criteriaField      = "acceptance_criteria"
	evidenceField      = "evidence"
	uncertaintiesField = "uncertainties"
	findingsField      = "findings"
	rootCauseField     = "root_cause"
	decisionsField     = "decisions"
	resultField        = "result"

	blockedField   = "blocked"
	blockedAtField = "blocked_at"
	tagsField      = "tags"
)

// They are the names xp gives to the sections; a project may give others to their headings.
var sectionNames = []string{criteriaField, evidenceField, uncertaintiesField, findingsField, decisionsField, resultField}

// headingNames has also the one of the heading inside the findings of a bug.
var headingNames = append(slices.Clone(sectionNames), rootCauseField)

type Settings struct {
	Project string `json:"project"`
	// The folder of the project, where the configuration of this host says.
	Records  string        `json:"records"`
	Storage  []Destination `json:"storage"`
	Language Language      `json:"language"`
	// Whether several writers may work at once, each in a worktree of its own.
	Worktrees string `json:"worktrees"`
	// Whether others can open the records. xp takes the word of the person for it, and asks no network.
	Visibility string `json:"visibility"`
	// When the texts for others, such as a commit, cite an item.
	Citations string `json:"citations"`
	// What the two above come to, so that who writes such a text has nothing to work out.
	TextsForOthers string `json:"texts_for_others"`
	// The heading of each section, by the name xp gives to it.
	Sections map[string]string `json:"sections,omitempty"`
	Problems []string          `json:"problems,omitempty"`
	Version  string            `json:"version"`
	// They are of this host, and of no project.
	Programs []Program  `json:"programs"`
	Editor   HostEditor `json:"editor"`
	// Only a change of destination sets it, so that its caller cannot miss that the files stayed.
	Moved string `json:"moved,omitempty"`
}

type Destination struct {
	Artifact string `json:"artifact"`
	Storage  string `json:"storage"`
	Path     string `json:"path"`
	Resolved string `json:"resolved"`
}

type Language struct {
	Mode     string `json:"mode"`
	Language string `json:"language,omitempty"`
}

const (
	storageRepository = "repository"
	storageLocal      = "local"

	languageRepository = "repository"
	languageUser       = "user"
	languageFixed      = "fixed"

	worktreesUsed  = "used"
	worktreesNone  = "none"
	worktreesField = "worktrees"

	recordsPrivate  = "private"
	recordsPublic   = "public"
	visibilityField = "visibility"

	citedWhenPublic = "when_public"
	citedAlways     = "always"
	citedNever      = "never"
	citationsField  = "citations"
)

var defaultStorage = []Destination{
	{Artifact: "project_document", Storage: storageRepository, Path: "docs/project.md"},
	{Artifact: decisionsArtifact, Storage: storageRepository, Path: "docs/decisions/"},
	{Artifact: contractsArtifact, Storage: storageRepository, Path: "docs/"},
	{Artifact: spikesArtifact, Storage: storageLocal},
}

const (
	decisionsArtifact = "decisions"
	contractsArtifact = "contracts"
	spikesArtifact    = "spikes"
)

// The folder of each spike among the records comes from its iteration and its number, so no path is set for it.
func isBesideItsReport(artifact, storage string) bool {
	return artifact == spikesArtifact && storage == storageLocal
}

func (w Workspace) ReadSettings(label string) (settings Settings, err error) {
	err = w.read(label, func(project records.Project, _ fs.FS) error {
		settings, err = w.answerSettings(project)
		return err
	})
	return settings, err
}

// FoldersOfDecisions answers where the projects of the repository whose records are here keep their decisions, each
// relative to the root of the repository when it is inside it. It takes no lock and uses no network.
func (w Workspace) FoldersOfDecisions() []string {
	var folders []string
	for _, project := range w.projectsNow() {
		areHere := w.whyNoDocumentsOf(project) == ""
		if !areHere && !w.belongs(project) && !w.isOfNoCheckout(project) {
			continue
		}
		for _, destination := range destinationsOf(project) {
			if destination.Artifact == decisionsArtifact && (destination.Storage == storageLocal || areHere) {
				folders = append(folders, w.resolve(project.Label, destination))
			}
		}
	}
	return folders
}

// What project.md does not say has a default, so a project with nothing set answers them all.
func (w Workspace) answerSettings(project records.Project) (Settings, error) {
	held := project.Settings
	settings := Settings{
		Project: project.Label, Sections: held.Sections,
		Language:  Language{Mode: held.Language.Mode, Language: held.Language.Language},
		Worktrees: cmp.Or(held.Worktrees, worktreesUsed),
		// Citing what the reader cannot open is the mistake that nobody notices, so without the word of the person they are private.
		Visibility: cmp.Or(held.Visibility, recordsPrivate),
		Citations:  cmp.Or(held.Citations, citedWhenPublic),
	}
	settings.TextsForOthers = "name no item"
	if settings.Citations == citedAlways || settings.Citations == citedWhenPublic && settings.Visibility == recordsPublic {
		settings.TextsForOthers = "cite an item by its link"
	}
	if settings.Language.Mode == "" {
		settings.Language.Mode = languageRepository
	}
	settings.Storage = destinationsOf(project)
	content, err := json.Marshal(settings)
	settings.Version = versionOf(content)
	// Below is what is of this host, which makes no other version.
	for n, destination := range settings.Storage {
		settings.Storage[n].Resolved = w.resolve(project.Label, destination)
	}
	settings.Records = w.pathOf(project.Label)
	settings.Programs = programsNow()
	settings.Editor = editorNow(w.config)
	settings.Problems = w.problemsOfSettings(project)
	return settings, err
}

func (w Workspace) problemsOfSettings(project records.Project) []string {
	return w.problems(concerning(project.Problems, func(file string) bool { return file == project.Path }))
}

// storedLocally is for a project that is wholly among the records.
func storedLocally() map[string]records.Destination {
	storage := map[string]records.Destination{}
	for _, destination := range defaultStorage {
		if destination.Storage == storageRepository {
			storage[destination.Artifact] = records.Destination{Storage: storageLocal, Path: destination.Path}
		}
	}
	return storage
}

func destinationsOf(project records.Project) []Destination {
	destinations := slices.Clone(defaultStorage)
	for n, destination := range destinations {
		if set := project.Settings.Storage[destination.Artifact]; set.Storage != "" && set.Path != "" || isBesideItsReport(destination.Artifact, set.Storage) {
			destination.Storage, destination.Path = set.Storage, set.Path
		}
		if isBesideItsReport(destination.Artifact, destination.Storage) {
			destination.Path = ""
		}
		destinations[n] = destination
	}
	return destinations
}

func (w Workspace) resolve(label string, destination Destination) string {
	switch {
	case isBesideItsReport(destination.Artifact, destination.Storage):
		return w.pathOf(path.Join(label, "spikes", "KNNN"))
	case destination.Storage == storageLocal:
		return w.pathOf(path.Join(label, destination.Path))
	default:
		return destination.Path
	}
}

type SettingsChange struct {
	Project      string
	Artifact     string
	Storage      string
	Path         string
	LanguageMode string
	Language     string
	Section      string
	Heading      string
	Worktrees    string
	Visibility   string
	Citations    string
	Version      string
}

const nothingMoved = "No file was moved: what is at the old destination stays there."

func (w Workspace) ChangeSettings(change SettingsChange) (settings Settings, err error) {
	if err := change.refuseUnaccepted(); err != nil {
		return Settings{}, err
	}
	err = w.write(change.Project, named{}, func(d *draft) error {
		current, err := w.answerSettings(d.project)
		if err != nil {
			return err
		}
		if change.Version != current.Version {
			return StaleSettings{Current: current, Read: change.Version}
		}
		return d.changeSettings(current, change)
	}, func(project records.Project, _ newNumbers) error {
		settings, err = w.answerSettings(project)
		return err
	})
	if err == nil && change.changesStorage() {
		settings.Moved = nothingMoved
	}
	return settings, err
}

func (d *draft) changeSettings(current Settings, change SettingsChange) error {
	held, options := d.project.Settings, change.options()
	d.says(d.project.Path, "settings changed")
	switch {
	case change.changesLanguage():
		return d.edit(d.project.Path, records.SetField("language", records.Language{Mode: change.LanguageMode, Language: change.Language}))
	case slices.ContainsFunc(options, current.has):
		// Writing it would raise the model, and leave the older machines only reading, for no gain.
		return d.refuseBroken(d.project.Path)
	case len(options) > 0:
		return d.edit(d.project.Path, records.SetField(options[0].field, options[0].given))
	case change.changesStorage():
		storage := maps.Clone(held.Storage)
		storage[change.Artifact] = records.Destination{Storage: change.Storage, Path: change.Path}
		return d.edit(d.project.Path, records.SetField("storage", storage))
	default:
		if err := d.refuseBroken(d.project.Path); err != nil {
			return err
		}
		if err := d.refuseSectionInUse(change); err != nil {
			return err
		}
		sections := maps.Clone(held.Sections)
		sections[change.Section] = change.Heading
		return d.edit(d.project.Path, records.SetField("sections", sections))
	}
}

// The records keep the heading they have, so under another name their texts would not be found.
func (d *draft) refuseSectionInUse(change SettingsChange) error {
	heading, marks := d.project.Settings.Sections[change.Section], "## "
	if change.Section == rootCauseField {
		marks = "### "
	}
	if strings.EqualFold(heading, change.Heading) {
		return nil
	}
	var using []string
	for _, item := range allItems(d.project) {
		text := sectionTexts(item)[change.Section]
		hasCause := change.Section == rootCauseField && item.Type == bugType && d.project.HasRootCause(item.Findings)
		if hasCause || text != "" && text != records.NoDecisions {
			using = append(using, fmt.Sprint(item.Number))
		}
	}
	if len(using) == 0 {
		return nil
	}
	return fmt.Errorf("the heading of the section %s is already %q in the records %s, whose texts would not be found under another, so "+
		"nothing was changed; name the sections before the first record, or correct the headings and project.md together by hand",
		change.Section, marks+heading, strings.Join(using, ", "))
}

func (change SettingsChange) changesLanguage() bool {
	return change.LanguageMode != "" || change.Language != ""
}

func (change SettingsChange) changesStorage() bool {
	return change.Artifact != "" || change.Storage != "" || change.Path != ""
}

func (change SettingsChange) changesSection() bool {
	return change.Section != "" || change.Heading != ""
}

// option is a setting of one word, out of a few.
type option struct {
	field, given string
	accepted     []string
}

func (change SettingsChange) options() []option {
	return slices.DeleteFunc([]option{
		{worktreesField, change.Worktrees, []string{worktreesUsed, worktreesNone}},
		{visibilityField, change.Visibility, []string{recordsPrivate, recordsPublic}},
		{citationsField, change.Citations, []string{citedWhenPublic, citedAlways, citedNever}},
	}, func(o option) bool { return o.given == "" })
}

func (s Settings) has(o option) bool {
	return slices.ContainsFunc(SettingsChange{Worktrees: s.Worktrees, Visibility: s.Visibility, Citations: s.Citations}.options(),
		func(held option) bool { return held.field == o.field && held.given == o.given })
}

func (o option) refuseUnaccepted() error {
	if slices.Contains(o.accepted, o.given) {
		return nil
	}
	last := len(o.accepted) - 1
	return fmt.Errorf("the setting %s is %s or %s, not %q", o.field, strings.Join(o.accepted[:last], ", "), o.accepted[last], o.given)
}

func (change SettingsChange) refuseUnaccepted() error {
	const one = "give one change: an artifact with its storage and its path, or the language mode, with the language when the mode is fixed, " +
		"or the worktrees, the visibility or the citations, or a section with its heading"
	options := change.options()
	if len(options) > 1 {
		return errors.New(one)
	}
	switch kinds := [4]bool{change.changesStorage(), change.changesLanguage(), change.changesSection(), len(options) > 0}; kinds {
	case [4]bool{true, false, false, false}:
		return change.refuseUnacceptedStorage()
	case [4]bool{false, true, false, false}:
		return change.refuseUnacceptedLanguage()
	case [4]bool{false, false, true, false}:
		return change.refuseUnacceptedSection()
	case [4]bool{false, false, false, true}:
		return options[0].refuseUnaccepted()
	default:
		return errors.New(one)
	}
}

// Whether the file or the folder exists is not checked, because it may be made after the change.
func (change SettingsChange) refuseUnacceptedStorage() error {
	var artifacts []string
	for _, destination := range defaultStorage {
		artifacts = append(artifacts, destination.Artifact)
	}
	if !slices.Contains(artifacts, change.Artifact) {
		return fmt.Errorf("the artifact %q is not one of %s", change.Artifact, strings.Join(artifacts, ", "))
	}
	if change.Storage != storageRepository && change.Storage != storageLocal {
		return fmt.Errorf("the storage %q is neither repository nor local", change.Storage)
	}
	if isBesideItsReport(change.Artifact, change.Storage) {
		if change.Path != "" {
			return errors.New("the storage local keeps the code of each spike beside its report, in the folder of the spike among " +
				"the records, so it takes no path")
		}
		return nil
	}
	if change.Path == "" {
		return fmt.Errorf("the path of artifact %q is empty; give a path relative to the root of the repository, or to the "+
			"folder of the project when the storage is local", change.Artifact)
	}
	if !filepath.IsLocal(filepath.FromSlash(change.Path)) {
		return fmt.Errorf("the path %q leaves its root; give a path relative to the root of the repository, or to the "+
			"folder of the project when the storage is local, that stays inside it", change.Path)
	}
	return nil
}

func (change SettingsChange) refuseUnacceptedLanguage() error {
	modes := []string{languageRepository, languageUser, languageFixed}
	if !slices.Contains(modes, change.LanguageMode) {
		return fmt.Errorf("the language mode %q is not one of %s", change.LanguageMode, strings.Join(modes, ", "))
	}
	if change.LanguageMode == languageFixed && change.Language == "" {
		return errors.New("the language mode fixed needs the name of the language in which the records are written")
	}
	if change.LanguageMode != languageFixed && change.Language != "" {
		return fmt.Errorf("a language is named only with the mode fixed; the mode %q takes none", change.LanguageMode)
	}
	return nil
}

func (change SettingsChange) refuseUnacceptedSection() error {
	if !slices.Contains(headingNames, change.Section) {
		return fmt.Errorf("the section %q is not one of %s", change.Section, strings.Join(headingNames, ", "))
	}
	if change.Heading == "" {
		return fmt.Errorf("the heading of the section %q is empty; give the text its heading has in the records", change.Section)
	}
	return nil
}

// StaleSettings keeps the current settings apart so that the command line shows them to a person as
// it prints them, rather than as JSON, as the refusal does for an assistant.
type StaleSettings struct {
	Current Settings
	Read    string
}

// The current settings go whole into the refusal so that the caller merges its change into them and
// tries again without another read.
func (e StaleSettings) Error() string {
	content, err := json.Marshal(e.Current)
	if err != nil {
		return err.Error()
	}
	return fmt.Sprintf("the settings of project %q changed since version %s was read, and nothing was changed; merge your "+
		"change into the settings as they are now, below, and try again with their version:\n%s", e.Current.Project, e.Read, content)
}
