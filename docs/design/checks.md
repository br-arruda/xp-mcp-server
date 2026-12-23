# The checks of the project

Supports [ADR-010](../decisions/ADR-010-checks-releases-and-installation.md).

## The tests that skip

The tests that skip on Windows are the ones that Linux skips, each known by its package and its name
([ADR-010](../decisions/ADR-010-checks-releases-and-installation.md)): each part lists every test that it skipped with
its reason and says how many, `check` says the ones that Linux skipped, and the job `Windows` says both counts and fails
on a test that only one of the two skipped, or on a part with no list, as on a test that fails. go says why a test was
skipped only in its JSON, so the parts run the tests with it, and names a skipped test otherwise only when it says every
test that ran, so `check` runs `mise run check` with go told, by `GOFLAGS`, to say each one. A test of what Windows
cannot have, a name that it refuses, a mode of a file or a git that outlives its command, is built only for the other
systems, and the processes that other tests start are no tests: their skip is passed over on both systems, each known by
its name.

## The tests at a terminal

The tests at a terminal get a pseudo-terminal on Linux and on macOS, and a pseudo-console on Windows
([ADR-010](../decisions/ADR-010-checks-releases-and-installation.md)). On Windows the console keeps a screen of its own
and paints again what xp wrote, so a test reads there what the screen shows, as a person does, and not the bytes that xp
wrote: a text is compared without the spaces that end a line and with a tab as its spaces, and a style or a link is
found on the screen written in one way. The terminal of these tests is wider and taller than any text of theirs, so that
no console breaks a line or rolls one away. A test that never ended, at the limit, in a panic or at an exit, is printed
with what it said, and the JSON of the first run of a part that failed is kept as an artifact.

## The git of the parts on Windows

The parts start the real git of the image, and not the launcher of Git for Windows
([ADR-010](../decisions/ADR-010-checks-releases-and-installation.md)). A part takes the git beside the launcher only
when it says the same version, so that another git of the image is never taken, and fails when it finds none, so that a
slower run is never taken for a faster one; when no `sh` is on the `PATH`, it also puts there the folder of the one that
the launcher gave git, which the hooks of the tests need.

## The cache of the parts on Windows

Each part keeps the results and the coverage of its tests in a cache of go of its own, under a key of the part, the
version of that git, the stand-in of the tests and the commit: a run of a pull request reads what its own pull request
or `master` kept, and a push to `master` only what `master` kept. go takes a result from its cache only when the files
that the test read have the time they had, so each file and folder of the checkout gets a time made from its object of
git.

## The jobs that are never skipped

Neither `Windows` nor the job of the analysis is ever skipped
([ADR-010](../decisions/ADR-010-checks-releases-and-installation.md)). The job of the analysis fails with no analysis
when `check` or `Windows` did not pass, cancelled or not; in a run cancelled after both passed it analyses, and its
result is the one of the analysis. And `Windows` is required by itself and fails when the parts did not all pass,
cancelled or not, for the run that is cancelled after `check` passed and while the parts still ran. The jobs that build
and publish a release have no such condition: they run only when all that they wait for passed, so no release is built
in either case.

## The tasks in nushell

A task is written in the syntax of nushell ([ADR-010](../decisions/ADR-010-checks-releases-and-installation.md)): each
entry of a list is a nushell of its own, and a bare word with `...` that does not start with `./` is read as `../..`, so
`-coverpkg=./...` goes in quotes.
