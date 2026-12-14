package server

import (
	"context"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func New(workingDir string) *mcp.Server {
	workspace, _ := core.OpenWorkspace(workingDir)
	server := mcp.NewServer(&mcp.Implementation{Name: "xp", Version: "0.0.0"}, nil)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "create_project",
		Description: "Create a project of this repository, open, with the given label, and return it.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in createProjectArguments) (*mcp.CallToolResult, core.Project, error) {
		project, err := workspace.CreateProject(in.Label)
		return nil, project, err
	})
	return server
}

type createProjectArguments struct {
	Label string `json:"label" jsonschema:"label of the project, used as the name of its folder"`
}
