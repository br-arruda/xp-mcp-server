# ADR-010 — Checks, releases and installation

**Date:** 2026-12-15
**Status:** Accepted — revised in place on 2026-12-15: the analysis moved to SonarQube Cloud, and
the hook before the push is gone, with the analysis run by hand; and on 2026-12-16: the skill and
the instructions of the server say their version; and on 2026-12-20: what goes away warns for one release, and `xp setup` installs the skill and its agents in place of
`xp install skill`, and the first command of a new build installs them again; and on 2026-12-20: the skill
`<name>-backlog` comes with the skill; and on 2026-12-21: the files of a release are built by a job that cannot
write, and the job that writes only publishes them; and on 2026-12-21: a job runs on Windows the tests of the
packages that pass there, and the analysis reads its coverage too; the lock of the folder of the skills is a
file inside it on Windows; the job of the analysis fails, with no analysis, when a job that it waits for did
not pass, and `master` requires the job `Windows` too; and on 2026-12-21: the job `Windows` builds and vets every
package and compiles the tests of all; and on 2026-12-21: the tests of every package run on Windows, in parts side by
side, except the ones that the workflow names, and the job `Windows` waits for the parts and always runs, so that a
cancelled run fails it; the job of the analysis always runs too, so that no cancelled run leaves it skipped; and on
2026-12-22: the parts on Windows start the real git, not the launcher of Git for Windows, keep the results and the
coverage of their tests in a cache of go for each part, which a second run of the same commit must take whole, and
run again on a push to `master`, before its release; and on 2026-12-22: on Windows `xp setup` copies the skill and offers no hooks yet; and on 2026-12-22: a skill or an
agent that another program has open on Windows is waited for a short time; and on 2026-12-22: every test runs on Windows,
and a part fails on a skip that names no story that brings its test there, of which only the hooks of the records and
a terminal are left; a test of what Windows cannot have is built only for the other systems; and the lint also reads
the code that only Windows builds; and on 2026-12-22: a release also holds a zip of `xp.exe` for Windows on amd64,
which mise takes there by the same lines, and the job `build` hands over every file that the checksums name; and on
2026-12-23: the hooks of the records are offered on Windows (ADR-008), so their tests run there, and only the tests of
a terminal skip; and on 2026-12-23: the scripts of the project are nushell, so every task of mise runs in it, and a part
on Windows runs `mise run lint`; and on 2026-12-23: the tests at a terminal get a pseudo-terminal of the system, with no
`script`, so they run on Windows and can run on macOS, and the job `Windows` fails when the tests that were skipped
there are not the ones that Linux skipped

## Context
Until Iteration 4 the checks ran only on the machine of whoever pushed (the hooks before the
commit and before the push, described in `README.md`), and the program was installed only from a
clone, with Go. The repository is public, works trunk-based, merges pull requests by a merge
commit without squash, and every commit follows Conventional Commits. The owner asked for the
checks and the Sonar analysis on every pull request and on `master`, for a build and a release
from `master` with a changelog, and for the installation with mise from the release.

