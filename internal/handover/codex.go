package handover

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/pelletier/go-toml/v2"
)

// agentsOfXP is the folder of the home of Codex that xp writes itself, which does not say that Codex is installed.
const agentsOfXP = "agents"

func (m Machine) codex() (Step, bool) {
	home := m.CodexHome
	if home == "" {
		home = filepath.Join(m.Home, ".codex")
	}
	entries, _ := os.ReadDir(home)
	if !slices.ContainsFunc(entries, func(entry fs.DirEntry) bool { return entry.Name() != agentsOfXP }) && !m.InPath("codex") {
		return Step{}, false
	}
	step := Step{What: "register " + m.Name + " in Codex", State: Missing,
		Command: "codex mcp add " + quoted(m.Name) + " -- " + quoted(m.Command) + " mcp"}
	file := filepath.Join(home, "config.toml")
	var config struct {
		Servers map[string]struct {
			Command string   `toml:"command"`
			Args    []string `toml:"args"`
			Enabled *bool    `toml:"enabled"`
		} `toml:"mcp_servers"`
	}
	if err := readFile(file, &config, toml.Unmarshal); err != nil {
		return step.unknownWhen(err), true
	}
	names := make([]string, 0, len(config.Servers))
	for name := range config.Servers {
		names = append(names, name)
	}
	slices.Sort(names)
	var off *Step
	for _, name := range names {
		server := config.Servers[name]
		if !m.runs(server.Command, server.Args) {
			continue
		}
		if server.Enabled == nil || *server.Enabled {
			return Step{}, false
		}
		off = &Step{What: "turn on " + m.Name + " in Codex, in [mcp_servers." + name + "] of " + file + " in place of enabled = false",
			State: Disabled, Command: "enabled = true"}
	}
	if off != nil {
		return *off, true
	}
	return step, true
}
