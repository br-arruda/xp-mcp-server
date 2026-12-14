package server

import (
	"context"

	"github.com/br-arruda/xp-mcp-server/internal/core"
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
