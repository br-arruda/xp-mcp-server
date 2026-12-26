package handover_test

import (
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
)

func TestTheNamesOfTheServerAreThoseOfEveryPlaceWhereItIsRegisteredAndTheOneThatXPSuggests(t *testing.T) {
	machine := aMachine(t)
	elsewhere := t.TempDir()
	write(t, filepath.Join(machine.Home, ".claude.json"), `{
		"mcpServers": {"records": {"command": "/opt/bin/xp", "args": ["mcp"]}, "xp-dev": {"command": "xp-dev", "args": ["mcp"]}},
		"projects": {`+strconv.Quote(elsewhere)+`: {"mcpServers": {"backlog": {"command": "xp", "args": ["mcp"]}}}}}`)
	write(t, filepath.Join(elsewhere, ".mcp.json"), `{"mcpServers": {"our xp, too": {"command": "xp", "args": ["mcp"]}}}`)
	write(t, filepath.Join(machine.Repository, ".mcp.json"), `{"mcpServers": {"here": {"command": "xp", "args": ["mcp"]}}}`)

	if got, want := machine.NamesInClaudeCode(), []string{"backlog", "here", "our_xp__too", "records", "xp"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the names are %q, want %q", got, want)
	}
}

func TestWhereClaudeCodeSaysNothingThatCanBeReadTheServerHasTheNameThatXPSuggests(t *testing.T) {
	machine := aMachine(t)
	write(t, filepath.Join(machine.Home, ".claude.json"), "{")

	if got := machine.NamesInClaudeCode(); !reflect.DeepEqual(got, []string{"xp"}) {
		t.Errorf("the names are %q, want xp alone", got)
	}
}
