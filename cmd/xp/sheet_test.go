package main_test

import (
	"encoding/csv"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// readSheet answers the rows as a program reads them, by the names of the columns.
func readSheet(t *testing.T, format, printed string) (columns []string, rows []map[string]string) {
	t.Helper()
	reader := csv.NewReader(strings.NewReader(printed))
	if format == "tsv" {
		reader.Comma = '\t'
	}
	lines, err := reader.ReadAll()
	if err != nil || len(lines) == 0 {
		t.Fatalf("reading the %s %q: %v", format, printed, err)
	}
	for _, line := range lines[1:] {
		row := map[string]string{}
		for n, cell := range line {
			row[lines[0][n]] = cell
		}
		rows = append(rows, row)
	}
	return lines[0], rows
}

// inCells has what the JSON answers as the cells of a row: nothing where the JSON has no field, and the numbers of a list
// with a space between them.
func inCells(record any, columns []string) map[string]string {
	cells := map[string]string{}
	for _, column := range columns {
		cells[column] = ""
	}
	for name, value := range record.(map[string]any) {
		cells[name] = strings.Trim(fmt.Sprint(value), "[]")
	}
	return cells
}

const hardTitle = "Día 1, \"quoted\"\tafter a tab\nand \x1b[31m ação"

func projectForSheets(t *testing.T) (checkout string) {
	checkout, _, _ = projectWithBlocks(t)
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--depends-on", "1,2", "--points", "3", "--tags", "cli,docs", "=1+1")
	mustRun(t, checkout, "create", "spike", "--iteration", "1", "--uncertainties", "a", "--time-box", "1h, or 2h", "--priority", "low", "Spike")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "Gone")
	mustRun(t, checkout, "delete", "6")
	mustRun(t, checkout, "create", "iteration", "Later, \"maybe\"")
	mustRun(t, checkout, "create", "bug", "--iteration", "2", "--evidence", "a", "A bug")
	mustRun(t, checkout, "status", "--reason", "Not one", "7", "discarded")
	setField(t, recordPath("feature-a/it01/S003.md"), "title", `"Día 1, \"quoted\"\tafter a tab\nand \e[31m ação"`)
	return checkout
}

func TestEveryListInCSVAndTSVHasTheColumnsOfTheJSONAndEachTextComesBackAsItIs(t *testing.T) {
	checkout := projectForSheets(t)
	const ofItems = "number type iteration priority status points time_box title needs tags started_on started_by agent worktree branch started_at blocked blocked_at needs_refinement"

	for _, run := range []struct {
		args          []string
		rows, columns string
	}{
		{[]string{"list", "items"}, "items", ofItems},
		{[]string{"list", "items", "--status", "blocked"}, "items", ofItems},
		{[]string{"list", "stories", "--iteration", "1", "--status", "pending"}, "items", ofItems},
		{[]string{"list", "spikes"}, "items", ofItems},
		{[]string{"list", "bugs", "--status", "pending"}, "items", ofItems},
		{[]string{"list", "items", "--deleted"}, "items", "number type iteration title status_before_deletion deleted_at"},
		{[]string{"list", "iterations"}, "iterations", "number title status created_at closed_at ending reason path " +
			"points points_done items_without_estimate pending_items in_progress_items done_items discarded_items blocked_items"},
		{[]string{"list", "projects"}, "projects", "label"},
	} {
		answer := decode(t, mustRun(t, checkout, append(run.args, "--output", "json")...))
		for _, format := range []string{"csv", "tsv"} {
			columns, rows := readSheet(t, format, mustRun(t, checkout, append(run.args, "--output", format)...))

			if !slices.Equal(columns, strings.Fields(run.columns)) {
				t.Errorf("xp %v --output %s has the columns %v, want %s", run.args, format, columns, run.columns)
			}
			var want []map[string]string
			for _, record := range answer[run.rows].([]any) {
				want = append(want, inCells(record, columns))
			}
			if fmt.Sprint(rows) != fmt.Sprint(want) {
				t.Errorf("xp %v --output %s has the rows\n%q\nwant\n%q", run.args, format, rows, want)
			}
		}
	}
}

