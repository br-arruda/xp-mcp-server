package core_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/fuzztest"
)

func FuzzTheAddressOfTheRemote(f *testing.F) {
	const secret = "secret-of-ana"
	for _, address := range []string{
		"https://ana:SECRET@example.com:8443/acme/sample.git", "ssh://git@example.com:2222/acme/sample.git", "git@example.com:group/subgroup/sample.git",
		"https://user:SECRET%zz@example.com/acme/sample.git", "https://user/SECRET@example.com/acme/sample.git", "SECRET@example.com:acme",
		"https://example.com/acme?token=SECRET", "https://example.com/../../outside/sample.git", "/srv/git/acme/sample.git",
	} {
		f.Add(address)
	}
	f.Fuzz(func(t *testing.T, address string) {
		fuzztest.Limit(t)
		found, err := core.ParseOrigin(strings.ReplaceAll(address, "SECRET", secret))
		if err != nil {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("the refusal %q has the credential", err)
			}
			return
		}
		// They are the names of folders.
		for _, name := range append(strings.Split(found.Organization, "/"), found.Name) {
			if name == "" || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "\\@\x00") {
				t.Errorf("%q is taken for a name, in %+v", name, found)
			}
		}
		written := strings.ReplaceAll(address, "SECRET", secret)
		if strings.Contains(written, "://") {
			written, _ = url.PathUnescape(written)
		}
		ended := strings.NewReplacer(".git", "/", "?", "/", "#", "/")
		if whole := found.Organization + "/" + found.Name; written != "" && !strings.Contains(ended.Replace(written)+"/", ended.Replace(whole)+"/") {
			t.Errorf("%q is not in the address %q", whole, written)
		}
		if strings.ContainsAny(found.Host, ":@/") {
			return
		}
		if again, err := core.ParseOrigin(found.Host + ":" + found.Organization + "/" + found.Name + ".git"); err != nil || again != found {
			t.Errorf("the address of %+v is read as %+v, %v", found, again, err)
		}
	})
}
