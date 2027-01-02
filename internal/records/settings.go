package records

import (
	"path"
	"path/filepath"
	"strings"
)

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

// IsDocument answers whether a file, by its path in the folder that holds the projects, is where the settings keep among
// the records the project document, the decisions or the contract. What is beside the project document is one too, unless
// that is the folder of the whole project. What is in the folder of a type of record never is.
func (p Project) IsDocument(file string) bool {
	if strings.HasSuffix(file, "/") || RecordOf(file) != "" || TypeIn(file) != "" || strings.HasPrefix(file, path.Join(p.Label, iterationsFolder)+"/") {
		return false
	}
	for artifact, of := range p.Settings.Storage {
		if of.Storage != "local" || of.Path == "" || artifact == "spikes" {
			continue
		}
		place := path.Join(p.Label, filepath.ToSlash(of.Path))
		if file == place && artifact == "project_document" {
			return true
		}
		if artifact == "project_document" {
			if place = path.Dir(place); place == p.Label {
				continue
			}
		}
		if strings.HasPrefix(file, place+"/") {
			return true
		}
	}
	return false
}
