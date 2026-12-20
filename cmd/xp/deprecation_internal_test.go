package main

import (
	"flag"
	"io"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/deprecation"
)

// aCommandOnlyForTests is added to the commands while a test runs.
func aCommandOnlyForTests(t *testing.T, verb string, command subcommand) {
	t.Helper()
	subcommands[verb] = command
	t.Cleanup(func() { delete(subcommands, verb) })
}

func TestACommandThatGoesAwayStillWorksAndWarnsOfWhatTakesItsPlaceAndOfTheReleaseThatRemovesIt(t *testing.T) {
	aCommandOnlyForTests(t, "old", goingAway(deprecation.GoingAway{What: "xp old", InPlaceOf: "xp new", RemovedIn: "0.10.0"},
		func(_ []string, stdout io.Writer) error { return printf(stdout, "done\n")() }))
	var stdout, stderr strings.Builder

	status := run("xp", []string{"old"}, &stdout, &stderr)

	if status != 0 || stdout.String() != "done\n" {
		t.Errorf("xp old exited %d with %q, want 0 and what it does", status, stdout.String())
	}
	if want := "xp: Warning: xp old goes away in xp 0.10.0; use xp new in its place\n"; stderr.String() != want {
		t.Errorf("xp old said %q on the standard error, want %q", stderr.String(), want)
	}
}

func aCommandWithFlagsThatGoAway(t *testing.T) {
	t.Helper()
	aCommandOnlyForTests(t, "old", func(args []string, stdout io.Writer) error {
		flags := flag.NewFlagSet("old", flag.ContinueOnError)
		name := flags.String("name", "", "the name")
		flags.String("skill-name", "", "the name")
		quiet := flags.Bool("quiet", false, "say less")
		flags.Bool("silent", false, "say less")
		goingAwayFlag(flags, "name", "--skill-name", "0.10.0")
		goingAwayFlag(flags, "quiet", "--silent", "0.10.0")
		if err := parse(flags, args); err != nil {
			return err
		}
		return printf(stdout, "%s %t\n", *name, *quiet)()
	})
}

func TestAFlagThatGoesAwayStillWorksAndWarnsOfWhatTakesItsPlaceOnlyWhenItIsGiven(t *testing.T) {
	aCommandWithFlagsThatGoAway(t)
	var stdout, stderr, alone, silent strings.Builder

	status := run("xp", []string{"old", "--name", "a", "--quiet"}, &stdout, &stderr)
	run("xp", []string{"old"}, &alone, &silent)

	if status != 0 || stdout.String() != "a true\n" {
		t.Errorf("xp old exited %d with %q, want 0 and the values given", status, stdout.String())
	}
	want := "xp: Warning: --name goes away in xp 0.10.0; use --skill-name in its place\n" +
		"xp: Warning: --quiet goes away in xp 0.10.0; use --silent in its place\n"
	if stderr.String() != want {
		t.Errorf("xp old said %q on the standard error, want %q", stderr.String(), want)
	}
	if silent.String() != "" {
		t.Errorf("xp old with no flag said %q on the standard error, want nothing", silent.String())
	}
}

func TestTheHelpOfAFlagThatGoesAwaySaysWhatTakesItsPlace(t *testing.T) {
	aCommandWithFlagsThatGoAway(t)
	var stdout, stderr strings.Builder

	run("xp", []string{"old", "--help"}, &stdout, &stderr)

	for _, want := range []string{"  -name string\n", "the name; goes away in xp 0.10.0, use --skill-name in its place", "  -quiet\n"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("the help is %q, want %q in it", stdout.String(), want)
		}
	}
	if strings.Contains(stdout.String(), "panic") {
		t.Errorf("the help is %q, with a panic in it", stdout.String())
	}
}

func TestAFlagThatGoesAwayIsStillGivenOnlyOnce(t *testing.T) {
	aCommandWithFlagsThatGoAway(t)
	var stdout, stderr strings.Builder

	status := run("xp", []string{"old", "--quiet", "--quiet"}, &stdout, &stderr)

	if want := "--quiet is given more than once"; status != 2 || !strings.Contains(stderr.String(), want) {
		t.Errorf("xp old exited %d saying %q, want 2 and %q", status, stderr.String(), want)
	}
}

func TestAFlagThatGoesAwayWarnsOnTheStandardErrorInEveryFormatAndLeavesTheAnswerAsItIs(t *testing.T) {
	aCommandOnlyForTests(t, "old", func(args []string, stdout io.Writer) error {
		flags := flag.NewFlagSet("old", flag.ContinueOnError)
		output := outputFlagOfAList(flags)
		flags.Bool("quiet", false, "say less")
		flags.Bool("silent", false, "say less")
		goingAwayFlag(flags, "quiet", "--silent", "0.10.0")
		if err := parse(flags, args); err != nil {
			return err
		}
		answer := map[string]string{"said": "done"}
		return writeList(stdout, *output, answer, sheet{columns: []string{"said"}, rows: [][]string{{"done"}}}, nil, printf(stdout, "done\n"))
	})
	want := "xp: Warning: --quiet goes away in xp 0.10.0; use --silent in its place\n"
	for _, format := range []string{"text", "json", "yaml", "csv"} {
		var stdout, stderr strings.Builder

		status := run("xp", []string{"old", "--quiet", "--output", format}, &stdout, &stderr)

		if status != 0 || stderr.String() != want {
			t.Errorf("xp old --output %s exited %d saying %q on the standard error, want 0 and %q", format, status, stderr.String(), want)
		}
		if !strings.Contains(stdout.String(), "done") || strings.Contains(stdout.String(), "goes away") {
			t.Errorf("xp old --output %s printed %q, want the answer alone", format, stdout.String())
		}
	}
}

func TestTheHelpOfACommandThatGoesAwaySaysWhatTakesItsPlace(t *testing.T) {
	aCommandOnlyForTests(t, "old", goingAway(deprecation.GoingAway{What: "xp old", InPlaceOf: "xp new", RemovedIn: "0.10.0"},
		func(args []string, _ io.Writer) error {
			return parse(flag.NewFlagSet("old", flag.ContinueOnError), args)
		}))
	var stdout, stderr strings.Builder

	run("xp", []string{"old", "--help"}, &stdout, &stderr)

	if want := "xp old goes away in xp 0.10.0; use xp new in its place."; !strings.Contains(stdout.String(), want) {
		t.Errorf("the help is %q, want %q in it", stdout.String(), want)
	}
}

func TestAFlagThatGoesAwayAndTheOneThatTakesItsPlaceAreOneFlagGivenOnlyOnce(t *testing.T) {
	aCommandWithFlagsThatGoAway(t)
	var stdout, stderr strings.Builder

	status := run("xp", []string{"old", "--name", "a", "--skill-name", "b"}, &stdout, &stderr)

	if want := "--name and --skill-name are one flag; give only one of them"; status != 2 || !strings.Contains(stderr.String(), want) {
		t.Errorf("xp old exited %d saying %q, want 2 and %q", status, stderr.String(), want)
	}
}
