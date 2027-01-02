package core

import (
	"cmp"
	"fmt"
	"os"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/userhome"
)

const organizationVariable = "XP_ORGANIZATION"

type NoOrganization struct{ error }

func (n NoOrganization) Unwrap() error { return n.error }

func namedOrganization(given string) string { return cmp.Or(given, os.Getenv(organizationVariable)) }

func (w Workspace) findOrganization(given string) (string, error) {
	named := namedOrganization(given)
	if named != "" {
		return named, config.RefuseOrganization(named)
	}
	kept := w.byDefault.organization
	if w.byDefault.err != nil {
		kept = ""
	}
	if known := cmp.Or(kept, w.repository.Organization, w.config.DefaultOrganization); known != "" {
		return known, nil
	}
	here, err := w.config.Organizations()
	if err != nil {
		return "", err
	}
	if len(here) == 1 {
		return here[0], nil
	}
	return "", w.refuseWithoutOrganization(here)
}

func (w Workspace) refuseWithoutOrganization(here []string) error {
	home, err := userhome.Folder()
	if err != nil {
		return err
	}
	has := "this machine has the records of none"
	if len(here) > 0 {
		has = "this machine has the records of " + quoted(here)
	}
	why := w.whyNoIdentity()
	if w.byDefault.err != nil {
		why = w.byDefault.err.Error()
	}
	return NoOrganization{ArgumentError{
		Before:   why + ", and nothing else says the organization whose records to use: give ",
		Argument: "organization",
		After: fmt.Sprintf(", or set the variable %s, or be in a repository whose origin names it, or write default-organization in %s; %s",
			organizationVariable, config.File(home), has),
	}}
}
