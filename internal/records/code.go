package records

import "regexp"

const code = "code"

// Code is where a spike has its code in the repository of the code. The folder is in the field because the
// setting and the number of the spike, which give it, may be others later.
type Code struct {
	Branch string
	Commit string
	Folder string
}

// No name of a branch has a colon. The other limits are of what YAML reads whole with no quotes.
var writtenCode = regexp.MustCompile(`^([\pL\pN_.][^\s:]*)@([0-9a-f]{7,64})(?::([^\s:#](?:[^\n:#]*[^\s:#])?))?$`)

// ParseCode answers false for a text that is not <branch>@<commit> or <branch>@<commit>:<folder>.
func ParseCode(text string) (Code, bool) {
	found := writtenCode.FindStringSubmatch(text)
	if found == nil {
		return Code{}, false
	}
	return Code{Branch: found[1], Commit: found[2], Folder: found[3]}, true
}

func (c Code) String() string {
	text := c.Branch + "@" + c.Commit
	if c.Folder != "" {
		text += ":" + c.Folder
	}
	return text
}

func aCode(value string) string {
	if _, isCode := ParseCode(value); isCode {
		return ""
	}
	return "the branch and the commit, such as spike/probe@1a2b3c4, and the folder when it is not the usual one, as in spike/probe@1a2b3c4:spikes/K074"
}
