package handover

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/samepath"
	"github.com/br-arruda/xp-mcp-server/internal/shell"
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
		Command: "codex mcp add " + shell.Word(m.Name) + " -- " + shell.Word(m.Command) + " mcp"}
	servers := codexServers{}
	ofThePerson, err := servers.layer(filepath.Join(home, "config.toml"))
	// Codex reads the file of a project only when the person trusts it, and then over theirs, the nearest file winning
	// key by key, as https://learn.chatgpt.com/docs/config-file/config-basic says.
	if err == nil && ofThePerson.trusts(m.Repository) {
		_, err = servers.layer(filepath.Join(m.Repository, ".codex", "config.toml"))
	}
	if err != nil {
		return step.unknownWhen(err), true
	}
	var off *Step
	for _, name := range slices.Sorted(maps.Keys(servers)) {
		server := servers[name]
		if server.Command == nil || server.Args == nil || !m.runs(*server.Command, *server.Args) {
			continue
		}
		if server.Enabled == nil || *server.Enabled {
			return Step{}, false
		}
		off = &Step{What: "turn on " + m.Name + " in Codex, in [mcp_servers." + name + "] of " + server.decidedIn + " in place of enabled = false",
			State: Disabled, Command: "enabled = true"}
	}
	if off != nil {
		return *off, true
	}
	return step, true
}

type codexConfig struct {
	Servers codexServers `toml:"mcp_servers"`
	// The folders that the person said whether to trust, by their path, as projects.<path>.trust_level of
	// https://learn.chatgpt.com/docs/config-file/config-reference says.
	Projects map[string]struct {
		TrustLevel string `toml:"trust_level"`
	} `toml:"projects"`
}

// trusts answers by the keys that Codex takes for the repository, as its normalized_project_trust_keys and
// decision_for_dir do: the path of the checkout with no link in it and then, in a worktree, the one of the main
// checkout. A key is compared as it is written, so one that goes through a link is of no repository.
// https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/config/src/loader/mod.rs
func (c codexConfig) trusts(repository string) bool {
	if repository == "" {
		return false
	}
	checkout := resolved(repository)
	for _, root := range []string{checkout, mainCheckoutOf(checkout)} {
		for _, key := range slices.Sorted(maps.Keys(c.Projects)) {
			if level := c.Projects[key].TrustLevel; level != "" && samepath.Is(key, root) {
				return level == "trusted"
			}
		}
	}
	return false
}

// mainCheckoutOf answers nothing for a checkout that is not a worktree, or that its main checkout does not know at the
// place where it is, as Codex does: https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/git-utils/src/trust.rs
func mainCheckoutOf(checkout string) string {
	folder := pathIn(filepath.Join(checkout, ".git"), "gitdir:")
	back, common := pathIn(filepath.Join(folder, "gitdir"), ""), pathIn(filepath.Join(folder, "commondir"), "")
	if folder == "" || back == "" || common == "" {
		return ""
	}
	worktrees := filepath.Dir(folder)
	isKnown := filepath.Base(worktrees) == "worktrees" && samePath(common, filepath.Dir(worktrees)) &&
		filepath.Base(back) == ".git" && samePath(filepath.Dir(back), checkout)
	main := filepath.Dir(filepath.Dir(worktrees))
	git := filepath.Join(main, ".git")
	if elsewhere := pathIn(git, "gitdir:"); elsewhere != "" {
		git = elsewhere
	}
	if !isKnown || !samePath(git, common) {
		return ""
	}
	return resolved(main)
}

// pathIn answers the path that a file of git holds after the prefix, or nothing when it holds none.
func pathIn(file, prefix string) string {
	content, err := os.ReadFile(file)
	path, isThere := strings.CutPrefix(strings.TrimSpace(string(content)), prefix)
	path = filepath.FromSlash(strings.TrimSpace(path))
	if err != nil || !isThere || path == "" {
		return ""
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(filepath.Dir(file), path)
	}
	return filepath.Clean(path)
}

type codexServers map[string]codexServer

// layer puts what file sets of each server over what the files before it set.
func (s codexServers) layer(file string) (codexConfig, error) {
	var config codexConfig
	if err := readFile(file, &config, toml.Unmarshal); err != nil {
		return config, err
	}
	for name, server := range config.Servers {
		if server.Enabled != nil {
			server.decidedIn = file
		}
		s[name] = server.over(s[name])
	}
	return config, nil
}

// codexServer has nil in each key that its file does not set, which is then the one of the file under it.
type codexServer struct {
	Command *string   `toml:"command"`
	Args    *[]string `toml:"args"`
	Enabled *bool     `toml:"enabled"`
	// The file that sets enabled, which is where the person turns the server on.
	decidedIn string
}

func (s codexServer) over(under codexServer) codexServer {
	if s.Command == nil {
		s.Command = under.Command
	}
	if s.Args == nil {
		s.Args = under.Args
	}
	if s.Enabled == nil {
		s.Enabled, s.decidedIn = under.Enabled, under.decidedIn
	}
	return s
}
