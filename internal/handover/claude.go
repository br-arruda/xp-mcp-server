package handover

import (
	"encoding/json"
	"path/filepath"
	"slices"
)

type servers map[string]json.RawMessage

// claudeProject is what ~/.claude.json keeps of one folder.
type claudeProject struct {
	Servers servers `json:"mcpServers"`
	// The servers that the person turned off in /mcp, of the person or of this folder.
	Disabled []string `json:"disabledMcpServers"`
	// The servers of .mcp.json that the person refused.
	Refused []string `json:"disabledMcpjsonServers"`
}

func (m Machine) claudeCode() (Step, bool) {
	file := filepath.Join(m.Home, ".claude.json")
	if !exists(file) && !m.InPath("claude") {
		return Step{}, false
	}
	step := Step{What: "register " + m.Name + " in Claude Code", State: Missing,
		Command: "claude mcp add --scope user " + quoted(m.Name) + " -- " + quoted(m.Command) + " mcp"}
	var ofThePerson struct {
		Servers  servers                  `json:"mcpServers"`
		Projects map[string]claudeProject `json:"projects"`
	}
	var ofTheProject struct {
		Servers servers `json:"mcpServers"`
	}
	failures := []error{readFile(file, &ofThePerson, json.Unmarshal)}
	if m.Repository != "" {
		failures = append(failures, readFile(filepath.Join(m.Repository, ".mcp.json"), &ofTheProject, json.Unmarshal))
	}
	var here claudeProject
	for path, project := range ofThePerson.Projects {
		if m.Repository != "" && samePath(path, m.Repository) {
			here = project
		}
	}
	var off *Step
	for _, name := range append(m.serversIn(ofThePerson.Servers), m.serversIn(here.Servers)...) {
		if !slices.Contains(here.Disabled, name) {
			return Step{}, false
		}
		off = &Step{What: "turn on the server " + name + " of " + m.Name + ", turned off in this project, in the panel of Claude Code",
			State: Disabled, Command: "/mcp"}
	}
	for _, name := range m.serversIn(ofTheProject.Servers) {
		if !slices.Contains(here.Refused, name) {
			return Step{}, false
		}
		off = &Step{What: "approve again the server " + name + " of .mcp.json, which you refused, as Claude Code asks at its next start",
			State: Disabled, Command: "claude mcp reset-project-choices"}
	}
	if off != nil {
		return *off, true
	}
	return step.unknownWhen(failures...), true
}

// serversIn answers the names of the servers that are started with this program.
func (m Machine) serversIn(all servers) []string {
	var names []string
	for name, raw := range all {
		var server struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		}
		if json.Unmarshal(raw, &server) == nil && m.runs(server.Command, server.Args) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}
