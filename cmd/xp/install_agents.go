package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/skills"
)

// unchanged is what writeAgent answers of a file that was already as xp writes it.
const unchanged = "Unchanged"

// agentMark opens the first line of every agent file xp writes, after the line that opens the front matter
// of an agent of Claude Code: a file without it there was written by someone else and is left as it is.
const agentMark = "# Installed by xp"

// The roles the skill delegates to, in the order an install reports them.
var agentRoles = []string{"writer", "reviewer"}

// agent is one role of the pair as the binary carries it, with the names of the skill already in place.
type agent struct {
	name, description, tools, instructions string
}

// assistant is where one assistant reads its agents, and how it writes one.
type assistant struct {
	title, extension string
	agents           func(home string) string
	render           func(agent agent, mark string) ([]byte, error)
}

var assistants = []assistant{
	{"Claude Code", ".md", func(home string) string { return filepath.Join(home, ".claude", "agents") }, claudeAgent},
	{"Codex", ".toml", codexAgents, codexAgent},
}

// codexAgents is where Codex reads its agents: under CODEX_HOME when it is set, as Codex itself does.
func codexAgents(home string) string {
	if codexHome := os.Getenv("CODEX_HOME"); codexHome != "" {
		return filepath.Join(codexHome, "agents")
	}
	return filepath.Join(home, ".codex", "agents")
}

// installAgents writes the writer and the reviewer of the skill named skill, installed in installed, for
// each assistant, and tells in told what it did with each file. update is the command that installs them again.
func installAgents(home, skill, installed, update string, told *core.Setup) error {
	mark := agentMark + " " + buildDescription() + `; "` + update + `" writes this file again.`
	for _, role := range agentRoles {
		agent, err := carriedAgent(role, skill, filepath.Join(installed, "references"), serversOfClaudeCode(home))
		if err != nil {
			return err
		}
		for _, assistant := range assistants {
			content, err := assistant.render(agent, mark)
			if err != nil {
				return err
			}
			path := filepath.Join(assistant.agents(home), agent.name+assistant.extension)
			done, err := writeAgent(path, content)
			if err != nil {
				return err
			}
			described := fmt.Sprintf("the agent %s for %s in %s", agent.name, assistant.title, path)
			switch done {
			case "":
				told.Left = append(told.Left, fmt.Sprintf("left %s as it is, as xp did not write it: remove it and run %s again to install the agent %s for %s there",
					path, update, agent.name, assistant.title))
			case unchanged:
				told.InPlace = append(told.InPlace, described)
			default:
				told.Done = append(told.Done, done+" "+described)
			}
		}
	}
	return nil
}

// serversOfClaudeCode answers every tool of this server as an agent of Claude Code asks for them. Codex gives to its
// agents the servers of the session.
func serversOfClaudeCode(home string) string {
	var tools []string
	for _, name := range thisMachine(home).NamesInClaudeCode() {
		tools = append(tools, "mcp__"+name+"__*")
	}
	return strings.Join(tools, ", ")
}

// carriedAgent reads the role from the binary and puts in it the name of the skill, the path of its references and
// the tools of the server.
func carriedAgent(role, skill, references, server string) (agent, error) {
	carried, err := fs.ReadFile(skills.Agents, "agents/"+role+".md")
	if err != nil {
		return agent{}, err
	}
	text := strings.NewReplacer("{{skill}}", skill, "{{references}}", references, "{{server}}", server).Replace(string(carried))
	rest, opened := strings.CutPrefix(text, "---\n")
	head, body, closed := strings.Cut(rest, "\n---\n")
	if !opened || !closed {
		return agent{}, fmt.Errorf("the carried agent %s has no front matter", role)
	}
	carriedAgent := agent{name: skill + "-" + role, instructions: body}
	for line := range strings.SplitSeq(head, "\n") {
		key, value, _ := strings.Cut(line, ": ")
		switch key {
		case "description":
			carriedAgent.description = value
		case "tools":
			carriedAgent.tools = value
		}
	}
	return carriedAgent, nil
}

func claudeAgent(agent agent, mark string) ([]byte, error) {
	return fmt.Appendf(nil, "---\n%s\nname: %s\ndescription: %s\ntools: %s\n---\n%s",
		mark, agent.name, strconv.Quote(agent.description), agent.tools, agent.instructions), nil
}

func codexAgent(agent agent, mark string) ([]byte, error) {
	fields, err := toml.Marshal(struct {
		Name                  string `toml:"name"`
		Description           string `toml:"description"`
		DeveloperInstructions string `toml:"developer_instructions,multiline"`
	}{agent.name, agent.description, agent.instructions})
	if err != nil {
		return nil, err
	}
	return append([]byte(mark+"\n"), fields...), nil
}

// writeAgent writes content to path unless something xp did not write is there, and answers what it did:
// "Installed", "Updated", unchanged, or nothing when it left what is there as it was. A link is never
// followed, whatever it points to.
func writeAgent(path string, content []byte) (string, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "Installed", replaceAgent(path, content)
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", nil
	}
	earlier, err := os.ReadFile(path)
	switch {
	case err != nil:
		return "", err
	case !bytes.HasPrefix(bytes.TrimPrefix(earlier, []byte("---\n")), []byte(agentMark+" ")):
		return "", nil
	case bytes.Equal(earlier, content):
		return unchanged, nil
	}
	return "Updated", replaceAgent(path, content)
}

// replaceAgent writes content whole to a temporary file beside path and only then puts it in its place,
// so that a failure half way leaves the file of before as it was.
func replaceAgent(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return inuse.Refused(path, err)
	}
	file, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.installing-by-xp")
	if err != nil {
		return inuse.Refused(path, err)
	}
	written := errors.Join(writeAgentContent(file, content), file.Chmod(0o644), file.Close())
	if written == nil {
		written = inuse.Replace(file.Name(), path, nil)
	}
	if written != nil {
		return errors.Join(written, os.Remove(file.Name()))
	}
	return nil
}

var writeAgentContent = func(file *os.File, content []byte) error {
	_, err := file.Write(content)
	return err
}