## Decision
- **Checks.** A workflow of GitHub Actions runs `mise run check`, the same command a person runs,
  on every pull request and on every push to `master`. A second job sends the analysis to
  SonarQube Cloud with the official action. Sonar runs no test, so it waits for the first job and
  reads the coverage profile that job wrote. The hooks before the commit stay; none runs before the push.
  On Windows every package is built and vetted and the tests of all are compiled, so that nothing stops building there,
  and every test runs: what xp asks of the system of Windows is proven only by a run on it. The tests that skip there
  are the ones that Linux skips, each known by its package and its name: each part lists every test that it skipped with
  its reason and says how many, `check` says the ones that Linux skipped, and the job `Windows` says both counts and
  fails on a test that only one of the two skipped, or on a part with no list, as on a test that fails. go says why a
  test was skipped only in its JSON, so the parts run the tests with it, and names a skipped test otherwise only when
  it says every test that ran, so `check` runs `mise run check` with go told, by `GOFLAGS`, to say each one.
  A test of what Windows cannot have, a name that it refuses, a mode of a file or a git that outlives its command, is
  built only for the other systems, and the processes that other tests start are no tests: their skip is passed over
  on both systems, each known by its name.
  The tests at a terminal get one from the system, with no program of the machine: a pseudo-terminal on Linux and on
  macOS, and a pseudo-console on Windows, by two modules that `huh` already brought to the build list. A machine that
  gives none fails the test. On Windows the console keeps a screen of its own and paints again what xp wrote, so a
  test reads there what the screen shows, as a person does, and not the bytes that xp wrote: a text is compared
  without the spaces that end a line and with a tab as its spaces, and a style or a link is found on the screen written
  in one way. The terminal of these tests is wider and taller than any text of theirs, so that no console breaks a
  line or rolls one away. A test that never ended, at the limit, in a panic or at an exit, is printed
  with what it said, and the JSON of the first run of a part that failed is kept as an artifact. `mise run lint` also
  runs the linter for Windows, which alone reads the files that only Windows builds, and one part on Windows, the one
  that builds every package, runs that task in place of a vet of its own: the tasks are written once, for nushell, and
  only a run there proves that they start there. A program takes much longer to
  start there, so the tests run in parts, side by side, each a job of its own. A third job, `Windows`, waits for the
  parts, passes only when every one of them passed, and joins their coverage profiles into one; the analysis waits for
  it and reads that profile with the one of `check`, so that the files that only Windows compiles are counted as the
  others, with no file left out of the analysis.
  The parts start the real git of the image, and not the launcher of Git for Windows that the image puts first on
  the `PATH`, which is one more process at each start of git, and the tests start git thousands of times. A part
  takes the git beside the launcher only when it says the same version, so that another git of the image is never
  taken, and fails when it finds none, so that a slower run is never taken for a faster one; when no `sh` is on the
  `PATH`, it also puts there the folder of the one that the launcher gave git, which the hooks of the tests need.
  Each part keeps the results and the coverage of its tests in a cache of go of its own, under a key of the part,
  the version of that git, the stand-in of the tests and the commit: a run of a pull request reads what its own
  pull request or `master` kept, and a push to `master` only what `master` kept. go takes a result from its cache only when the
  files that the test read have the time they had, so each file and folder of the checkout gets a time made from
  its object of git. The part then runs its tests a second time, which must come whole from the cache of go, with
  the same coverage, or the part fails, so that a cache that stopped working is never paid for unseen. A push to
  `master` runs the parts as a pull request does, and its release waits for them.
  `master` requires the three jobs before a merge, `check`, `SonarQube` and `Windows`, and a release waits for
  the three. Two things hold a pull request back, because GitHub skips a job that waits for one that failed or
  was cancelled, and takes a skipped job for one that passed, also where `master` requires it. So neither
  `Windows` nor the job of the analysis is ever skipped: both always run, also in a run that a person cancelled.
  The job of the analysis fails with no analysis when `check` or `Windows` did not pass, cancelled or not; in a run
  cancelled after both passed it analyses, and its result is the one of the analysis. And `Windows` is required by itself and fails when the parts did not all
  pass, cancelled or not, for the run that is cancelled after `check` passed and while the parts still ran. The
  jobs that build and publish a release have no such condition: they run only when all that they wait for passed,
  so no release is built in either case.
- **The scripts of the project are nushell,** by the owner's decision. Every task of `mise.toml` runs in it
  (`[task_config] shell = "nu -c"`), the same on Linux, macOS and Windows, which has no `sh`. `nu` is a tool of
  `mise.toml` as the others, at a version of its own and with its address and its checksum in `mise.lock` for each
  system, so who runs a task needs only Go and mise, and a job that runs a task installs it with them, with `--locked`,
  which the action of mise gives where there is a `mise.lock`. A task that is one command stays one command. The steps
  of the workflows are no tasks and stay in the shell of their runner.
- **Workflows write releases,** so every action is pinned by the full commit of a released
  version and each job asks only for the permission it needs. No token of Sonar is stored: the
  job exchanges its GitHub identity (`id-token: write`) for one that lasts minutes.
