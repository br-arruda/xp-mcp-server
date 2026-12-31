package records

import (
	"regexp"
	"slices"

	"go.yaml.in/yaml/v4"
)

const likeRepositories = "the host, the organization and the name of each, such as [git.example.com/acme/shop]"

var repositoryName = regexp.MustCompile(`^[^\s/]+(?:/[^\s/]+){2,}$`)

func (i *inspection) checkRepositories(value *yaml.Node, name string) {
	if value.Tag == "!!null" {
		return
	}
	if value.Kind != yaml.SequenceNode {
		i.report(value.Line+1, "the field %q needs a list of repositories: %s", name, likeRepositories)
		return
	}
	for _, each := range value.Content {
		if each.Kind != yaml.ScalarNode || !repositoryName.MatchString(each.Value) {
			i.report(each.Line+1, "%q in the field %q is not a repository; write %s", each.Value, name, likeRepositories)
		} else if !slices.Contains(i.held.repositories, each.Value) {
			i.held.repositories = append(i.held.repositories, each.Value)
		}
	}
}

// Repositories answers those that the project touches: the one that its settings name for its documents, and the ones that
// its items name, but for the deleted ones.
func (p Project) Repositories() []string {
	var all []string
	if p.Settings.Repository != "" {
		all = append(all, p.Settings.Repository)
	}
	for _, item := range p.Items() {
		if item.Status != "deleted" {
			all = append(all, item.Repositories...)
		}
	}
	slices.Sort(all)
	return slices.Compact(all)
}
