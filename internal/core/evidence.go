package core

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

var fullCommit = regexp.MustCompile(`(?i)^([0-9a-f]{40}|[0-9a-f]{64})\b`)

// linkedRepositories answers whose links are evidence: the repository of the code and the one of the records.
func (w Workspace) linkedRepositories(label string) []Repository {
	all := []Repository{w.repository}
	if ofRecords, err := parseOrigin(w.config.Of(w.name(), label).Remote); err == nil {
		all = append(all, ofRecords)
	}
	return all
}

// linkToWhatMoves answers the first link to a file, a folder or a commit that does not say its full commit.
func linkToWhatMoves(repositories []Repository, text string) (link, reference string) {
	for _, repository := range repositories {
		links := regexp.MustCompile(`(?i)https?://` + regexp.QuoteMeta(repository.Host) + `(?::\d+)?/` +
			regexp.QuoteMeta(repository.Organization+"/"+repository.Name) + `(?:/-)?/(?:blob|tree|commits?)/([^\s/()<>\[\]"#?]+)[^\s()<>\[\]"]*`)
		for _, found := range links.FindAllStringSubmatch(text, -1) {
			if !fullCommit.MatchString(found[1]) {
				return found[0], found[1]
			}
		}
	}
	return "", ""
}

// refuseEvidence judges what is written now and what is concluded now, never what was already there: a done item
// cannot be corrected. The line is the one in the content, when it was given whole.
func (d *draft) refuseEvidence(held, written records.Item, content string) error {
	concludes := written.Status == statusDone && refuseIfClosed(held) == nil && held.Status != statusDeleted
	if !concludes && written.Decisions == held.Decisions && written.Result == held.Result {
		return nil
	}
	link, reference := linkToWhatMoves(d.linked, written.Decisions+"\n"+written.Result)
	if link == "" {
		return nil
	}
	line := 0
	if before, _, isThere := strings.Cut(content, link); isThere {
		line = strings.Count(before, "\n") + 1
	}
	return NotAccepted{{Line: line, Text: fmt.Sprintf("the link %s goes to %q, which may show another thing later; "+
		"put there the full commit, of 40 characters", link, reference)}}
}
