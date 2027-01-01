package core_test

import (
	"encoding/json"
	"errors"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"os/exec"
	"reflect"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func readSettings(t *testing.T, workspace core.Workspace) core.Settings {
	t.Helper()
	settings, err := workspace.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	return settings
}

func TestAProjectWithNothingSetAnswersTheDefaultSettingsWritingNothing(t *testing.T) {
	gittest.HereAndOnWindows(t, func(t *testing.T) {
		workspace := newProject(t)
		before := files(t)
		// Any program will do for the editor, which is not started.
		editor, err := exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("VISUAL", "")
		t.Setenv("EDITOR", editor)

		settings := readSettings(t, workspace)

		if git := settings.Programs[0]; len(settings.Programs) != len(program.Names()) || git.Name != "git" || !git.Confirmed || git.Path == "" || settings.Programs[1].Confirmed {
			t.Errorf("ReadSettings() answers the programs %+v, want git alone confirmed", settings.Programs)
		}
		want := core.Settings{
			Programs: settings.Programs, Editor: core.HostEditor{Command: []string{editor}, From: "EDITOR"}, Project: "sample", Records: pathOf("sample"), Language: core.Language{Mode: "repository"}, Worktrees: "used",
			Visibility: "private", Citations: "when_public", TextsForOthers: "name no item", Version: settings.Version,
			Sections: map[string]string{"acceptance_criteria": "Acceptance criteria", "evidence": "Evidence", "uncertainties": "Uncertainties", "findings": "Findings", "root_cause": "Root cause", "decisions": "Decisions", "result": "Result"},
			Storage: []core.Destination{
				{Artifact: "project_document", Storage: "repository", Path: "docs/project.md", Resolved: "docs/project.md"},
				{Artifact: "decisions", Storage: "repository", Path: "docs/decisions/", Resolved: "docs/decisions/"},
				{Artifact: "contracts", Storage: "repository", Path: "docs/", Resolved: "docs/"},
				{Artifact: "spikes", Storage: "local", Resolved: pathOf("sample/spikes/KNNN")},
			},
		}
		if !reflect.DeepEqual(settings, want) || settings.Version == "" {
			t.Errorf("ReadSettings() = %+v, want %+v", settings, want)
		}
		checkSameFiles(t, before)
	})
}

func TestAChangeSetsOneArtifactAndAnswersTheSettingsSayingNoFileMoved(t *testing.T) {
	workspace := newProject(t)
	read := readSettings(t, workspace)

	settings, err := workspace.ChangeSettings(core.SettingsChange{Artifact: "decisions", Storage: "local", Path: "adr/", Version: read.Version})

	want := read
	want.Storage[1] = core.Destination{Artifact: "decisions", Storage: "local", Path: "adr/", Resolved: pathOf("sample/adr")}
	want.Version, want.Moved = settings.Version, "No file was moved: what is at the old destination stays there."
	if err != nil || !reflect.DeepEqual(settings, want) {
		t.Errorf("ChangeSettings() = %+v, %v, want %+v", settings, err, want)
	}
	if log := lastCommits(t, "1"); log != "sample: settings changed\n" {
		t.Errorf("log = %q", log)
	}
}

func TestTheCodeOfTheSpikesLivesInTheRepositoryOfTheCodeOrInTheFolderOfEachOne(t *testing.T) {
	workspace := newProject(t)
	for _, want := range []core.Destination{
		{Artifact: "spikes", Storage: "repository", Path: "lab/", Resolved: "lab/"},
		{Artifact: "spikes", Storage: "local", Resolved: pathOf("sample/spikes/KNNN")},
	} {
		settings, err := workspace.ChangeSettings(core.SettingsChange{
			Artifact: "spikes", Storage: want.Storage, Path: want.Path, Version: readSettings(t, workspace).Version,
		})
		if err != nil || settings.Storage[3] != want || settings.Problems != nil {
			t.Errorf("ChangeSettings() = %+v, %v, want %+v", settings, err, want)
		}
	}
	writeByHand(t, "sample/project.md", "---\nrepository: "+here+"\nstorage:\n  spikes:\n    storage: local\n    path: code/\n---\n")
	if settings := readSettings(t, workspace); settings.Storage[3].Storage != "local" || settings.Storage[3].Path != "" || settings.Problems != nil {
		t.Errorf("ReadSettings() with a path that was set before = %+v, want it to be no problem and not answered", settings)
	}
}

func TestAChangeSetsTheLanguageInEachModeAndTheVersionCoversIt(t *testing.T) {
	workspace := newProject(t)
	versions := map[string]bool{readSettings(t, workspace).Version: true}
	for _, language := range []core.Language{{Mode: "user"}, {Mode: "fixed", Language: "Português"}, {Mode: "fixed", Language: "English"}} {
		settings, err := workspace.ChangeSettings(core.SettingsChange{
			LanguageMode: language.Mode, Language: language.Language, Version: readSettings(t, workspace).Version,
		})
		if err != nil || settings.Language != language || settings.Moved != "" || versions[settings.Version] {
			t.Errorf("ChangeSettings(%+v) = %+v, %v, want it under another version", language, settings, err)
		}
		versions[settings.Version] = true
	}
}

func TestAProjectMaySayThatItUsesNoWorktreesAndTakeItBack(t *testing.T) {
	workspace := newProject(t)
	for _, worktrees := range []string{"none", "used"} {
		settings, err := workspace.ChangeSettings(core.SettingsChange{Worktrees: worktrees, Version: readSettings(t, workspace).Version})

		if read := readSettings(t, workspace); err != nil || settings.Worktrees != worktrees || !reflect.DeepEqual(read, settings) || len(read.Problems) > 0 {
			t.Errorf("ChangeSettings() of the worktrees to %s = %+v, %v, and read again %+v", worktrees, settings, err, read)
		}
	}
}

func TestAnItemIsCitedInTheTextsForOthersOnlyWhenTheRecordsArePublicUnlessThePersonChooses(t *testing.T) {
	const cited, unnamed = "cite an item by its link", "name no item"
	workspace := newProject(t)
	for _, step := range []struct {
		change                core.SettingsChange
		visibility, citations string
		says                  string
	}{
		{core.SettingsChange{Visibility: "public"}, "public", "when_public", cited},
		{core.SettingsChange{Citations: "never"}, "public", "never", unnamed},
		{core.SettingsChange{Visibility: "private"}, "private", "never", unnamed},
		{core.SettingsChange{Citations: "always"}, "private", "always", cited},
		{core.SettingsChange{Citations: "when_public"}, "private", "when_public", unnamed},
	} {
		step.change.Version = readSettings(t, workspace).Version

		settings, err := workspace.ChangeSettings(step.change)

		if err != nil || settings.Visibility != step.visibility || settings.Citations != step.citations || settings.TextsForOthers != step.says {
			t.Errorf("ChangeSettings(%+v) = %+v, %v, want records %s, citations %s and %q", step.change, settings, err, step.visibility, step.citations, step.says)
		}
		if read := readSettings(t, workspace); !reflect.DeepEqual(read, settings) || len(read.Problems) > 0 {
			t.Errorf("ReadSettings() after %+v = %+v, want what the change answered, with no problem", step.change, read)
		}
	}
}

func TestASettingThatAlreadyHoldsIsNotWritten(t *testing.T) {
	workspace := newProject(t)
	for _, change := range []core.SettingsChange{{Visibility: "private"}, {Citations: "when_public"}, {Worktrees: "used"}} {
		before, read := files(t), readSettings(t, workspace)
		change.Version = read.Version

		settings, err := workspace.ChangeSettings(change)

		if err != nil || !reflect.DeepEqual(settings, read) {
			t.Errorf("ChangeSettings(%+v) = %+v, %v, want the settings as they were", change, settings, err)
		}
		checkSameFiles(t, before)
	}

	writeByHand(t, "sample/project.md", "---\nrepository: "+here+"\nvisibility: secret\n---\n")
	_, err := workspace.ChangeSettings(core.SettingsChange{Visibility: "private", Version: readSettings(t, workspace).Version})
	checkRefused(t, "the setting over a file to correct", err, "has to be corrected by hand first", "visibility")
}

func TestTheHeadingOfASectionIsSetBeforeTheFirstRecordThatHasIt(t *testing.T) {
	workspace := newProject(t)
	set := func(section, heading string) (core.Settings, error) {
		return workspace.ChangeSettings(core.SettingsChange{Section: section, Heading: heading, Version: readSettings(t, workspace).Version})
	}

	settings, err := set("acceptance_criteria", "Critérios de aceite")

	if err != nil || settings.Sections["acceptance_criteria"] != "Critérios de aceite" || settings.Sections["findings"] != "Findings" {
		t.Errorf("ChangeSettings() = %+v, %v, want the new heading beside the others", settings, err)
	}
	story := createStory(t, workspace, "1", "Story")
	if text := readText(t, workspace, core.ItemName{Number: "1"}).Text; text != "\n## Critérios de aceite\n\n- [x] It works.\n" || story.AcceptanceCriteria != "- [x] It works." {
		t.Errorf("text = %q and criteria %q, want them under the heading of the project", text, story.AcceptanceCriteria)
	}
	checkRefused(t, "another heading", errorOf(set("acceptance_criteria", "Criteria")), `is already "## Critérios de aceite" in the records 1`)
}

func TestAChangeOfSettingsFromAStaleVersionIsRefusedWithThemAsTheyAre(t *testing.T) {
	workspace := newProject(t)
	stale := readSettings(t, workspace).Version
	writeByHand(t, "sample/project.md", "---\nrepository: "+here+"\nlanguage:\n  mode: user\n---\n")
	current := readSettings(t, workspace)
	before := files(t)

	_, err := workspace.ChangeSettings(core.SettingsChange{LanguageMode: "repository", Version: stale})

	answer, _ := json.Marshal(current)
	want := `the settings of project "sample" changed since version ` + stale + " was read, and nothing was changed; merge your change " +
		"into the settings as they are now, below, and try again with their version:\n" + string(answer)
	var refusal core.StaleSettings
	if err == nil || err.Error() != want || !errors.As(err, &refusal) || current.Language.Mode != "user" {
		t.Errorf("ChangeSettings() error = %v, want %q", err, want)
	}
	checkSameFiles(t, before)
}

func TestAChangeOfSettingsIsRefusedInWordsThatSayWhatIsAccepted(t *testing.T) {
	workspace := newProject(t)
	before := files(t)
	version := readSettings(t, workspace).Version
	for says, change := range map[string]core.SettingsChange{
		`the artifact "item_texts" is not one of project_document, decisions, contracts, spikes`: {Artifact: "item_texts", Storage: "local", Path: "a"},
		`the storage "cloud" is neither repository nor local`:                                    {Artifact: "spikes", Storage: "cloud", Path: "a"},
		`the path of artifact "spikes" is empty`:                                                 {Artifact: "spikes", Storage: "repository"},
		`the path "../a" leaves its root`:                                                        {Artifact: "spikes", Storage: "repository", Path: "../a"},
		"so it takes no path":                                                                    {Artifact: "spikes", Storage: "local", Path: "code/"},
		`the language mode "any" is not one of repository, user, fixed`:                          {LanguageMode: "any"},
		"the language mode fixed needs the name of the language":                                 {LanguageMode: "fixed"},
		"a language is named only with the mode fixed":                                           {LanguageMode: "user", Language: "English"},
		`the section "notes" is not one of acceptance_criteria, evidence, uncertainties, findings, decisions, result, root_cause`: {Section: "notes", Heading: "Notes"},
		`the heading of the section "findings" is empty`:                      {Section: "findings"},
		`the setting worktrees is used or none, not "off"`:                    {Worktrees: "off"},
		`the setting visibility is private or public, not "secret"`:           {Visibility: "secret"},
		`the setting citations is when_public, always or never, not "public"`: {Citations: "public"},
		"give one change": {},
		"give one change: an artifact with its storage":         {Section: "findings", Heading: "a", LanguageMode: "user"},
		"or the worktrees, the visibility or the citations, or": {Visibility: "public", Citations: "never"},
	} {
		change.Version = version
		checkRefused(t, "ChangeSettings()", errorOf(workspace.ChangeSettings(change)), says)
	}
	checkSameFiles(t, before)
}
