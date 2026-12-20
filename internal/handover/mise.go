package handover

import (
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

// The files of a project that mise reads, as https://mise.jdx.dev/configuration.html lists them; the first that
// exists is the one to declare xp in.
var miseFiles = []string{"mise.toml", ".mise.toml", "mise.local.toml", ".mise.local.toml", "mise/config.toml", ".mise/config.toml",
	".config/mise.toml", ".config/mise/mise.toml", ".config/mise/config.toml"}

var miseFolders = []string{"mise/conf.d", ".mise/conf.d", ".config/mise/conf.d"}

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
	for _, name := range miseFiles {
		if file := filepath.Join(m.Repository, name); exists(file) {
			files = append(files, file)
		}
	}
	for _, folder := range miseFolders {
		found, _ := filepath.Glob(filepath.Join(m.Repository, folder, "*.toml"))
		files = append(files, found...)
	}
	if len(files) == 0 {
		return Step{}, false
	}
	var failures []error
	var first miseFile
	for n, file := range files {
		var read miseFile
		failures = append(failures, readFile(file, &read, toml.Unmarshal))
		if read.declaresXP() {
			return Step{}, false
		}
		if n == 0 {
			first = read
		}
	}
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

// alias answers the backend that tool stands for, or nothing when it is no alias of a tool.
func (f miseFile) alias(tool string) string {
	for _, aliases := range []map[string]any{f.Aliases, f.Older} {
		if backend, is := aliases[tool].(string); is {
			return backend
		}
	}
	return ""
}

func (f miseFile) declaresXP() bool {
	for tool := range f.Tools {
		_, backend, _ := strings.Cut(f.alias(tool), ":")
		_, named, _ := strings.Cut(tool, ":")
		if tool == "xp" || named == release || backend == release {
			return true
		}
	}
	return false
}
