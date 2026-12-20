package handover

import (
	"io/fs"
	"maps"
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
	files := []string{filepath.Join(home, "config.toml")}
	if m.Repository != "" {
		// Codex reads the file of a project that it trusts over the one of the person, as
		// https://learn.chatgpt.com/docs/config-file/config-basic says. Whether it trusts this one is not told here.
		files = append(files, filepath.Join(m.Repository, ".codex", "config.toml"))
	}
	servers := map[string]codexServer{}
	for _, file := range files {
		var config struct {
			Servers map[string]codexServer `toml:"mcp_servers"`
		}
		if err := readFile(file, &config, toml.Unmarshal); err != nil {
			return step.unknownWhen(err), true
		}
		for name, server := range config.Servers {
			server.file = file
			servers[name] = server
		}
	}
	var off *Step
	for _, name := range slices.Sorted(maps.Keys(servers)) {
		server := servers[name]
		if !m.runs(server.Command, server.Args) {
			continue
		}
		if server.Enabled == nil || *server.Enabled {
			return Step{}, false
		}
		off = &Step{What: "turn on " + m.Name + " in Codex, in [mcp_servers." + name + "] of " + server.file + " in place of enabled = false",
			State: Disabled, Command: "enabled = true"}
	}
	if off != nil {
		return *off, true
	}
	return step, true
}

type codexServer struct {
	Command string   `toml:"command"`
	Args    []string `toml:"args"`
	Enabled *bool    `toml:"enabled"`
	// The file that has the entry, which is where the person turns it on.
	file string
}
