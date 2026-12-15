package core_test

import (
	"database/sql"
	"net/url"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheDatabaseRefusesALabelThatAStoryOrSpikeOrAnIterationOfTheProjectAlreadyHas(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createIteration(t, workspace, core.NewIteration{Label: "2", Title: "Second"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Story", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S1", Title: "Spike", Document: timeBoxed()})

	assertDuplicatesRefused(t, databaseOf(home, "feature-a"))
}

func TestADatabaseWrittenAt4bd4c88RefusesARepeatedLabelOnceAWriteOpensIt(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	database := databaseOf(home, "feature-a")
	copyFile(t, databaseAt4bd4c88, database)

	createIteration(t, workspace, core.NewIteration{Label: "9", Title: "Ninth"})

	assertDuplicatesRefused(t, database)
}

func assertDuplicatesRefused(t *testing.T, database string) {
	t.Helper()
	for name, insert := range map[string]string{
		"a story with the label of a story in another iteration": `INSERT INTO records (type, label, status, parent, created_at, updated_at, document)
			SELECT 'story', '1', 'pending', id, '', '', '{}' FROM records WHERE type = 'iteration' AND label = '2'`,
		"a spike with the label of a story": `INSERT INTO records (type, label, status, parent, created_at, updated_at, document)
			SELECT 'spike', '1', 'pending', id, '', '', '{}' FROM records WHERE type = 'iteration' AND label = '1'`,
		"a story with the label of a spike": `INSERT INTO records (type, label, status, parent, created_at, updated_at, document)
			SELECT 'story', 'S1', 'pending', id, '', '', '{}' FROM records WHERE type = 'iteration' AND label = '1'`,
		"an iteration with the label of an iteration": `INSERT INTO records (type, label, status, parent, created_at, updated_at, document)
			SELECT 'iteration', '1', 'open', id, '', '', '{}' FROM records WHERE type = 'project'`,
	} {
		if err := execBypassingTheProduct(t, database, insert); err == nil {
			t.Errorf("inserting %s straight through SQL error = nil, want the database to refuse it", name)
		}
	}
}

func execBypassingTheProduct(t *testing.T, database, statement string) error {
	t.Helper()
	db, err := sql.Open("sqlite", (&url.URL{
		Scheme: "file", OmitHost: true, Path: database, RawQuery: "_pragma=busy_timeout(5000)",
	}).String())
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, db)
	_, err = db.Exec(statement)
	return err
}
