package core_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestOriginNamesTheHostTheOrganizationAndTheRepository(t *testing.T) {
	for _, tc := range []struct {
		origin string
		want   core.Repository
	}{
		{"https://example.com/acme/sample.git", core.Repository{Host: "example.com", Organization: "acme", Name: "sample"}},
		{"https://example.com/acme/sample", core.Repository{Host: "example.com", Organization: "acme", Name: "sample"}},
		{"https://example.com/acme/sample/", core.Repository{Host: "example.com", Organization: "acme", Name: "sample"}},
		{"https://user:secret@example.com:8443/acme/sample.git", core.Repository{Host: "example.com", Organization: "acme", Name: "sample"}},
		{"git@example.com:acme/sample.git", core.Repository{Host: "example.com", Organization: "acme", Name: "sample"}},
		{"example.com:acme/sample", core.Repository{Host: "example.com", Organization: "acme", Name: "sample"}},
		{"ssh://git@example.com/acme/sample.git", core.Repository{Host: "example.com", Organization: "acme", Name: "sample"}},
		{"ssh://git@example.com:2222/acme/sample.git", core.Repository{Host: "example.com", Organization: "acme", Name: "sample"}},
		{"https://example.com/group/subgroup/sample.git", core.Repository{Host: "example.com", Organization: "group/subgroup", Name: "sample"}},
		{"git@example.com:group/subgroup/sample.git", core.Repository{Host: "example.com", Organization: "group/subgroup", Name: "sample"}},
	} {
		got, err := core.ParseOrigin(tc.origin)
		if err != nil {
			t.Errorf("ParseOrigin(%q) error = %v", tc.origin, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseOrigin(%q) = %+v, want %+v", tc.origin, got, tc.want)
		}
	}
}

func TestAnOriginThatDoesNotNameAnOrganizationAndARepositoryIsRefused(t *testing.T) {
	for _, origin := range []string{
		"",
		"https://example.com/sample.git",
		"git@example.com:sample.git",
		"https:///acme/sample.git",
		"/srv/git/acme/sample.git",
		"file:///srv/git/acme/sample.git",
		"ftp://example.com/acme/sample.git",
		"https://example.com/../../outside/sample.git",
		"git@example.com:acme/../../sample.git",
		"https://example.com/acme//sample.git",
		"https://example.com/acme/.git",
	} {
		if got, err := core.ParseOrigin(origin); err == nil {
			t.Errorf("ParseOrigin(%q) = %+v, want an error", origin, got)
		}
	}
}

func TestNoCredentialInTheOriginIsSaidNorTakenForAName(t *testing.T) {
	for _, origin := range []string{
		"https://user:secret@example.com/acme",
		"https://secret@example.com/acme/../sample",
		"https://user:secret%zz@example.com/acme/sample.git",
		"https://user:secret/more@example.com/acme/sample.git",
		"https://user/secret@example.com/acme/sample.git",
		"ftp://user:secret@example.com/acme/sample.git",
		"https://example.com/acme?token=secret",
		"user:secret@example.com:acme/sample.git",
		"user:secret@example.com:acme",
	} {
		got, err := core.ParseOrigin(origin)
		if err == nil {
			t.Errorf("ParseOrigin(%q) = %+v, want an error", origin, got)
		} else if strings.Contains(err.Error(), "secret") {
			t.Errorf("ParseOrigin(%q) said %q, want no credential in it", origin, err)
		}
	}
}
