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

func (m Machine) claudeCode() []Step {
	file := filepath.Join(m.Home, ".claude.json")
	if !exists(file) && !m.InPath("claude") {
		return nil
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
	unreadOfThePerson := readFile(file, &ofThePerson, json.Unmarshal)
	failures := []error{unreadOfThePerson}
	if m.Repository != "" {
		failures = append(failures, readFile(filepath.Join(m.Repository, ".mcp.json"), &ofTheProject, json.Unmarshal))
	}
	here := m.projectIn(ofThePerson.Projects)
	var off []Step
	for _, name := range append(m.serversIn(ofThePerson.Servers), m.serversIn(here.Servers)...) {
		if !slices.Contains(here.Disabled, name) {
			return nil
		}
		off = []Step{{What: "turn on the server " + name + " of " + m.Name + ", turned off in this project, in the panel of Claude Code",
			State: Disabled, Command: "/mcp"}}
	}
	refusing, failed := m.settingsThatRefuse()
	failures = append(failures, failed...)
	// A file that was not read may be one that refuses a server of .mcp.json, as the one of the person keeps their answer.
	mayBeRefused := step.unknownWhen(append([]error{unreadOfThePerson}, failed...)...)
	for _, name := range m.serversIn(ofTheProject.Servers) {
		refused := refusing[name]
		switch {
		case slices.Contains(here.Refused, name):
			off = append(off, Step{What: "approve again the server " + name + " of .mcp.json, which you refused, as Claude Code asks at its next start",
				State: Disabled, Command: "claude mcp reset-project-choices"})
		case len(refused) == 0 && mayBeRefused.State == Unknown:
			return []Step{mayBeRefused}
		case len(refused) == 0:
			return nil
		}
		for _, settings := range refused {
			off = append(off, Step{What: "open " + settings + " and take the server " + name + " of .mcp.json out of its disabledMcpjsonServers",
				State: Disabled, Command: `"${EDITOR:-vi}" ` + quoted(settings)})
		}
	}
	if len(off) > 0 {
		return off
	}
	return []Step{step.unknownWhen(failures...)}
}

// projectIn answers what ~/.claude.json keeps of the repository; of two keys for it, the one written as it is comes first,
// and then the first in order, so that the answer does not change from one run to another.
func (m Machine) projectIn(projects map[string]claudeProject) claudeProject {
	if m.Repository == "" {
		return claudeProject{}
	}
	if project, found := projects[m.Repository]; found {
		return project
	}
	paths := make([]string, 0, len(projects))
	for path := range projects {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	for _, path := range paths {
		if samePath(path, m.Repository) {
			return projects[path]
		}
	}
	return claudeProject{}
}

// settingsThatRefuse answers, by server, the files of settings of the person and of the project that refuse it, any of
// which refuses it, as https://code.claude.com/docs/en/mcp says.
func (m Machine) settingsThatRefuse() (map[string][]string, []error) {
	files := []string{filepath.Join(m.Home, ".claude", "settings.json")}
	if m.Repository != "" {
		files = append([]string{filepath.Join(m.Repository, ".claude", "settings.local.json"), filepath.Join(m.Repository, ".claude", "settings.json")}, files...)
	}
	refusing := map[string][]string{}
	var failures []error
	for _, file := range files {
		var settings struct {
			Refused []string `json:"disabledMcpjsonServers"`
		}
		if err := readFile(file, &settings, json.Unmarshal); err != nil {
			failures = append(failures, err)
		}
		for _, name := range settings.Refused {
			refusing[name] = append(refusing[name], file)
		}
	}
	return refusing, failures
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
