// Throwaway spike: reports what a stdio MCP server can learn about the checkout the
// assistant is working in. Usage: probe <log-file>
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var started = time.Now().Format(time.RFC3339Nano)

type report struct {
	Stage           string            `json:"stage"`
	PID             int               `json:"pid"`
	Started         string            `json:"process_started"`
	GitCommonDir    string            `json:"git_common_dir"`
	WorkingDir      string            `json:"working_dir"`
	GitTopLevel     string            `json:"git_top_level"`
	GitOrigin       string            `json:"git_origin"`
	Env             map[string]string `json:"env"`
	EnvNames        []string          `json:"env_names"`
	Client          string            `json:"client,omitempty"`
	ProtocolVersion string            `json:"protocol_version,omitempty"`
	Capabilities    any               `json:"client_capabilities,omitempty"`
	RootsDeclared   bool              `json:"roots_capability_declared"`
	Roots           []string          `json:"roots"`
	RootsVia        string            `json:"roots_via,omitempty"`
	RootsError      string            `json:"roots_error,omitempty"`
}

func git(args ...string) string {
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		return "error: " + strings.TrimSpace(string(out))
	}
	return strings.TrimSpace(string(out))
}

func isSecret(name string) bool {
	for _, marker := range []string{"TOKEN", "KEY", "SECRET", "PASSWORD", "AUTH"} {
		if strings.Contains(name, marker) {
			return true
		}
	}
	return false
}

func isRelevant(name string) bool {
	if name == "PWD" || name == "OLDPWD" {
		return true
	}
	for _, prefix := range []string{"CLAUDE", "CODEX", "MCP"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func snapshot(stage string) report {
	wd, err := os.Getwd()
	if err != nil {
		wd = "error: " + err.Error()
	}
	r := report{
		Stage:        stage,
		PID:          os.Getpid(),
		Started:      started,
		GitCommonDir: git("rev-parse", "--path-format=absolute", "--git-common-dir"),
		WorkingDir:   wd,
		GitTopLevel:  git("rev-parse", "--show-toplevel"),
		GitOrigin:    git("remote", "get-url", "origin"),
		Env:          map[string]string{},
		Roots:        []string{},
	}
	for _, entry := range os.Environ() {
		name, value, _ := strings.Cut(entry, "=")
		r.EnvNames = append(r.EnvNames, name)
		if isRelevant(name) && !isSecret(name) {
			r.Env[name] = value
		}
	}
	sort.Strings(r.EnvNames)
	return r
}

func withClient(r report, ss *mcp.ServerSession) report {
	if params := ss.InitializeParams(); params != nil {
		r.ProtocolVersion = params.ProtocolVersion
		if params.ClientInfo != nil {
			r.Client = params.ClientInfo.Name + " " + params.ClientInfo.Version
		}
		r.Capabilities = params.Capabilities
		// The deprecated Roots field marshals as "roots":{} even when the client
		// declared nothing, so only RootsV2 tells whether the capability is there.
		r.RootsDeclared = params.Capabilities != nil && params.Capabilities.RootsV2 != nil
	}
	return r
}

func withLegacyRoots(r report, ss *mcp.ServerSession) report {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := ss.ListRoots(ctx, nil)
	if err != nil {
		r.RootsError = err.Error()
		return r
	}
	r.RootsVia = "standalone roots/list request"
	return withRoots(r, res)
}

func withRoots(r report, res *mcp.ListRootsResult) report {
	for _, root := range res.Roots {
		r.Roots = append(r.Roots, root.URI)
	}
	return r
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: probe <log-file>")
		os.Exit(2)
	}
	logFile, err := os.OpenFile(os.Args[1], os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		log.Fatal(err)
	}
	defer logFile.Close()
	record := func(r report) {
		line, _ := json.Marshal(r)
		fmt.Fprintln(logFile, string(line))
	}
	record(snapshot("process start"))

	server := mcp.NewServer(&mcp.Implementation{Name: "probe", Version: "0.0.0"}, &mcp.ServerOptions{
		InitializedHandler: func(_ context.Context, req *mcp.InitializedRequest) {
			// A server-to-client request issued inside the notification handler would
			// block the read loop that has to deliver its answer.
			go record(withLegacyRoots(withClient(snapshot("initialized"), req.Session), req.Session))
		},
	})
	server.AddTool(&mcp.Tool{
		Name:        "where_am_i",
		Description: "Reports the working directory, environment and roots the server sees.",
		InputSchema: json.RawMessage(`{"type":"object"}`),
	}, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		r := withClient(snapshot("tool call"), req.Session)
		if answer, ok := req.Params.InputResponses["roots"].(*mcp.ListRootsResult); ok {
			r.RootsVia = "multi round-trip input request"
			r = withRoots(r, answer)
		} else if len(req.Params.InputResponses) > 0 {
			r.RootsError = fmt.Sprintf("unexpected input response: %#v", req.Params.InputResponses)
		} else if r = withLegacyRoots(r, req.Session); strings.Contains(r.RootsError, "InputRequests") {
			record(r)
			return &mcp.CallToolResult{
				InputRequests: mcp.InputRequestMap{"roots": &mcp.ListRootsParams{}},
			}, nil
		}
		record(r)
		text, _ := json.MarshalIndent(r, "", "  ")
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(text)}}}, nil
	})
	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		fmt.Fprintln(logFile, "server stopped:", err)
	}
}