func TestATextInCSVAndTSVIsQuotedOnlyWhenItNeedsAndAFormulaGoesAsItIs(t *testing.T) {
	checkout := projectForSheets(t)

	asCSV := mustRun(t, checkout, "list", "items", "--output", "csv")
	asTSV := mustRun(t, checkout, "list", "items", "--output", "tsv")

	quoted := `"` + strings.ReplaceAll(hardTitle, `"`, `""`) + `"`
	for printed, want := range map[string][]string{
		asCSV: {"\n3,story,1,normal,pending,,," + quoted + ",2,,,,,,,,,,\n", "\n4,story,1,normal,pending,3,,=1+1,1 2,cli docs,,,,,,,,,\n", `,"1h, or 2h",Spike,`},
		asTSV: {"\n3\tstory\t1\tnormal\tpending\t\t\t" + quoted + "\t2\t\t\t\t\t\t\t\t\t\t\n", "\n4\tstory\t1\tnormal\tpending\t3\t\t=1+1\t1 2\tcli docs\t\t\t\t\t\t\t\t\t\n", "\t1h, or 2h\tSpike\t"},
	} {
		for _, row := range want {
			if !strings.Contains(printed, row) {
				t.Errorf("printed\n%q\nwant the row %q", printed, row)
			}
		}
	}
}

func TestAListWithNothingInItHasOnlyTheNamesOfTheColumnsInCSV(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)

	if printed := mustRun(t, checkout, "list", "projects", "--output", "csv"); printed != "label\n" {
		t.Errorf("xp list projects --output csv printed %q, want only the columns", printed)
	}
}

func TestTheBacklogInCSVAndTSVIsOneTableWithTheIterationAndTheStateOfEachItem(t *testing.T) {
	checkout := projectForSheets(t)
	mustRun(t, checkout, "create", "story", "--iteration", "2", "--acceptance-criteria", "a", "--priority", "high", "Started")
	mustRun(t, checkout, "status", "--by", "ana", "8", "in_progress")
	started := decode(t, mustRun(t, checkout, "show", "--output", "json", "8"))
	one := decode(t, mustRun(t, checkout, "show", "--output", "json", "1"))

	for _, format := range []string{"csv", "tsv"} {
		columns, rows := readSheet(t, format, mustRun(t, checkout, "backlog", "--output", format))
		_, sorted := readSheet(t, format, mustRun(t, checkout, "backlog", "--output", format, "--sort", "number"))
		_, spikes := readSheet(t, format, mustRun(t, checkout, "backlog", "--output", format, "--type", "spike"))

		if want := strings.Fields("number type iteration priority state status points time_box title needs tags started_on started_by agent worktree branch started_at blocked blocked_at needs_refinement"); !slices.Equal(columns, want) {
			t.Errorf("xp backlog --output %s has the columns %v, want %v", format, columns, want)
		}
		for _, run := range []struct {
			rows []map[string]string
			want string
		}{
			{rows, "5 spike 1 low ready pending|" +
				"1 story 1 normal blocked in_progress|2 story 1 normal blocked pending|3 story 1 normal waiting pending|4 story 1 normal waiting pending|" +
				"8 story 2 high in_progress in_progress|"},
			{sorted, "1 story 1 normal blocked in_progress|2 story 1 normal blocked pending|3 story 1 normal waiting pending|4 story 1 normal waiting pending|" +
				"5 spike 1 low ready pending|8 story 2 high in_progress in_progress|"},
			{spikes, "5 spike 1 low ready pending|"},
		} {
			var got strings.Builder
			for _, row := range run.rows {
				got.WriteString(strings.Join([]string{row["number"], row["type"], row["iteration"], row["priority"], row["state"], row["status"]}, " ") + "|")
			}
			if got.String() != run.want {
				t.Errorf("xp backlog --output %s has %s, want %s", format, got.String(), run.want)
			}
		}
		byNumber := map[string]map[string]string{}
		for _, row := range rows {
			byNumber[row["number"]] = row
		}
		if got := byNumber["8"]; got["started_by"] != "ana" || got["started_on"] != started["started_on"] || got["started_at"] != started["started_at"] {
			t.Errorf("the row of the story 8 is %v, want who has it, where and since when, as in %v", got, started)
		}
		if got := byNumber["1"]; got["blocked"] != one["blocked"] || got["blocked_at"] != one["blocked_at"] {
			t.Errorf("the row of the story 1 is %v, want its reason and its date, as in %v", got, one)
		}
		if byNumber["3"]["title"] != hardTitle || byNumber["4"]["needs"] != "1 2" || byNumber["4"]["points"] != "3" || byNumber["5"]["time_box"] != "1h, or 2h" {
			t.Errorf("the rows are %v, want the texts, the needs and the estimates", byNumber)
		}
	}
}

