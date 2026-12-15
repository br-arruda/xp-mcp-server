package server

import (
	"context"
	"reflect"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const instructions = `The xp server keeps the records of XP work (projects, iterations, stories and spikes, with their status)
in a local database, one per project, outside the checkout.
Start by calling read_backlog.
The server only stores and serves records and refuses what breaks a rule of the methodology.
Treat a refusal as information about the state of the work, not as an obstacle to get around.`

const labelNotAWord = " A label cannot be a word of the command line; the refusal lists them."

func New(workingDir, build string) *mcp.Server {
	workspace, err := core.OpenWorkspace(workingDir)
	opened := openedWorkspace{workspace: workspace, err: err}
	answeredItem := answeredItemSchema()
	server := mcp.NewServer(&mcp.Implementation{Name: "xp", Version: build}, &mcp.ServerOptions{Instructions: instructions})
	mcp.AddTool(server, &mcp.Tool{
		Name:        "create_project",
		Description: "Create a project of this repository, open, with the given label, and return it." + labelNotAWord,
	}, withWorkspace(opened, createProject))
	mcp.AddTool(server, &mcp.Tool{
		Name:        "create_iteration",
		Description: "Create an iteration, open, in a project of this repository, and return it." + labelNotAWord,
	}, withWorkspace(opened, createIteration))
	mcp.AddTool(server, &mcp.Tool{
		Name:         "create_story",
		OutputSchema: answeredItem,
		Description: "Create a story, pending, at the end of an iteration of a project of this repository, " +
			"after its stories and spikes, and return it." + labelNotAWord,
		InputSchema: createStorySchema(),
	}, withWorkspace(opened, createStory))
	mcp.AddTool(server, &mcp.Tool{
		Name:         "create_spike",
		OutputSchema: answeredItem,
		Description: "Create a spike, pending, at the end of an iteration of a project of this repository, " +
			"after its stories and spikes, and return it. A spike is a time-boxed experiment that answers " +
			"stated uncertainties and ends with a discovery, given when it is concluded." + labelNotAWord,
		InputSchema: createSpikeSchema(),
	}, withWorkspace(opened, createSpike))
	mcp.AddTool(server, &mcp.Tool{
		Name: "read_backlog",
		Description: "Read the label of a project of this repository, the one given or else the only open one, " +
			"and its open iterations, in the order they were created, " +
			"each with its pending and in-progress stories and spikes in their one order (type, label, title, " +
			"status, the points of a story or the time box of a spike, and who started it) and the number of its " +
			"done and discarded items, and the number of its closed iterations, which are not listed. Changes nothing.",
	}, withWorkspace(opened, readBacklog))
	mcp.AddTool(server, &mcp.Tool{
		Name: "read_iterations",
		Description: "Read the label of a project of this repository, the one given or else the only open one, " +
			"and every iteration of it, open and closed, in the order they were created, each with its label, title, " +
			"status, dates, how it ended and the reason when closed, how many of its stories and spikes are " +
			"pending, in progress, done and discarded, and text_place, where the file of its text is, relative to " +
			"the folder of the project, once the text is written. Changes nothing.",
	}, withWorkspace(opened, readIterations))
	mcp.AddTool(server, &mcp.Tool{
		Name: "read_iteration",
		Description: "Read one iteration of a project of this repository, open or closed, named by its label: its " +
			"title, status, dates, how it ended and the reason when closed, and all its stories and spikes in their " +
			"one order, done and discarded included (type, label, title, status, the points of a story or the time " +
			"box of a spike, and who started it). The iteration and each item whose text is written have text_place, " +
			"where the file of the text is, relative to the folder of the project. Changes nothing.",
	}, withWorkspace(opened, readIteration))
	mcp.AddTool(server, &mcp.Tool{
		Name:         "read_item",
		OutputSchema: answeredItem,
		Description: "Read one story or spike of a project of this repository, whole, with its type, its iteration, " +
			"its dates and its document, whatever its status, named by its label, unique in the project, and " +
			"text_place, where the file of its text is, relative to the folder of the project, once the text is " +
			"written. Changes nothing.",
	}, withWorkspace(opened, readItem))
	mcp.AddTool(server, &mcp.Tool{
		Name: "read_text",
		Description: "Read the text of one story, spike or iteration of a project of this repository: the prose kept " +
			"in a file apart from the record, such as the context, the refinement and the results of an item, or the " +
			"review and the lessons of an iteration. It answers the project, the type and the label of the record, " +
			"the absolute path of the file, the text whole, as it is in the file, and its version. A text not yet " +
			"written is answered empty, with the path where it will be and the version of the empty text. A done or " +
			"discarded item and a closed iteration are still read. A text whose file is not UTF-8 is refused; a person " +
			"reads it at the command line. Changes nothing.",
	}, withWorkspace(opened, readText))
	mcp.AddTool(server, &mcp.Tool{
		Name: "change_text",
		Description: "Write the text of one story, spike or iteration of a project of this repository, the prose that " +
			"read_text reads, and answer what read_text answers for the new text. Given the version answered by " +
			"read_text, the text given replaces the whole text; when the file changed since, by another agent or by " +
			"a person in an editor, nothing is written and the refusal carries the text as it is now, with its " +
			"version, to merge into and try again. Given append instead, the text given is added to the end of the " +
			"text exactly as given, with no version. A text not yet written is written with the version of the empty " +
			"text. The copy replaced is kept beside the file, with the suffix .previous, until the next write. A " +
			"done or discarded item and a closed iteration still have their text written. A text whose file is not " +
			"UTF-8 is neither replaced nor appended to, and is never answered; a person edits it at the command line.",
	}, withWorkspace(opened, changeText))
	mcp.AddTool(server, &mcp.Tool{
		Name:         "change_item_status",
		OutputSchema: answeredItem,
		Description: "Change the status of one story or spike of a project of this repository, named by its label, " +
			"unique in the project, and return it as it is after the change. A pending item may start " +
			"or close, an item in progress may go back to pending or close, and a done or discarded item never " +
			"changes again. Concluding a spike, the change to done, needs its discovery. Asking for the status the " +
			"item already has is refused, saying since when it has it and, for an item in progress, who started " +
			"it when known. It needs the version answered by the last read or change of the item, and answers " +
			"the next one; when the item changed since, the change is refused and the refusal carries the item " +
			"as it is now, with its version.",
	}, withWorkspace(opened, changeItemStatus))
	mcp.AddTool(server, &mcp.Tool{
		Name:         "change_item",
		OutputSchema: answeredItem,
		Description: "Change the title and the fields of the document of one story or spike of a project of this " +
			"repository, named by its label, unique in the project, and return it as it is after the change, " +
			"with its new version. Only what is given changes, and the result follows the rules of the creation. " +
			"It needs the version answered by the read the change is based on; when the item changed since, " +
			"the change is refused and the refusal carries the item as it is now, with its version. The label, " +
			"the type and the fields the server writes never change, and a done or discarded item is never edited.",
	}, withWorkspace(opened, changeItem))
	mcp.AddTool(server, &mcp.Tool{
		Name:         "change_item_position",
		OutputSchema: answeredItem,
		Description: "Place one story or spike of a project of this repository, named by its label, unique in the " +
			"project, before another item of its iteration, or at the end of the iteration when no other item is " +
			"named, and return it as it is after the move. Given an iteration, a pending item goes to that open " +
			"iteration instead; an item in progress stays in its iteration, and a done or discarded item never " +
			"moves. It needs the version answered by the last read or change of the item; when the item changed " +
			"since, the move is refused and the refusal carries the item as it is now, with its version. Moving " +
			"an item leaves the versions of the other items as they were. When the item goes to another iteration, " +
			"its text goes along to the folder of that iteration, and text_place with it; when the place there " +
			"already holds a file, the move is refused and nothing moves.",
	}, withWorkspace(opened, changeItemPosition))
	mcp.AddTool(server, &mcp.Tool{
		Name: "close_iteration",
		Description: "Close an iteration of a project of this repository, named by its label, and return it as " +
			"read_iteration answers it, without its items: with the date of the closing, the text_place of its text " +
			"once written, and how it ended: finished when every story and spike of it is done, ended when " +
			"at least one was discarded, which needs the reason; a reason with nothing discarded is refused. It " +
			"is refused while a story or spike of it is " +
			"pending or in progress, naming each. A closed iteration is no longer listed by read_backlog, " +
			"receives no story or spike and never reopens; its items are still read with read_item.",
	}, withWorkspace(opened, closeIteration))
	mcp.AddTool(server, &mcp.Tool{
		Name: "read_settings",
		Description: "Read where each artifact of a project of this repository lives: the project document, the " +
			"decisions, the contracts, the spikes and the texts of the items. Each comes with its key, its storage, " +
			"repository or local, its path as set, of a file for the project document and of a folder for the others, " +
			"and the path resolved: relative to the root of the repository when the storage is repository, absolute " +
			"in the local folder of the project when it is local. It also answers the language in which the records " +
			"are written: its mode, repository for the predominant language of the repository, user for the language " +
			"of the user, or fixed with the language named as it was written. The server only keeps the language: it " +
			"never detects one and never translates. It also answers the version of the settings, which " +
			"change_settings needs. A project with nothing set answers the defaults, and the language mode repository. " +
			"The texts of the items are always local. Changes nothing.",
	}, withWorkspace(opened, readSettings))
	mcp.AddTool(server, &mcp.Tool{
		Name: "change_settings",
		Description: "Change either where one artifact of a project of this repository lives, its storage and its " +
			"path, or the language in which its records are written, its mode and, for the mode fixed, the language; " +
			"one change, not both. It answers the settings as read_settings does. A change of a destination moves " +
			"no file: what is at the old destination stays there, and the answer says so. Texts of items already written keep their place, and only texts written " +
			"afterwards go under the new path of the item texts. The texts of the items are kept only in the local " +
			"folder of the project, because the server never reads or writes files of the repository, so the storage " +
			"repository is refused for them. The server never reads or writes the project " +
			"document, the decisions, the contracts or the spikes: it only keeps and answers where they are. It needs " +
			"the version answered by read_settings; when the settings changed since, nothing changes and the refusal " +
			"carries the settings as they are now, with their version.",
	}, withWorkspace(opened, changeSettings))
	return server
}

type openedWorkspace struct {
	workspace core.Workspace
	err       error
}

func withWorkspace[In, Out any](opened openedWorkspace, act func(core.Workspace, In) (Out, error)) mcp.ToolHandlerFor[In, Out] {
	return func(_ context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		if opened.err != nil {
			var nothing Out
			return nil, nothing, opened.err
		}
		out, err := act(opened.workspace, in)
		return nil, out, err
	}
}

type createProjectArguments struct {
	Label string `json:"label" jsonschema:"label of the project, used as the name of its folder"`
}

func createProject(workspace core.Workspace, in createProjectArguments) (core.Project, error) {
	return workspace.CreateProject(in.Label)
}

type createIterationArguments struct {
	Project string `json:"project,omitempty" jsonschema:"label of the project; without it, the only open project of this repository"`
	Label   string `json:"label" jsonschema:"label of the iteration, unique in its project"`
	Title   string `json:"title" jsonschema:"title of the iteration"`
}

func createIteration(workspace core.Workspace, in createIterationArguments) (core.Iteration, error) {
	return workspace.CreateIteration(core.NewIteration{Project: in.Project, Label: in.Label, Title: in.Title})
}

type createStoryArguments struct {
	Project   string        `json:"project,omitempty" jsonschema:"label of the project; without it, the only open project of this repository"`
	Iteration string        `json:"iteration" jsonschema:"label of the iteration the story belongs to"`
	Label     string        `json:"label" jsonschema:"label of the story, unique in its project among its stories and spikes"`
	Title     string        `json:"title" jsonschema:"title of the story"`
	Document  storyDocument `json:"document"`
}

type storyDocument map[string]any

// The acceptance criteria are left out of "required", and the points have no type, so that a story
// without criteria or with points as text is refused by the core, whose message names the field and
// says where a time box belongs, rather than by the schema validation of the SDK.
func createStorySchema() *jsonschema.Schema {
	return itemSchema[createStoryArguments, storyDocument]("content of the story", map[string]*jsonschema.Schema{
		"acceptance_criteria": {
			Type: "array", Items: &jsonschema.Schema{Type: "string"},
			Description: "required: the acceptance criteria, one text each",
		},
		"points": {Description: "estimate, one of the numbers " + core.StoryPointScale + "; a time box belongs to a spike"},
		"theme":  {Type: "string", Description: "theme the story belongs to"},
		"origin": {Type: "string", Description: "where the story came from"},
	})
}

func createStory(workspace core.Workspace, in createStoryArguments) (core.Item, error) {
	return workspace.CreateStory(core.NewItem{
		Project: in.Project, Iteration: in.Iteration, Label: in.Label, Title: in.Title, Document: in.Document,
	})
}

type createSpikeArguments struct {
	Project   string        `json:"project,omitempty" jsonschema:"label of the project; without it, the only open project of this repository"`
	Iteration string        `json:"iteration" jsonschema:"label of the iteration the spike belongs to"`
	Label     string        `json:"label" jsonschema:"label of the spike, unique in its project among its stories and spikes"`
	Title     string        `json:"title" jsonschema:"title of the spike"`
	Document  spikeDocument `json:"document"`
}

type spikeDocument map[string]any

// The fields are left out of "required" so that a spike without them is refused by the core, whose
// message names the missing field, rather than by the schema validation of the SDK.
func createSpikeSchema() *jsonschema.Schema {
	return itemSchema[createSpikeArguments, spikeDocument]("content of the spike", map[string]*jsonschema.Schema{
		"uncertainties": {
			Type: "array", Items: &jsonschema.Schema{Type: "string"},
			Description: "required: the uncertainties the spike sets out to answer, one text each",
		},
		"time_box": {Type: "string", Description: `required: how long the spike may take, such as "2h" or "30min"`},
	})
}

func createSpike(workspace core.Workspace, in createSpikeArguments) (core.Item, error) {
	return workspace.CreateSpike(core.NewItem{
		Project: in.Project, Iteration: in.Iteration, Label: in.Label, Title: in.Title, Document: in.Document,
	})
}

func itemSchema[Arguments, Document any](content string, known map[string]*jsonschema.Schema) *jsonschema.Schema {
	schema, err := jsonschema.For[Arguments](&jsonschema.ForOptions{
		TypeSchemas: map[reflect.Type]*jsonschema.Schema{
			reflect.TypeFor[Document](): {
				Type:        "object",
				Description: content + "; fields beyond the known ones are kept as given",
				Properties:  known,
			},
		},
	})
	if err != nil {
		panic(err)
	}
	return schema
}

// No tool answers a deleted item, so the fields of a deletion are left out of what the tools advertise.
func answeredItemSchema() *jsonschema.Schema {
	schema, err := jsonschema.For[core.Item](nil)
	if err != nil {
		panic(err)
	}
	delete(schema.Properties, "status_before_deletion")
	delete(schema.Properties, "deleted_at")
	return schema
}

type readBacklogArguments struct {
	Project string `json:"project,omitempty" jsonschema:"label of the project; without it, the only open project of this repository"`
}

func readBacklog(workspace core.Workspace, in readBacklogArguments) (core.Backlog, error) {
	return workspace.ReadBacklog(in.Project)
}

func readIterations(workspace core.Workspace, in readBacklogArguments) (core.Iterations, error) {
	return workspace.ReadIterations(in.Project, "")
}

type readIterationArguments struct {
	Project string `json:"project,omitempty" jsonschema:"label of the project; without it, the only open project of this repository"`
	Label   string `json:"label" jsonschema:"label of the iteration, unique in its project"`
}

func readIteration(workspace core.Workspace, in readIterationArguments) (core.WholeIteration, error) {
	return workspace.ReadIteration(in.Project, in.Label)
}

type readItemArguments struct {
	Project string `json:"project,omitempty" jsonschema:"label of the project; without it, the only open project of this repository"`
	Label   string `json:"label" jsonschema:"label of the story or spike, unique in its project"`
}

func readItem(workspace core.Workspace, in readItemArguments) (core.Item, error) {
	return workspace.ReadItem(core.ItemLabels{Project: in.Project, Label: in.Label})
}

type readTextArguments struct {
	Project string `json:"project,omitempty" jsonschema:"label of the project; without it, the only open project of this repository"`
	Label   string `json:"label" jsonschema:"label of the story, spike or iteration"`
	Type    string `json:"type,omitempty" jsonschema:"story, spike or iteration; without it, the label is of a story or spike, and a story or spike given is checked against the record"`
}

// A text that is not UTF-8 would reach the assistant with replacement characters and the version of
// the real bytes, so a write of it back would damage the file without any refusal.
func readText(workspace core.Workspace, in readTextArguments) (core.Text, error) {
	text, err := workspace.ReadText(core.ItemLabels{Project: in.Project, Label: in.Label, Type: in.Type})
	if err == nil {
		err = text.RefuseUnlessUTF8([]byte(text.Text))
	}
	if err != nil {
		return core.Text{}, err
	}
	return text, nil
}

type changeTextArguments struct {
	Project string `json:"project,omitempty" jsonschema:"label of the project; without it, the only open project of this repository"`
	Label   string `json:"label" jsonschema:"label of the story, spike or iteration"`
	Type    string `json:"type,omitempty" jsonschema:"story, spike or iteration; without it, the label is of a story or spike, and a story or spike given is checked against the record"`
	Text    string `json:"text" jsonschema:"the whole new text, or what is added to its end with append"`
	Version string `json:"version,omitempty" jsonschema:"the version of the text answered by read_text or by the last change_text; required unless append is given"`
	Append  bool   `json:"append,omitempty" jsonschema:"add the text to the end of the text instead of replacing it, with no version"`
}

func changeText(workspace core.Workspace, in changeTextArguments) (core.Text, error) {
	return workspace.ChangeText(core.TextChange{
		Project: in.Project, Label: in.Label, Type: in.Type, Text: in.Text, Version: in.Version, Append: in.Append,
		OnlyUTF8: true,
	})
}

// The status is free text rather than an enumeration so that an unknown one is refused by the core,
// whose message lists the valid statuses, rather than by the schema validation of the SDK.
type changeItemStatusArguments struct {
	Project   string `json:"project,omitempty" jsonschema:"label of the project; without it, the only open project of this repository"`
	Label     string `json:"label" jsonschema:"label of the story or spike, unique in its project"`
	Version   string `json:"version" jsonschema:"the version of the item as it was last read or changed"`
	Status    string `json:"status" jsonschema:"the new status: pending, in_progress, done or discarded"`
	Reason    string `json:"reason,omitempty" jsonschema:"why the item is discarded; required to discard it and refused with any other status"`
	Discovery string `json:"discovery,omitempty" jsonschema:"what the spike found out; required to conclude a spike, the change to done, and refused for a story or with any other status"`
	By        string `json:"by,omitempty" jsonschema:"who makes the change, as free text such as an id or a name; kept as started_by when the item starts, and only informative"`
}

func changeItemStatus(workspace core.Workspace, in changeItemStatusArguments) (core.Item, error) {
	return workspace.ChangeItemStatus(core.StatusChange{
		Project: in.Project, Label: in.Label, Version: in.Version, Status: in.Status, Reason: in.Reason,
		Discovery: in.Discovery, By: in.By,
	})
}

type changeItemArguments struct {
	Project  string         `json:"project,omitempty" jsonschema:"label of the project; without it, the only open project of this repository"`
	Label    string         `json:"label" jsonschema:"label of the story or spike, unique in its project"`
	Version  string         `json:"version" jsonschema:"the version of the item as it was read"`
	Title    string         `json:"title,omitempty" jsonschema:"the new title; without it, the title stays"`
	Document map[string]any `json:"document,omitempty" jsonschema:"the fields of the document to change, each with its new value; the fields not given stay"`
}

func changeItem(workspace core.Workspace, in changeItemArguments) (core.Item, error) {
	return workspace.ChangeItem(core.ItemChange{
		Project: in.Project, Label: in.Label, Version: in.Version, Title: in.Title, Document: in.Document,
	})
}

type changeItemPositionArguments struct {
	Project   string `json:"project,omitempty" jsonschema:"label of the project; without it, the only open project of this repository"`
	Label     string `json:"label" jsonschema:"label of the story or spike to move, unique in its project"`
	Version   string `json:"version" jsonschema:"the version of the item as it was last read or changed"`
	Before    string `json:"before,omitempty" jsonschema:"label of the item it goes before, in the iteration it goes to; without it, it goes to the end of that iteration"`
	Iteration string `json:"iteration,omitempty" jsonschema:"label of the open iteration a pending item goes to; without it, it stays in its own"`
}

func changeItemPosition(workspace core.Workspace, in changeItemPositionArguments) (core.Item, error) {
	return workspace.ChangeItemPosition(core.ItemMove{
		Project: in.Project, Label: in.Label, Version: in.Version, Before: in.Before, Iteration: in.Iteration,
	})
}

type closeIterationArguments struct {
	Project string `json:"project,omitempty" jsonschema:"label of the project; without it, the only open project of this repository"`
	Label   string `json:"label" jsonschema:"label of the iteration to close"`
	Reason  string `json:"reason,omitempty" jsonschema:"required when a story or spike of the iteration was discarded, and refused otherwise: what was not delivered and why, or that the discarded item was replaced by another"`
}

func closeIteration(workspace core.Workspace, in closeIterationArguments) (core.Iteration, error) {
	return workspace.CloseIteration(core.IterationClosing{Project: in.Project, Label: in.Label, Reason: in.Reason})
}

func readSettings(workspace core.Workspace, in readBacklogArguments) (core.Settings, error) {
	return workspace.ReadSettings(in.Project)
}

// The artifact, the storage and the language mode are free text rather than enumerations, and none of
// them is required by the schema, so that an unknown value or a missing one is refused by the core, whose
// message says what is accepted, rather than by the schema validation of the SDK.
type changeSettingsArguments struct {
	Project      string `json:"project,omitempty" jsonschema:"label of the project; without it, the only open project of this repository"`
	Artifact     string `json:"artifact,omitempty" jsonschema:"the artifact whose destination changes: project_document, decisions, contracts, spikes or item_texts"`
	Storage      string `json:"storage,omitempty" jsonschema:"repository or local; only local for item_texts"`
	Path         string `json:"path,omitempty" jsonschema:"relative to the root of the repository, or to the local folder of the project when the storage is local, and staying inside it; of a file for project_document, of a folder for the others"`
	LanguageMode string `json:"language_mode,omitempty" jsonschema:"the language in which the records are written: repository for the predominant language of the repository, user for the language of the user, fixed for the language named in language"`
	Language     string `json:"language,omitempty" jsonschema:"the name of the language, only with the mode fixed; kept as written"`
	Version      string `json:"version" jsonschema:"the version of the settings answered by read_settings"`
}

func changeSettings(workspace core.Workspace, in changeSettingsArguments) (core.Settings, error) {
	return workspace.ChangeSettings(core.SettingsChange{
		Project: in.Project, Artifact: in.Artifact, Storage: in.Storage, Path: in.Path,
		LanguageMode: in.LanguageMode, Language: in.Language, Version: in.Version,
	})
}
