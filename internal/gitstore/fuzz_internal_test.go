package gitstore

import (
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/fuzztest"
)

// No target skips an input: the CI compares the tests that each system skipped.

// Git writes these answers, and only the names and the contents in them are of somebody else.
func FuzzTheNamesAndTheContentsThatGitAnswers(f *testing.F) {
	f.Add("acme/repo/sample/it01/S001.md", "acme/repo/sample/a\tb\nc é.md", "---\ntitle: a\n---\n", "")
	f.Add(" a", "\"b\\", "100644 blob 1\n", "\x00\n")
	f.Fuzz(func(t *testing.T, one, other, text, more string) {
		fuzztest.Limit(t)
		if one == "" || other == "" || one == other || strings.Contains(one+other, "\x00") {
			return
		}
		const first, second, none = "1a", "2b", "0000"
		listed := "100644 blob " + first + "\t" + one + "\x00120000 blob " + second + "\t" + other + "\x00"
		if got, want := entriesIn(listed), (entries{one: "100644 " + first, other: "120000 " + second}); !maps.Equal(got, want) {
			t.Errorf("the entries are %q, want %q", got, want)
		}
		told := uncommittedIn("?? a/"+one+"\x00!! a/"+other+"\x00", "a")
		if len(told) != 2 || told[0].file != one || told[0].ignored || told[1].file != other || !told[1].ignored {
			t.Errorf("what is not committed is %+v, want %q and, ignored, %q", told, one, other)
		}
		answer := fmt.Sprintf("%s blob %d\n%s\n%s blob %d\n%s\n", first, len(text), text, second, len(more), more)
		if texts, err := textsIn(answer, []string{first, none, second}); err != nil || string(texts[0]) != text || texts[1] != nil || string(texts[2]) != more {
			t.Errorf("the contents are %q, %v, want %q and %q", texts, err, text, more)
		}
	})
}

// A credential that is looked for has what no change of the message can put together: a space, a dot, a colon or a question mark.
var asACredential = regexp.MustCompile(`^[\pL\pN_@/%+!$&~=#-]{8,}$`)

// Words alone, which have no address and nothing else that is taken away.
var ofItsOwn = regexp.MustCompile(`^\pL+( \pL+)*$`)

func FuzzWhatGitSaysOfTheRemoteHasNoCredential(f *testing.F) {
	for _, said := range []string{
		"fatal: unable to access 'ADDRESS': Could not resolve host: example.com", "warning: a\nfatal: Authentication failed for 'ADDRESS'\n",
		"remote: the token SECRET is over\n! [rejected] main -> main", "ssh: Could not resolve hostname ESCAPED: -2\r\n", "https://ADDRESS@SECRET?SECRET", "the repository was not found",
	} {
		f.Add(said, "ana", "s3cret/of@ana")
		f.Add(said, "", "glpat-00%2F00")
	}
	f.Fuzz(func(t *testing.T, said, user, secret string) {
		fuzztest.Limit(t)
		if !asACredential.MatchString(secret) {
			return
		}
		address := url.URL{Scheme: "https", User: url.UserPassword(user, secret), Host: "example.com", Path: "/acme/records.git"}
		_, escaped, _ := strings.Cut(address.User.String(), ":")
		message := strings.NewReplacer("ADDRESS", address.String(), "ESCAPED", escaped, "SECRET", secret).Replace(said)
		if got := (Store{remote: address.String()}).said(gitFailure{message: message}); strings.Contains(got, secret) || strings.Contains(got, escaped) {
			t.Errorf("of the credential %q, or %q, in %q it says %q", secret, escaped, message, got)
		}
		if ofItsOwn.MatchString(said) && message == said && (user == "" || !strings.Contains(said, user)) && !strings.Contains(said, secret) && !strings.Contains(said, escaped) {
			if got := (Store{remote: address.String()}).said(gitFailure{message: "fatal: " + said + "\n"}); got != said {
				t.Errorf("of %q it says %q", said, got)
			}
		}
	})
}
