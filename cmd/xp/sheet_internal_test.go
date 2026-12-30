package main

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func fieldsOfTheJSON(of reflect.Type) (names []string) {
	for n := range of.NumField() {
		field := of.Field(n)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		switch {
		case field.Anonymous && name == "":
			names = append(names, fieldsOfTheJSON(field.Type)...)
		case name != "-":
			names = append(names, name)
		}
	}
	return names
}

func TestEachFieldThatTheJSONHasOfARowIsAColumnOrIsLeftOutByChoice(t *testing.T) {
	onlyWithSections := append(fieldsOfTheJSON(reflect.TypeFor[core.ChosenSections]()), "missing_sections", "is_unreadable")

	for _, list := range []struct {
		row          reflect.Type
		columns      []string
		added, apart []string
	}{
		{reflect.TypeFor[core.BacklogItem](), sheetOfBacklog(core.Backlog{}, nil).columns, []string{"iteration", "state"}, nil},
		{reflect.TypeFor[core.ListedItem](), sheetOfItems(nil).columns, nil, slices.Concat(onlyWithSections, []string{"line"})},
		{reflect.TypeFor[core.ListedItem](), sheetOfFoundItems(nil).columns, nil, onlyWithSections},
		{reflect.TypeFor[core.DeletedItem](), sheetOfDeletedItems(nil).columns, nil, nil},
		{reflect.TypeFor[core.ListedIteration](), sheetOfIterations(nil).columns, nil, []string{"project"}},
		{reflect.TypeFor[core.ListedProject](), sheetOfProjects(nil).columns, nil, []string{"problems"}},
	} {
		got := slices.Sorted(slices.Values(append(slices.Clone(list.columns), list.apart...)))
		want := slices.Sorted(slices.Values(append(fieldsOfTheJSON(list.row), list.added...)))
		if !slices.Equal(got, want) {
			t.Errorf("of %v there are the columns and what is left out\n%v\nwant the fields of the JSON and what is added\n%v", list.row, got, want)
		}
	}
}
