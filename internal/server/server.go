package server

import (
	"context"
	"reflect"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func New(workingDir string) *mcp.Server {
	workspace, err := core.OpenWorkspace(workingDir)
	opened := openedWorkspace{workspace: workspace, err: err}
	server := mcp.NewServer(&mcp.Implementation{Name: "xp", Version: "0.0.0"}, nil)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "create_project",
		Description: "Create a project of this repository, open, with the given label, and return it.",
	}, withWorkspace(opened, createProject))
	mcp.AddTool(server, &mcp.Tool{
		Name:        "create_iteration",
		Description: "Create an iteration, open, in a project of this repository, and return it.",
	}, withWorkspace(opened, createIteration))
	mcp.AddTool(server, &mcp.Tool{
		Name: "create_story",
		Description: "Create a story, pending, at the end of an iteration of a project of this repository, " +
			"and return it.",
		InputSchema: createStorySchema(),
	}, withWorkspace(opened, createStory))
	mcp.AddTool(server, &mcp.Tool{
		Name: "read_backlog",
		Description: "Read the open iterations of a project of this repository, in the order they were created, " +
			"each with its pending and in-progress stories in order (label, title, status, points and who started it) " +
			"and the number of its done and discarded stories. Changes nothing.",
	}, withWorkspace(opened, readBacklog))
	mcp.AddTool(server, &mcp.Tool{
		Name: "read_item",
		Description: "Read one story of a project of this repository, whole, with its dates and its document, " +
			"whatever its status, named by the label of its iteration and its own label. Changes nothing.",
	}, withWorkspace(opened, readItem))
	mcp.AddTool(server, &mcp.Tool{
		Name: "change_item_status",
		Description: "Change the status of one story of a project of this repository, named by the label of its " +
			"iteration and its own label, and return it as it is after the change. A pending story may start or " +
			"close, a story in progress may go back to pending or close, and a done or discarded story never " +
			"changes again. Asking for the status the story already has is refused, saying since when it has it " +
			"and, for a story in progress, who started it when known.",
	}, withWorkspace(opened, changeItemStatus))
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
	Label     string        `json:"label" jsonschema:"label of the story, unique in its iteration"`
	Title     string        `json:"title" jsonschema:"title of the story"`
	Document  storyDocument `json:"document"`
}

type storyDocument map[string]any

// The acceptance criteria are left out of "required", and the points have no type, so that a story
// without criteria or with points as text is refused by the core, whose message names the field and
// says where a time box belongs, rather than by the schema validation of the SDK.
func createStorySchema() *jsonschema.Schema {
	text := &jsonschema.Schema{Type: "string"}
	schema, err := jsonschema.For[createStoryArguments](&jsonschema.ForOptions{
		TypeSchemas: map[reflect.Type]*jsonschema.Schema{
			reflect.TypeFor[storyDocument](): {
				Type:        "object",
				Description: "content of the story; fields beyond the known ones are kept as given",
				Properties: map[string]*jsonschema.Schema{
					"acceptance_criteria": {
						Type: "array", Items: text,
						Description: "required: the acceptance criteria, one text each",
					},
					"points": {Description: "estimate, as a number; a time box belongs to a spike"},
					"theme":  {Type: "string", Description: "theme the story belongs to"},
					"origin": {Type: "string", Description: "where the story came from"},
				},
			},
		},
	})
	if err != nil {
		panic(err)
	}
	return schema
}

func createStory(workspace core.Workspace, in createStoryArguments) (core.Item, error) {
	return workspace.CreateStory(core.NewItem{
		Project: in.Project, Iteration: in.Iteration, Label: in.Label, Title: in.Title, Document: in.Document,
	})
}

type readBacklogArguments struct {
	Project string `json:"project,omitempty" jsonschema:"label of the project; without it, the only open project of this repository"`
}

func readBacklog(workspace core.Workspace, in readBacklogArguments) (core.Backlog, error) {
	return workspace.ReadBacklog(in.Project)
}

type readItemArguments struct {
	Project   string `json:"project,omitempty" jsonschema:"label of the project; without it, the only open project of this repository"`
	Iteration string `json:"iteration" jsonschema:"label of the iteration the story belongs to"`
	Label     string `json:"label" jsonschema:"label of the story in its iteration"`
}

func readItem(workspace core.Workspace, in readItemArguments) (core.Item, error) {
	return workspace.ReadItem(core.ItemLabels{Project: in.Project, Iteration: in.Iteration, Label: in.Label})
}

// The status is free text rather than an enumeration so that an unknown one is refused by the core,
// whose message lists the valid statuses, rather than by the schema validation of the SDK.
type changeItemStatusArguments struct {
	Project   string `json:"project,omitempty" jsonschema:"label of the project; without it, the only open project of this repository"`
	Iteration string `json:"iteration" jsonschema:"label of the iteration the story belongs to"`
	Label     string `json:"label" jsonschema:"label of the story in its iteration"`
	Status    string `json:"status" jsonschema:"the new status: pending, in_progress, done or discarded"`
	Reason    string `json:"reason,omitempty" jsonschema:"why the story is discarded; required to discard it and refused with any other status"`
	By        string `json:"by,omitempty" jsonschema:"who makes the change, as free text such as an id or a name; kept as started_by when the story starts, and only informative"`
}

func changeItemStatus(workspace core.Workspace, in changeItemStatusArguments) (core.Item, error) {
	return workspace.ChangeItemStatus(core.StatusChange{
		Project: in.Project, Iteration: in.Iteration, Label: in.Label, Status: in.Status, Reason: in.Reason, By: in.By,
	})
}
