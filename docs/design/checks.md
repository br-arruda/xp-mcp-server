# The checks of the project

Supports [ADR-017](../decisions/ADR-017-what-a-change-passes.md), [ADR-019](../decisions/ADR-019-the-language-of-the-scripts.md).

## The tests that skip

The tests that skip on Windows and on macOS are the ones that Linux skips, each known by its package and its name ([ADR-017](../decisions/ADR-017-what-a-change-passes.md)): each part lists every test that it skipped with its reason and says how many, `check` says the ones that Linux skipped, and the last job of each system, `Windows` or `macOS`, says both counts and fails on a test that only its system or only Linux skipped, or on a part with no list, as on a test that fails. go says why a test was skipped only in its JSON, so the parts run the tests with it, and names a skipped test otherwise only when it says every test that ran, so `check` runs `mise run check` with go told, by `GOFLAGS`, to say each one. A test of what Windows cannot have, a name that it refuses, a mode of a file or a git that outlives its command, is built only for the other systems, and the processes that other tests start are no tests: their skip is passed over on every system, each known by its name.

## The tests at a terminal

The tests at a terminal get a pseudo-terminal on Linux and on macOS, and a pseudo-console on Windows ([ADR-017](../decisions/ADR-017-what-a-change-passes.md)). On Windows the console keeps a screen of its own and paints again what xp wrote, so a test reads there what the screen shows, as a person does, and not the bytes that xp wrote: a text is compared without the spaces that end a line and with a tab as its spaces, and a style or a link is found on the screen written in one way. The terminal of these tests is wider and taller than any text of theirs, so that no console breaks a line or rolls one away. A test that never ended, at the limit, in a panic or at an exit, is printed with what it said, and the JSON of the first run of a part that failed is kept as an artifact.

## The parts on macOS

