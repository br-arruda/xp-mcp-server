package records

import "strings"

func settingsIn(fields map[string]string) Settings {
	settings := Settings{
		Worktrees:  fields["worktrees"],
		Visibility: fields["visibility"],
		Citations:  fields["citations"],
		Repository: fields["repository"],
		Language:   Language{Mode: fields["language.mode"], Language: fields["language.language"]},
		Storage:    map[string]Destination{},
		Sections:   map[string]string{},
	}
	for id, name := range englishSections {
		settings.Sections[id] = name
		if given := fields["sections."+id]; given != "" {
			settings.Sections[id] = given
		}
	}
	for name := range fields {
		rest, isStorage := strings.CutPrefix(name, "storage.")
		if artifact, _, isDestination := strings.Cut(rest, "."); isStorage && isDestination {
			settings.Storage[artifact] = Destination{
				Storage: fields["storage."+artifact+".storage"], Path: fields["storage."+artifact+".path"],
			}
		}
	}
	return settings
}