- **Who can publish, and with what.** Only the job `release` can write to the repository, only on a push to
  `master`, and only after `check`, `SonarQube` and `build` of the same run. It has no clone: it runs no code of
  the repository and no tool that the repository names, only `actions/download-artifact`, pinned by commit, and
  the shell, `sha256sum`, `tar` and `gh` of the image of the runner, which are trusted as GitHub's. What it
  publishes is what the job `build` made, which cannot write: the files of each release, its changelog, its
  commit and the tag before it, in one file. The SHA-256 of that file is an output of the job `build`, which no
  other job can set, and `release` compares it before anything else, so an artifact replaced after the build
  publishes nothing. `build` clones the commit that `check` tested in the same run and builds it with the Go of
  `go.mod` and with GoReleaser and svu at the version, the address and the checksum that `mise.lock` names.
  It takes nothing from a cache, which another job saves after it ran the tests and the linter, and which would
  be used as it is: the modules are downloaded on every run, and Go compares each with `go.sum`; GoReleaser and
  svu are downloaded on every run, and mise compares each with `mise.lock`; every package is compiled again.
  Trusted and not checked by the project: the image of the
  runner, the actions at their pinned commits, the Go that `actions/setup-go` downloads, and mise, which its
  action installs at the newest release older than a day and checks against its signed checksums. Past this,
  whoever can merge into `master` can publish.
- **A release is cut at every push to `master` that brings a `feat` or a `fix`,** with no manual
  step, once the checks of that push pass. The version follows the commits since the last tag
  (`svu`): a `fix` raises the patch, a `feat` the minor, and while the project is at 0.x a
  breaking change also raises only the minor. A push that raises no version releases nothing, and
  its job `release` does not run. The job `build` computes the version and builds the files with
  GoReleaser, which publishes nothing; the job `release` creates the release with `gh`, and the
  release brings its tag, on the commit that was built. Nobody tags by hand. The runs of the pushes
  to `master` go one at a time, each in its turn, and a run computes its version from the tags that
  exist when it runs.
- **A release holds** one archive of `xp` for Linux and one for macOS, on amd64 and arm64, a zip
  for Windows on amd64 only, with `xp.exe`, the license and the README, and the file of their checksums. The archives
  keep the names that they had, `xp-mcp-server_<version>_<os>_<arch>.tar.gz`, so that what installs them goes on
  working, and the zip is `xp-mcp-server_<version>_windows_amd64.zip`, which Windows opens with no other program.
  The job `build` hands over to `release` every file that the checksums name, so that a tag from before the zip,
  built later, is published with the files that its own configuration made. Its notes list the `feat` and `fix` commits since the release
  before, under two titles, from the latest to the oldest, with no author on the line; below them come the pull requests the
  release brings, as GitHub lists them, so that a delivery is related to its pull request.
- **What goes away warns for one release.** A command, a flag, a field of the records or a tool of the server that goes
  away still works in the release that announces it, with a warning that names what takes its place and the release that
  removes it, the next one. The command line writes it to the standard error, after the answer, in every format, and in
  the help of the command or the flag; the server puts it in `deprecation_notices` of each answer of the tool, as a line
  of each of its refusals, which are text, and first in its description. Both take it from
  `internal/deprecation`, where a command, a flag or a tool is marked once with what takes its place and that release. A
  field of the records changes only with a new model of the records (ADR-011), which says how records move between models.
- **The program says its version:** `xp --version` prints the version, the commit and the date
  of a release, and for any other build that it is a development build, with its commit, and up to
  which model of the records it writes (ADR-011). The MCP server announces the same, also in its
  instructions.
- **The skill comes inside the program.** The binary carries the skill of its own commit, and
  `xp setup` writes it to `~/.agents/skills/<name>`, linked from
  `~/.claude/skills/<name>`, with the records and their hooks, or alone with `--only skill`, which needs no
  repository. On Windows, where only an administrator or the Developer Mode makes a link, it copies the skill into
  both folders and an update replaces both, with no link of any kind; the hooks of the records are asked about there
  as everywhere (ADR-008). A skill folder with a file that another program has
  open, or an agent file open there, is waited for 2 seconds and then named, and the skill of before stays whole
  (ADR-008); the message says what was written before it, as the agents that go first, and that the same command
  finishes the install once it is closed. A copy of before that stays open after an update is said, and the next run
  takes it away. Run again, it says what was already in place and what it changed. It marks the folder it
  installs and replaces only a real folder that holds its mark; anything else at either place is refused, and
  `--skill-name` installs the skill under another name, which the command that updates it carries, in the
  skill and in the first line of each agent. The skill asks for no yes; the hooks still do. The development
  install uses the same command. `xp install skill` and its `--name` go away in 0.10.0, warning until then. The same command
  writes the agents of the writer and of the reviewer, `<name>-writer` and `<name>-reviewer`,
  for Claude Code (`~/.claude/agents/`) and for Codex (`~/.codex/agents/`), from files the
  binary carries, before the skill, and leaves a link or an agent file without its mark as it is. Beside
  the skill, and before it, it installs the small skill `<name>-backlog`, which sends one idea to the backlog
  (`/xp-backlog high <idea>` in Claude Code, `$xp-backlog high <idea>` in Codex) and loads little: it points
  to the references of the skill beside it, and names the server as the program was started (`xp`, or `xp-dev`
  for the development build), which is the name `xp setup` gives to register it, whatever the name of the skill.
  It is installed, updated and refused as
  the skill, under the same lock and in the same run; its `SKILL.md` carries no version, so it follows the
  skill and is never taken for one. No skill name ends in `-backlog`, which would take its place.