The tests run on arm64, with the steps of the parts of Windows. A part takes the first letters of the names of the tests, in every package, so that go runs the packages side by side; the tests of `internal/gitstore`, one after another, take the longest, and the letters share them in equal times. There are three parts, because GitHub runs only five machines of macOS at a time for the account, and another pull request may need some. In two parts, on 2026-12-26, [the longest took 15 minutes](https://github.com/br-arruda/xp-mcp-server/actions/runs/51950183160), of the 30 that a package may take. On Intel no test runs ([ADR-017](../decisions/ADR-017-what-a-change-passes.md)). The parts take no result from a cache, so to run them all again proves them again.

A git by itself is not slow there: [in the run before](https://github.com/br-arruda/xp-mcp-server/actions/runs/51774406880) 50 commits, one after another, took from half a second to 4 seconds. The indexer of macOS, Spotlight, takes much of the processor, but the tests took about as long with it stopped.

## The git of the parts on Windows

The parts start the real git of the image, and not the launcher of Git for Windows. A part takes the git beside the launcher only when it says the same version, so that another git of the image is never taken, and fails when it finds none, so that a slower run is never taken for a faster one; when no `sh` is on the `PATH`, it also puts there the folder of the one that the launcher gave git, which the hooks of the tests need.

## The part of Windows on arm64

One part, `arm64`, runs on a machine of GitHub with Windows on arm64 (`windows-11-arm`), which [costs a public repository nothing](https://docs.github.com/en/actions/reference/runners/github-hosted-runners#standard-github-hosted-runners-for-public-repositories). It has the steps of the other parts, and the job `Windows` waits for it as for them, so a release waits for it too. It first builds xp, fails when go built it for another processor, since that system also runs what is for amd64 by emulation, and starts it. Then it runs the tests that ask something of the system ([ADR-017](../decisions/ADR-017-what-a-change-passes.md)), which it finds, in every package, by the words of their names: Windows, the terminal, the locks, the processes and how they end, the hooks that git runs, a file or a folder that another program holds, and the paths. A test of one of these whose name has none of the words does not run there, and nothing says so. The tests that wait for a limit are left out. Go and nushell are the ones for arm64, and so is git, by [the script that installs it in the image](https://github.com/actions/runner-images/blob/main/images/windows/scripts/build/Install-Git.ps1); the `sh` that comes with git, which runs its hooks, is [for amd64 on every Windows](https://www.msys2.org/docs/arm64/) and is emulated, as it is for who uses xp there.

## The cache of the parts on Windows

Each part keeps the results and the coverage of its tests in a cache of go of its own, under a key of the part, the version of that git, the stand-in of the tests and the commit: a run of a pull request reads what its own pull request or `master` kept, and a push to `master` only what `master` kept. go takes a result from its cache only when the files that the test read have the time they had, so each file and folder of the checkout gets a time made from its object of git.

## The jobs that are never skipped

Once everything was asked for, none of `Windows`, `macOS` and `SonarQube` is skipped ([ADR-017](../decisions/ADR-017-what-a-change-passes.md)). The job of the analysis always runs, and fails with no analysis when `check`, or `Windows` or `macOS` when they were asked for, did not pass, cancelled or not; in a run cancelled after they passed it analyses, and its result is the one of the analysis. And `Windows` and `macOS` are each required by itself and fail when their parts did not all pass, cancelled or not, for the run that is cancelled after `check` passed and while the parts still ran. The jobs that build and publish a release have no such condition: they run only when all that they wait for passed, so no release is built in either case.

Before that, `Windows` and `macOS` are skipped, and GitHub [takes a job skipped by its condition for one that passed](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/collaborating-on-repositories-with-code-quality-features/troubleshooting-required-status-checks), also where it is required. So their names are an expression, which is the required name only when everything was asked for. GitHub was [seen to show the expression itself](https://github.com/C360Studio/ateam/issues/259) as the name of a skipped job, and if it worked it out the name would be the other one: neither is required, and `master` goes on waiting. The analysis with the coverage of Linux alone has another name too, `SonarQube, Linux alone`, so that it is never taken for the one of the three systems.

## The comment that asks for everything

The job `full` of [`ci.yml`](../../.github/workflows/ci.yml) says whether everything runs: yes on a push to `master`, and on a pull request only when that job is run again. It waits for no job, so that to run a failed `check` again does not start everything. Who can write in the repository may also run `full`, or all the jobs, again by hand, with the same result.

The workflow [`full-ci.yml`](../../.github/workflows/full-ci.yml) starts with a comment on an open pull request, and does something only when the whole comment, but for the blanks around it, is `run full CI`. GitHub runs it from `master`, whatever the pull request changed, and it takes who may ask from the `CODEOWNERS` of `master`, where it reads the names of users and not of teams. It finds the run of the last commit at that moment, waits up to an hour for it to end, since GitHub runs again no job of a run that still goes, and runs `full` again; when that run still goes and has a job of Windows or macOS that was not skipped, it answers that the full CI already runs, and does not start it again; GitHub [runs again with a job the ones that wait for it](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/re-run-workflows-and-jobs). It answers in the pull request where the run is, or why there is none, and then it fails.

It runs the same run again, and does not start another by `workflow_dispatch`, because a run that is run again [keeps the privileges of who started it](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/re-run-workflows-and-jobs), its commit and its branch, and so the cache of the pull request. A run started on `master` would give the code of a fork the cache of `master`, from which the parts of Windows take the results of their tests. The workflow of the comment can write, so it checks out only `master`, runs nothing of the pull request, and takes the text of the comment only as a variable.

## The analysis with Linux alone

At each update of a pull request the analysis has only the coverage of Linux. A file that Linux does not compile would count there as not covered, so that analysis has [`sonar.coverage.exclusions`](https://docs.sonarsource.com/sonarqube-cloud/managing-your-projects/project-analysis/setting-analysis-scope/exclude-from-coverage-duplication) for `*_windows.go`, which are all of them: a test fails when go names another. The branch for Windows or macOS inside a file that Linux compiles still counts as not covered. The analysis of the whole CI has no such exclusion.

## The tasks in nushell

A task is written in the syntax of nushell ([ADR-019](../decisions/ADR-019-the-language-of-the-scripts.md)): each entry of a list is a nushell of its own, and a bare word with `...` that does not start with `./` is read as `../..`, so `-coverpkg=./...` goes in quotes.

## The steps in nushell

The steps of the workflow are in nushell too ([ADR-019](../decisions/ADR-019-the-language-of-the-scripts.md)), by `shell: nu {0}`, which adds nothing to a script. What stays in bash is the job that publishes a release, and the lines that only end a job before nushell is there. mise installs nushell where the job takes other tools from it: `check`, the part of Windows that runs the lint, and the build of a release. The workflow of the comment takes it from mise too, because it can write in the pull request. The other jobs take it by the action `setup-nu`, which was measured at [3 to 11 seconds a job](https://github.com/br-arruda/xp-mcp-server/actions/runs/51949524948), and mise at 5 to 19 with no cache. mise compares the download with `mise.lock`; no such check was found in the code of `setup-nu`. The version for `setup-nu` is said once in the workflow, and a test compares it with the one of `mise.toml`.

A program that fails ends a script of nushell with its code, but not everywhere, and nothing warns of it. `let said = program` fails, `let said = program | lines` goes on as if the program had passed, and so does `program | ignore`. So a script first puts what a program says in a variable, and then reads it by lines; where it has to be shown as it comes, as with the tests, the pipe goes through `each`, which fails. `complete` never fails, so the script looks at the code that it gives. What a program wrote to its error output is shown in all of these but `complete`.

The tests of `internal/workflow` take from the workflow the script that runs the tests, the one that lists what failed and what was skipped, and the one that compares the skipped tests with those of Linux, and run them on the three systems, with a test that fails, one that never ends and one that skips. They also run the script of `full-ci.yml`, with a command of nushell in the place of `gh`, so that it reaches no network. The build of a release runs only on `master`, and has no such test, because it needs a stand-in for each program that it calls: who changes it tries it by hand first, with two releases, one and none, and with a file of checksums that is empty or has a line with no name.

## The place of trial

`mise run install-dev` makes a place to try the code of the clone, all of it inside the clone. A build in development may raise the model of the records at its first write, and an older xp then only reads them, so it must never reach the ones of the person.

- **The home.** `bin/dev/xp-dev` is a small program that starts the xp of the clone with the variables of the home, of XDG, of Codex and of the configuration of git set to `bin/dev/home`. It is a program and not a script because it has to start in the same way from a terminal and from an assistant on the three systems. A home set by mise would not reach an assistant that was started outside it.
- **The `PATH`.** It has `bin/dev` and not `bin`, where `mise run build` leaves an `xp` that would come before the released one and write in the real records.
- **What the assistants read.** Claude Code takes the skills and the agents of a repository from [`.claude/skills`](https://code.claude.com/docs/en/skills#where-skills-live) and [`.claude/agents`](https://code.claude.com/docs/en/sub-agents), and Codex from [`.agents/skills`](https://learn.chatgpt.com/docs/build-skills) and [`.codex/agents`](https://learn.chatgpt.com/docs/agent-configuration/subagents). Only what has the name of `xp-dev` goes there: the home of trial may also have the skill `xp`, and Claude Code takes an agent of the repository before the one of the person with the same name. They are copies and not links: Windows makes a link only for an administrator or in its Developer Mode, and Claude Code says that it follows a link to the folder of a skill, but says nothing of one to an agent. Between a skill of the person and one of the repository with the same name Claude Code takes the one of the person, so an `xp-dev` in the home folder would hide this one.
- **The server.** Claude Code reads [`.mcp.json`](https://code.claude.com/docs/en/mcp), after the person approves it, but a server of the same name that they registered for the repository in the local scope comes before it. Codex reads [`.codex/config.toml`](https://learn.chatgpt.com/docs/extend/mcp) only in a repository that the person trusts.
- **The worktrees.** Each has its own `bin/dev`. Where the task was never run, a worktree inside the main checkout finds the `xp-dev` of that one, because mise reads the `mise.toml` of the folders above too, and a worktree elsewhere finds none. In both Claude Code [reads the skills and the agents of the main checkout](https://code.claude.com/docs/en/worktrees#what-worktrees-share-with-the-main-checkout), so the skill may be there without its server until the task is run.

The caches of go and its count of its own use stay in the home of the person, as in every build.

## What tells of a known vulnerability

A vulnerability may be found in what xp already has, with no change here, so the check of what a pull request brings ([ADR-017](../decisions/ADR-017-what-a-change-passes.md)) does not see it. Three things look for it:

| What | What it does | What it does not see |
| --- | --- | --- |
| Dependabot | It proposes each week the new versions of the modules of Go and of the actions, and warns of a vulnerable one. | It does not raise the version of Go in `go.mod`, whose library is inside xp, and warns [only of what GitHub reviewed](https://docs.github.com/en/code-security/concepts/supply-chain-security/about-dependabot-alerts). |
| Scorecard | It looks each week for the dependencies [in osv.dev](https://github.com/ossf/scorecard/blob/main/docs/checks.md#vulnerabilities), and lowers the score. | It tells nobody, and does not say whether xp calls what is vulnerable. |
| govulncheck, of the Go team | The workflow [`vulnerabilities.yml`](../../.github/workflows/vulnerabilities.yml) runs it on `master` each week, and by hand, with the Go of `go.mod`, which builds the releases. It fails when xp calls something, of a module or of Go, that [the database of Go](https://go.dev/doc/security/vuln/) has as vulnerable. | What xp has and does not call is only counted in the log, and [a call by reflection is not seen](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck#hdr-Limitations). It looks at `master`, and not at the releases already out. |

govulncheck reads only the code that is built for one system, so it runs once for each: a vulnerable function that xp calls only on Windows is not seen on Linux. It opens no issue and no pull request, and no change waits for it. Who is told is, by mail or on the site as their settings say, [who made the workflow or last changed its `cron`](https://docs.github.com/en/actions/concepts/workflows-and-actions/notifications-for-workflow-runs). After 60 days with no activity in the repository GitHub [turns off what runs by a schedule](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#schedule), and this one and the weekly Scorecard then stop until somebody turns them on.

## The score of OpenSSF Scorecard

[OpenSSF Scorecard](https://github.com/ossf/scorecard) measures from outside how the project cares for its security. The workflow [`scorecard.yml`](../../.github/workflows/scorecard.yml) runs it at each push to `master` and once a week, since a vulnerability may be found with no change here, and publishes the result, which the badge of the README shows. It is apart from `ci.yml` because the API that publishes refuses a workflow with an `env` of its own, and no change waits for it. These are the checks with a low score or with none, and why:

| Check | Why |
| --- | --- |
| Branch-Protection | It cannot be full: no approval of another person is required, which nobody could give in a project of one person, and the owner may bypass the rules, which Scorecard counts against them. The rules of `master` are in a [public ruleset](https://github.com/br-arruda/xp-mcp-server/rules/30644899), which the token of the workflow can read: nobody deletes `master` or forces a push, and it asks for a pull request, signed commits, and the four checks of the CI on a branch up to date with `master`. Until 2026-12-27 it had the classic protection of GitHub, which that token cannot read, and the published result was an internal error. |
| Code-Review | One person writes and merges, and no other person reviews. The changes are written mostly by AI assistants and reviewed by others of them, which Scorecard does not count as a review, and rightly: no second person knows the code. |
| Contributors | It counts the organizations of who contributes, and the project has one person. |
| Maintained | It is 0 for every repository younger than 90 days, and this one is from December 2026. |
| Fuzzing | There is no fuzzing: the tests give the parsers only examples that somebody wrote. |
| CII-Best-Practices | Nobody asked for the OpenSSF Best Practices badge, which is a questionnaire that the project answers about itself. |
| Packaging | xp is in no registry of packages: it is published as files of a release of GitHub, which mise installs. Scorecard looks for the actions and commands that it knows to publish a package, finds none of them here, and leaves this check out of the score. |
| Signed-Releases | It looks at the last five releases for a file with the provenance, which they have only from the first one after 0.20.0 ([design](releases.md#the-attestation-of-the-files)). |
