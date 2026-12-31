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