- **The skill says its version** in the first lines of its body, in the words of `xp --version`, and
  the command that updates it, with the names of the program and of the skill; the server starts its
  instructions with its own. The skill tells the assistant to compare the two and to tell the person
  when they differ. The installation writes both in the copy; the text in the repository says that it
  was not installed. The line is not in the description of the skill, which every session pays for.
- **The skill and its agents follow the program.** The first command of a build, other than `xp mcp`,
  `xp setup --only hooks`, `--version` and `--help`, installs again as `xp setup --only skill` does each skill of
  `~/.agents/skills` that holds the mark of xp and that an earlier release of the same program installed, or, for a
  development build, one of another commit, and says so in one line on the standard error. A release never takes
  back the skill of a later one, so that releases pinned per folder do not rewrite it back and forth. The same
  program is told by the command that the skill says updates it, with the name the program was started by and the
  name of the skill, and by the kind of build: a development build and a release leave each other's skill alone,
  even under the same names. One run at a time installs a skill, holding the folder of the skills with a lock of
  the system, which on Windows, where no folder is locked, is of the file `.xp-lock` inside it; a run that finds it held leaves the update to the other and says nothing. A skill whose link xp did not make is left, and the
  line says why and how to install it. With no skill installed nothing is installed. `xp mcp` never writes them:
  its `program_notices` say that they are of another version and the command that installs them again. A run
  with nothing to do reads the folder of the skills and the `SKILL.md` of each that xp marked.
- **Installation:** with mise, from the release (`github:br-arruda/xp-mcp-server`), then
  `xp setup`; from a clone, with Go, for whoever changes the code. On Windows the lines that `xp setup` writes for mise
  are the same: mise takes the zip by its system and its processor and finds `xp.exe` in it; or by hand, with `xp.exe`
  in a folder of the `PATH`.

## Alternatives considered
- The tasks in `sh`, as they were, with a second `run_windows` beside each for PowerShell — rejected: every task would
  be written twice, and the second one run by nobody who works on Linux. The `sh` of Git for Windows — rejected: a task
  would depend on a program that mise does not install, and that not every machine with Windows has on its `PATH`.
- A pull request of release kept by a tool, with a changelog file versioned — rejected by the
  owner: it adds a merge to every release.
- A tag pushed by hand — rejected by the owner: a manual step.
- GoReleaser in the job that writes, with its version and its checksum in the lock — rejected: that job would
  still compile the code and run the configuration of the repository with permission to write.
- The tag pushed before the release, as it was at first — rejected: GoReleaser needed it to ask GitHub for the
  commits, which it now reads from the clone, and a release that failed after the push left a tag to resume from.
- The notes GitHub generates alone, one line per pull request — rejected as the whole of the
  notes: a pull request here can be a whole iteration; kept as the list below the changelog.
- Every commit in the changelog — rejected by the owner: a release of one iteration passes a
  hundred lines of documentation, tests and refactorings.
- The skill installed only from a clone — rejected by the owner: who installs the release would
  get a server with nothing to tell the assistant how to use it.
- Removing at once, with a breaking mark in the commit — rejected: an assistant, a script or a person
  with an older habit fails with no word of what replaced it.
- A warning only in the notes of the release — rejected: nobody reads them before the command fails.
- The owner's own Sonar server, with its token and address as secrets — used for the first
  release and replaced by the owner on 2026-12-15: its address is private, so it can serve no
  public badge.

## Consequences
- A pull request from a fork gets no GitHub identity to exchange, so its analysis cannot run
  and that job fails; its check runs.
- The jobs `build` and `release` run only on `master`, so a pull request cannot prove them; every pull request
  validates the release configuration and builds the five platforms without publishing.
