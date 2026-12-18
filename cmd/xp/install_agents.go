package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/br-arruda/xp-mcp-server/skills"
)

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
// each assistant, and says for each file what it did. update is the command that installs them again.
func installAgents(home, skill, installed, update string, stdout io.Writer) error {
	mark := agentMark + " " + buildDescription() + `; "` + update + `" writes this file again.`
	for _, role := range agentRoles {
		agent, err := carriedAgent(role, skill, filepath.Join(installed, "references"))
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
			if done == "" {
				_, err = fmt.Fprintf(stdout, "Left %s as it is, as xp did not write it: remove it and run %s again to install the agent %s for %s there\n",
					path, update, agent.name, assistant.title)
			} else {
				_, err = fmt.Fprintf(stdout, "%s the agent %s for %s in %s\n", done, agent.name, assistant.title, path)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// carriedAgent reads the role from the binary and puts in it the name of the skill and the path of its
// references.
func carriedAgent(role, skill, references string) (agent, error) {
	carried, err := fs.ReadFile(skills.Agents, "agents/"+role+".md")
	if err != nil {
		return agent{}, err
	}
	text := strings.NewReplacer("{{skill}}", skill, "{{references}}", references).Replace(string(carried))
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

// writeAgent writes content to path unless a file xp did not write is there, and answers what it did:
// "Installed", "Updated", "Unchanged", or nothing when it left the file as it was.
func writeAgent(path string, content []byte) (string, error) {
	earlier, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		return "Installed", os.WriteFile(path, content, 0o644)
	case err != nil:
		return "", err
	case !bytes.HasPrefix(bytes.TrimPrefix(earlier, []byte("---\n")), []byte(agentMark+" ")):
		return "", nil
	case bytes.Equal(earlier, content):
		return "Unchanged", nil
	}
	return "Updated", os.WriteFile(path, content, 0o644)
}
