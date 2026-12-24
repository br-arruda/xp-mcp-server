# ADR-019 — The language of the scripts of the project

**Date:** 2026-12-21

**Status:** Accepted — it was in ADR-010 until 2026-12-23. Last revised on 2026-12-23 ([revisions](#revisions)).

## Context

The project has tasks that every contributor runs: the tests, the lint, the build of development. They are declared in `mise.toml`, and mise installs the tools that they need. They were written for `sh`, which Linux and macOS have and Windows does not. When xp came to Windows, the project had to be worked on there too.

The question is: **in what language are the scripts written, so that each one runs on Linux, macOS and Windows?**

## Alternatives considered

**`sh`, with a second script for PowerShell beside each.** Each system uses what it already has, and nothing is installed. Rejected: every task would be written twice, and the second one is run by nobody who works on Linux, so it would break unseen.

**`sh` everywhere, with the one that comes with Git for Windows.** The scripts stay as they are. Rejected: a task would depend on a program that mise does not install, and that not every Windows has on its `PATH`.

**Nushell everywhere.** It is one program, the same on the three systems, which mise installs at a fixed version like the other tools. **Chosen** by the owner, because each task is then written once and is the same for all.

## Decision

Every script of the project and every task of `mise.toml` is written in nushell. Who runs a task needs git, mise and Go, and mise brings the rest. The lint runs in this way on Windows, in the checks of every pull request, because only a run there proves that the tasks start there.

The steps of the workflows of GitHub are not tasks, since no contributor runs them, and stay in the shell of the machine where each runs.

## Consequences

- Who writes a task has to learn a syntax that is not the one of `sh`, and the difference is not always visible ([design](../design/checks.md#the-tasks-in-nushell)).
- Nushell is young and changes between versions, so its version is fixed and raised on purpose.
- No task was ever run on macOS by the project.

## Revisions

- **2026-12-23:** the tasks were rewritten in nushell, as decided two days before, and the decision was written in ADR-010; on the same day it became a decision of its own.