- What is published was built from the commit that was tested, by a build of its own: the tests compile the
  code themselves, and no two builds give the same bytes, because the binary says when it was built.
- GitHub creates the tag when the release is published, so a release that fails leaves no tag: the next push
  to `master` computes its version from the same tag, the same version or a higher one, and its release
  contains the commits of the one that failed. The job
  `release` run again does one of three things with each version that it was handed. With no release of that
  version, it publishes the files that it was handed. With a release of the commit that its run built, it
  passes over it and goes on to the next. With a release of another commit, which the run of another push
  published, it fails and says to run all the jobs of the run again; those compute what is left to release,
  a later version or nothing. It reads the commit of the tag on GitHub, and not the target that the release
  says, which is `master` for the releases made at first.
- A tag left with no release some other way is still published
  first: the next run of the job `build`, with all the jobs of the same run again or with a later push, builds
  the latest tag, when it has no release, before the new version, from the commit of the tag, which a later
  push did not test. It reads the configuration of that tag, so one that can never be built stops every later run
  until it is deleted on GitHub. A draft does not count as a release: `gh` deletes its own when the sending
  fails, a job stopped in the middle may leave one, the next run publishes a new release beside it, and the
  draft is deleted by hand.
- The runs of the pushes to `master` share one group of the workflow, so a push waits for the whole run of the
  one before it, with its checks. None is cancelled while it waits, up to a hundred (`queue: max`); without
  it GitHub keeps one waiting and cancels it when a later one arrives. GitHub does not promise the order in
  which the runs that wait start, and nothing here depends on it: a run computes its version from the tags that
  exist when it runs, and one that starts after the run of a later commit finds its commits released, and
  releases nothing. The run of a pull request has a group of its own and waits for none.
- The releases after `v0.1.0` and before this change listed the commits from the oldest to the latest, as GitHub compares two tags; the
  job that builds cannot give GitHub the tag, so GoReleaser reads the commits from the clone, as it did for
  `v0.1.0`.
- `mise.lock` freezes what it names, so the released `xp` for who works in the repository is declared in a
  file of its own, `.config/mise/conf.d/xp.toml`, with no lock beside it. A version changed in `mise.toml` goes
  with `mise lock golangci-lint goreleaser nu svu`.
- A task is written in the syntax of nushell, which is not that of `sh`: each entry of a list is a nushell of its own,
  and a bare word with `...` that does not start with `./` is read as `../..`, so `-coverpkg=./...` goes in quotes.
  mise records no provenance for nushell, as it does for the other tools, so its lock holds the checksum alone. On
  Windows only `mise run lint` is run by the project, and no task was ever run on macOS, where no job runs.
- The first release, `v0.1.0`, lists the `feat` and `fix` commits of the whole history.
- The version and the notes read the commits by two rules: `svu` also counts a breaking mark on
  any type and `feat:` or `fix:` anywhere in a subject, while the notes list only the subjects
  that start with `feat` or `fix`. A commit of that kind alone cuts a release whose notes hold
  only its pull requests. No commit of the history does it; kept as a limit.
- xp is released for Windows on amd64: every package is
  compiled and tested there, the tests at a terminal too. On Windows these prove what a person sees on the screen, and
  not that xp wrote no other sequence: that xp asks the terminal nothing, and obeys no title that came from another
  machine, is proven by the bytes only on Linux. No job runs the tests on macOS: the pseudo-terminal of the tests is
  built for it and was never run there. Nothing is released for Windows on arm64, where no test runs. The binaries for macOS are built on
  Linux and were never run by the project, and the zip of Windows was never installed by the project before its first
  release: that mise takes it was proven only by `mise lock` for Windows on amd64, against a stand-in of the release.
- `xp setup` writes the skill and its agents outside the folder of the project, in the home of whoever runs it,
  and only on that command. It knows two assistants' folders; a home where
  `~/.claude/skills` is itself a link to `~/.agents/skills` is not served.
- Two development builds of one commit, both with a modified tree, say the same version and can differ.
- Two runs of `xp setup` for the same name of the skill within a few milliseconds share the folder
  the skill is assembled in, and can leave it with files missing while one of them says it was
  installed; a run alone afterwards repairs it. Kept as a limit by the owner's decision of
  2026-12-15: nobody runs two at once.
- A command, a flag or a tool that goes away stays one release longer in the code, with its tests.
- `install` and `skill` are words of the command line, reserved, so no project has them as its label (ADR-009).
