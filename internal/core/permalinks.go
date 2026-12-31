package core

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

var (
	// A branch may begin with such a name, and then goes on with a letter, a digit or a hyphen; the text around a link does not.
	fullCommit = regexp.MustCompile(`(?i)^([0-9a-f]{40}|[0-9a-f]{64})(\.patch|\.diff)?([^0-9a-z-]|$)`)
	anyLink    = regexp.MustCompile(`\[[^\]]*\]\([^)]*\)|https?://[^\s<>()]+`)
	// It may be the name of a commit, which git tells.
	hexadecimal = regexp.MustCompile(`(?i)\b[0-9a-f]{7,64}\b`)
)

// refuseNoPermalink judges what is written now and what is concluded now, never what was already there: a done item
// cannot be corrected. The content is the whole file, when it was given whole.
func (d *draft) refuseNoPermalink(held, written records.Item, content string) error {
	concludes := written.Status == statusDone && refuseIfClosed(held) == nil && held.Status != statusDeleted
	if !concludes && written.Decisions == held.Decisions && written.Result == held.Result {
		return nil
	}
	text := written.Decisions + "\n" + written.Result
	refused := append(d.workspace.linksThatMove(text, content), d.workspace.commitsWithNoLink(text, content)...)
	if len(refused) == 0 {
		return nil
	}
	return refused
}

// linksThatMove answers the links to a file, a folder or a commit, in the repository of the code and in the one of the
// records, that do not say the full commit.
func (w Workspace) linksThatMove(text, content string) (refused NotAccepted) {
	var repositories []Repository
	if w.isInRepository() {
		repositories = append(repositories, w.repository)
	}
	if ofRecords, err := parseOrigin(w.place().Remote); err == nil {
		repositories = append(repositories, ofRecords)
	}
	for _, repository := range repositories {
		name := regexp.QuoteMeta(repository.Organization + "/" + repository.Name)
		forms := regexp.QuoteMeta(repository.Host) + `(?::\d+)?/` + name + `(?:/-)?/(?:blob|tree|commits?|blame|raw)/`
		if strings.EqualFold(repository.Host, "github.com") {
			forms += `|raw\.githubusercontent\.com/` + name + `/`
		}
		links := regexp.MustCompile(`(?i)https?://(?:` + forms + `)([^\s/()<>\[\]"#?]+)[^\s()<>\[\]"]*`)
		for _, found := range links.FindAllStringSubmatch(text, -1) {
			if !fullCommit.MatchString(found[1]) {
				refused = append(refused, records.Problem{Line: lineOf(found[0], content), Text: fmt.Sprintf(
					"the link %s goes to %q, which may show another thing later; put there the full commit, of 40 characters", found[0], found[1])})
			}
		}
	}
	return refused
}

// commitsWithNoLink answers the commits of the repository of the code, as git knows them, that are named without the
// link that shows them. With no web address of the repository there is no link to ask for.
func (w Workspace) commitsWithNoLink(text, content string) (refused NotAccepted) {
	names := hexadecimal.FindAllString(anyLink.ReplaceAllString(text, " "), -1)
	if len(names) == 0 {
		return nil
	}
	origin, err := runGit(w.workingDir, "remote", "get-url", "origin")
	if err != nil {
		return nil
	}
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		full, err := runGit(w.workingDir, "rev-parse", "--verify", "--quiet", name+"^{commit}")
		address := gitstore.WebAddress(origin, full)
		// A branch may have such a name too, and it is no commit.
		if err != nil || address == "" || !strings.HasPrefix(full, strings.ToLower(name)) {
			continue
		}
		refused = append(refused, records.Problem{Line: lineOf(name, anyLink.ReplaceAllStringFunc(content, onlyLineEnds)),
			Text: fmt.Sprintf("the commit %s has no link; put this in its place: [%s](%s)", name, name, address)})
	}
	return refused
}

func onlyLineEnds(text string) string { return strings.Repeat("\n", strings.Count(text, "\n")) }

// lineOf answers 0 for what is not there.
func lineOf(part, content string) int {
	before, _, isThere := strings.Cut(content, part)
	if !isThere {
		return 0
	}
	return strings.Count(before, "\n") + 1
}
