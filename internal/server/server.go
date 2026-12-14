package server

import (
	"context"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type tools struct {
	workspace    core.Workspace
	workspaceErr error
}

func New(workingDir string) *mcp.Server {
	workspace, err := core.OpenWorkspace(workingDir)
	tools := tools{workspace: workspace, workspaceErr: err}
	server := mcp.NewServer(&mcp.Implementation{Name: "xp", Version: "0.0.0"}, nil)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "create_project",
		Description: "Create a project of this repository, open, with the given label, and return it.",
	}, tools.createProject)
	return server
}

type createProjectArguments struct {
	Label string `json:"label" jsonschema:"label of the project, used as the name of its folder"`
}

func (t tools) createProject(_ context.Context, _ *mcp.CallToolRequest, in createProjectArguments) (*mcp.CallToolResult, core.Project, error) {
	if t.workspaceErr != nil {
		return nil, core.Project{}, t.workspaceErr
	}
	project, err := t.workspace.CreateProject(in.Label)
	return nil, project, err
}
