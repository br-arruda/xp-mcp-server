package handover

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// The tables that the README gives to install xp with mise.
const (
	release   = "br-arruda/xp-mcp-server"
	toolAlias = "[tool_alias]\nxp = \"github:" + release + "\""
	settings  = "[settings]\nminimum_release_age_excludes = [\"xp\"]"
	toolsXP   = "[tools.xp]\nversion = \"latest\"\nbin = \"xp\""
)

// The files of a project that mise reads, as the table of https://mise.jdx.dev/configuration.html gives them, with the
// dotfiles and the local companions that its notes add. The files of an environment, as mise.production.toml, are
// left out, since they count only where MISE_ENV names them. The first that exists is the one to declare xp in.
var misePatterns = []string{"mise.toml", ".mise.toml", "mise.local.toml", ".mise.local.toml",
	"mise/config.toml", "mise/config.local.toml", "mise/conf.d/*/mise.toml", "mise/conf.d/*/mise.local.toml", "mise/conf.d/*.toml",
	".mise/config.toml", ".mise/config.local.toml", ".mise/conf.d/*/mise.toml", ".mise/conf.d/*/mise.local.toml", ".mise/conf.d/*.toml",
	".config/mise.toml", ".config/mise.local.toml", ".config/mise/mise.toml", ".config/mise/mise.local.toml",
	".config/mise/config.toml", ".config/mise/config.local.toml", ".config/mise/conf.d/*/mise.toml", ".config/mise/conf.d/*/mise.local.toml",
	".config/mise/conf.d/*.toml"}

// toolVersions names its tools, one a line, and takes the aliases of the other files; it alone does not say that the
// project uses mise, since asdf reads it too.
const toolVersions = ".tool-versions"

// miseFile reads the aliases as anything, since [alias] was once a table of versions of each tool.
type miseFile struct {
	Tools    map[string]any `toml:"tools"`
	Aliases  map[string]any `toml:"tool_alias"`
	Older    map[string]any `toml:"alias"`
	Settings struct {
		Excludes any `toml:"minimum_release_age_excludes"`
	} `toml:"settings"`
}

func (m Machine) mise() (Step, bool) {
	if m.Repository == "" {
		return Step{}, false
	}
	var files []string
	// The patterns are matched inside the repository, so that no mark in its path is taken for one of a pattern:
	// Windows has no escape for them.
	inside := os.DirFS(m.Repository)
	for _, pattern := range misePatterns {
		found, _ := fs.Glob(inside, pattern)
		for _, file := range found {
			files = append(files, filepath.Join(m.Repository, filepath.FromSlash(file)))
		}
	}
	if len(files) == 0 {
		return Step{}, false
	}
	var failures []error
	read := make([]miseFile, len(files))
	aliases := map[string]string{}
	var tools []string
	for n, file := range files {
		failures = append(failures, readFile(file, &read[n], toml.Unmarshal))
		read[n].aliasesInto(aliases)
		for tool := range read[n].Tools {
			tools = append(tools, tool)
		}
	}
	listed, err := toolsOf(filepath.Join(m.Repository, toolVersions))
	failures = append(failures, err)
	if slices.ContainsFunc(append(tools, listed...), func(tool string) bool { return isXP(tool, aliases) }) {
		return Step{}, false
	}
	first := read[0]
	var lines []string
	if first.alias("xp") != "github:"+release {
		lines = append(lines, toolAlias)
	}
	if excludes, _ := first.Settings.Excludes.([]any); !slices.Contains(excludes, any("xp")) {
		lines = append(lines, settings)
	}
	step := Step{What: "declare xp in " + files[0] + ", joining the tables it already has", State: Missing,
		Command: strings.Join(append(lines, toolsXP), "\n\n")}
	return step.unknownWhen(failures...), true
}

// toolsOf answers the tools that a .tool-versions names, nothing when there is none.
func toolsOf(file string) ([]string, error) {
	content, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", file, err)
	}
	var tools []string
	for line := range strings.Lines(string(content)) {
		line, _, _ = strings.Cut(line, "#")
		if fields := strings.Fields(line); len(fields) > 0 {
			tools = append(tools, fields[0])
		}
	}
	return tools, nil
}

func (f miseFile) aliasesInto(aliases map[string]string) {
	for _, table := range []map[string]any{f.Older, f.Aliases} {
		for tool, backend := range table {
			if backend, is := backend.(string); is {
				aliases[tool] = backend
			}
		}
	}
}

func isXP(tool string, aliases map[string]string) bool {
	_, backend, _ := strings.Cut(aliases[tool], ":")
	_, named, _ := strings.Cut(tool, ":")
	return tool == "xp" || named == release || backend == release
}

// alias answers the backend that tool stands for, or nothing when it is no alias of a tool.
func (f miseFile) alias(tool string) string {
	for _, aliases := range []map[string]any{f.Aliases, f.Older} {
		if backend, is := aliases[tool].(string); is {
			return backend
		}
	}
	return ""
}
