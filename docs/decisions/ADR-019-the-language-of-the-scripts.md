# ADR-019 — The language of the scripts of the project

**Date:** 2026-12-21

**Status:** Accepted — it was in ADR-010 until 2026-12-23. Last revised on 2026-12-26 ([revisions](#revisions)).

## Context

The project has tasks that every contributor runs: the tests, the lint, the build of development. They are declared in `mise.toml`, and mise installs the tools that they need. They were written for `sh`, which Linux and macOS have and Windows does not. When xp came to Windows, the project had to be worked on there too.

Other scripts run only on the machines of GitHub, which check each change on the three systems and build and publish the releases. Those were in bash on Linux and in PowerShell on Windows and on macOS, because the machines come with them.

The question is: **in what language are the scripts written, those that a person runs and those of the checks, so that each one runs on Linux, macOS and Windows?**

## Alternatives considered

**`sh`, with a second script for PowerShell beside each.** Each system uses what it already has, and nothing is installed. Rejected: every task would be written twice, and the second one is run by nobody who works on Linux, so it would break unseen.

**`sh` everywhere, with the one that comes with Git for Windows.** The scripts stay as they are. Rejected: a task would depend on a program that mise does not install, and that not every Windows has on its `PATH`.

**Nushell for the tasks, and for the checks the shell that each machine of GitHub has.** Nothing is installed for a script of the checks, and it was so until 2026-12-26. Rejected: the project then has three languages, and who works on it has to know how a failure passes unseen in each. The price that spoke for it, the time to install nushell in every job, was measured and is of some seconds.

**Nushell everywhere.** It is one program, the same on the three systems, which is installed at a fixed version like the other tools. **Chosen** by the owner, because each script is then written once and is the same for all.

## Decision

Every script of the project and every task of `mise.toml` is written in nushell. Who runs a task needs git, mise and Go, and mise brings the rest. The lint runs in this way on Windows, in the checks of every pull request, because only a run there proves that the tasks start there.

The scripts of the checks and of the build of a release, which GitHub runs, are in nushell too, at the same version as the tasks ([design](../design/checks.md#the-steps-in-nushell)).

**The job that publishes a release stays in bash.** It is the only one that can write in the repository, so it installs no tool: one that was tampered with could change what is published (ADR-010). It uses only what the machine of GitHub already has. A line that does nothing but end a job before nushell is installed stays in bash too.

## Consequences

- Who writes a task has to learn a syntax that is not the one of `sh`, and the difference is not always visible ([design](../design/checks.md#the-tasks-in-nushell)).
- Nushell is young and changes between versions, so its version is fixed and raised on purpose.
- Every job that has a script spends some seconds to install nushell, and fails when it cannot be downloaded.
- Most jobs install it with no comparison of what was downloaded with a known checksum. None of them can write in the repository, and the one that builds a release does compare.
- The scripts of the checks run on macOS at each change, but no task was ever run there by the project.

## Revisions

- **2026-12-23:** the tasks were rewritten in nushell, as decided two days before, and the decision was written in ADR-010; on the same day it became a decision of its own.
- **2026-12-26:** the scripts that GitHub runs are in nushell too, but for the job that publishes. Until then they stayed in the shell of each machine.