func TestWhatIsNoTableRefusesCSVAndTSVWithTheReasonAndTheHelpHasOnlyTheFormatsOfTheCommand(t *testing.T) {
	checkout := projectForSheets(t)

	for _, args := range [][]string{
		{"list", "criteria"}, {"show", "1"}, {"show", "iteration", "1"}, {"show", "settings"}, {"check"}, {"sync"}, {"create", "story"}, {"edit", "1"},
	} {
		command := args[:len(args)-1]
		number := args[len(args)-1:]
		if _, err := strconv.Atoi(number[0]); err != nil {
			command, number = args, nil
		}
		for _, format := range []string{"csv", "tsv"} {
			stdout, stderr, status := runXP(t, checkout, slices.Concat(command, []string{"--output", format}, number)...)

			want := "xp " + args[0] + `: invalid value "` + format + `" for flag -output: the answer of this command is not a table; use text, json or yaml` + "\n"
			if stdout != "" || stderr != want || status != 2 {
				t.Errorf("xp %v --output %s: printed %q, error output %q, exit status %d; want nothing, %q and 2", args, format, stdout, stderr, status, want)
			}
		}
		if help := mustRun(t, checkout, append(command, "--help")...); !strings.Contains(help, "print in: text, json or yaml (default text)\n") {
			t.Errorf("xp %v --help printed\n%s\nwant only its formats", command, help)
		}
	}
	stdout, stderr, status := runXP(t, checkout, "list", "items", "--only", "decisions", "--output", "csv")
	if want := "xp list: with --only the answer is not a table; use --output text, json or yaml\n"; stdout != "" || stderr != want || status != 2 {
		t.Errorf("xp list items --only --output csv: printed %q, error output %q, exit status %d; want nothing, %q and 2", stdout, stderr, status, want)
	}
	for _, command := range [][]string{{"backlog"}, {"list", "items"}, {"list", "iterations"}, {"list", "projects"}} {
		if help := mustRun(t, checkout, append(command, "--help")...); !strings.Contains(help, "print in: text, json, yaml, csv or tsv") {
			t.Errorf("xp %v --help printed\n%s\nwant also csv and tsv", command, help)
		}
	}
	if help := mustRun(t, checkout, "list", "stories", "--help"); !strings.Contains(help, "in place of the table, print only") || !strings.Contains(help, "with --output text, json or yaml; ") {
		t.Errorf("xp list stories --help printed\n%s\nwant the formats of --only", help)
	}
}

func TestWhatIsToCorrectGoesToTheErrorOutputInCSVAndTSVAndTheTableStaysWhole(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	setField(t, recordPath("feature-a/it01/S001.md"), "status", "waiting")

	for _, args := range [][]string{{"backlog"}, {"list", "items"}, {"list", "iterations"}} {
		problem := decode(t, mustRun(t, checkout, append(args, "--output", "json")...))["problems"].([]any)[0].(string)
		for _, format := range []string{"csv", "tsv"} {
			stdout, stderr, status := runXP(t, checkout, append(args, "--output", format)...)

			want := "xp: To correct by hand: " + problem + "\n"
			_, rows := readSheet(t, format, stdout)
			if len(rows) != 1 || stderr != want || status != 0 {
				t.Fatalf("xp %v --output %s: printed %q, error output %q, exit status %d; want one row, %q and 0", args, format, stdout, stderr, status, want)
			}
			if args[0] == "backlog" && (rows[0]["state"] != "unknown_status" || rows[0]["status"] != "") {
				t.Errorf("xp backlog --output %s has the row %v, want the state as the JSON names its group, and no status", format, rows[0])
			}
		}
	}

	mustRun(t, checkout, "create", "project", "--separate", "feature-b")
	writeFile(t, recordPath("feature-b/project.md"), "---\nrepository: other.example/acme/sample\n---\n")
	stdout, stderr, status := runXP(t, checkout, "list", "projects", "--output", "csv")
	if want := `xp: To correct by hand: project "feature-b" belongs to the repository other.example/acme/sample, not to example.com/acme/sample` + "\n"; stdout != "label\nfeature-a\nfeature-b\n" || stderr != want || status != 0 {
		t.Errorf("xp list projects --output csv: printed %q, error output %q, exit status %d; want both, %q and 0", stdout, stderr, status, want)
	}
}
