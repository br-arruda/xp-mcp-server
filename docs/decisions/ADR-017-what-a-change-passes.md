# ADR-017 — What a change passes before it reaches master

**Date:** 2026-12-15

**Status:** Accepted — it was in ADR-010 until 2026-12-23. Last revised on 2026-12-30 ([revisions](#revisions)).

## Context

What reaches `master` is published (ADR-010), so there is no later moment to find a mistake. The changes are written mostly by AI assistants, and the owner does not review code line by line. xp is a program that runs on the machine of each user and keeps the records of their work, such as the stories and the bugs of a project. It asks much of the system: locks, processes, links, terminals. These are not the same on Linux, macOS and Windows. In the first iterations of the project the checks ran only on the machine of whoever pushed, before the commit and before the push.

The question is: **what proves that a change can enter `master`?**

## Alternatives considered

**The checks on the machine of whoever pushes.** The answer comes at once, and costs nobody a wait. Rejected: it proves only that one machine, with one system, and only when the hooks of git that run the checks are installed there. Nobody else sees the result.

**The checks on a server, on one system,** with the code for the others compiled but not run. It is the fastest, and was so for the first releases, and for macOS until 2026-12-25. Rejected: what a program asks of a system is proven only by running there.

**The checks on a server, on each system that xp is released for:** Linux, macOS and Windows. **Chosen,** because it is the only one that proves by running it what xp does on each system, though it is slow where the system is slow.

## Decision

A change enters `master` by a pull request, and only when GitHub Actions ran the checks and all passed. The lint and the tests on Linux are the same command that a person runs on their machine. The lint, the tests on every system and the analysis of the code run again on `master`, before a release, because two changes that passed apart may not pass together.

**What a change brings is looked at only in its pull request.** There a change also fails when it brings a dependency with a known vulnerability, or with a licence that was not accepted as one that goes with that of xp, or a secret in any of its commits. A licence that GitHub cannot tell passes, with only a line in the log. These checks compare the change with what `master` already has, so on `master` they would have nothing to compare, and a secret has to be found before it gets there.

**Four answers are required.** The first is of the lint, the form of the markdown and the tests on Linux and, in a pull request, of what the change brings. The second is of the tests on Windows: all of them on amd64, and on arm64, the other processor that it is released for, only the ones that ask something of the system, such as a lock, a process or a terminal, chosen by the words of their names, because the rest is the same code. The third is of the tests on macOS, on one of the two processors that it is released for, arm64. A test that skips itself on Windows or on macOS and not on Linux is a failure, so that nothing goes unproven with no word; only the few tests of what Windows cannot have, as the mode of a file, are not compiled there, and so do not count as skipped. The fourth is of the analysis of the code by SonarQube Cloud, which reads the coverage of the three systems and fails by the limits set there.

**Windows and macOS wait until a code owner asks for them.** Each update of a pull request, whoever made it, gets only the answers of Linux: the lint, the tests, what the change brings, and an analysis with the coverage of Linux alone, which passes over the code that only Windows compiles. When the change is ready, a code owner writes `run full CI` in a comment, and the tests on Windows and on macOS and the analysis with the coverage of the three run on the last commit. The same comment of anybody else is answered that only a code owner may ask, and runs nothing. Until then `master` waits for these answers, and a later commit needs another comment. On `master` all of these run without being asked for.

**A change of documents alone builds and tests nothing.** It is one whose every file is a markdown file or a picture under `docs/`, or a markdown file at the root of the repository or under `.github/`. The skill is no document here, since it goes inside the program. Of such a change the form of the markdown and the form of the decisions are checked and, in a pull request, its commits are searched for secrets, as those of any other. Nothing else runs, not even when a code owner asks for everything, and the four required answers are of these checks alone, so that it can be merged. When it cannot be known which files changed, everything runs. On `master` such a change publishes nothing ([design](../design/checks.md#a-change-of-documents-alone)).

**What depends on chance is tried before the merge, and holds nothing.** The code that reads what xp did not write is also run with inputs that a tool makes, others at each run. This is done in the pull request, when a code owner asks for Windows and macOS, and no pull request is refused for it, because the input that fails may have nothing to do with the change. It is not done on `master`: what is found after the merge needs another pull request and another release to be corrected ([design](../design/checks.md#the-inputs-that-go-makes)).

**An answer that did not come is a no.** GitHub takes a job that was skipped for one that passed, so a job that is required fails when what it waited for did not pass, and one that nobody asked for yet does not answer by the name that `master` requires ([design](../design/checks.md#the-jobs-that-are-never-skipped)).

**The checks cannot be used against the project.** The repository is public, so anybody can propose a change, and the checks run its code. Every action is pinned by its commit, each job has only the permission that it needs, and no token of the analysis is stored: at each run GitHub gives the job an identity, with which it signs in to SonarQube Cloud. The checks of a pull request from a fork start only after who maintains the repository approves them. A comment runs again the checks that the pull request already had, with the permissions and the cache of the pull request; a new run on `master` would give the code of a fork the cache from which `master` takes its tests ([design](../design/checks.md#the-comment-that-asks-for-everything)).

## Consequences

- The tests start git thousands of times, and are much slower on Windows and on macOS than on Linux. So on those two they run in parts, side by side, and on Windows what did not change is taken from a cache ([design](../design/checks.md)). They are still the longest wait of a pull request, some 20 to 30 minutes, but only once it is ready: a mistake that Linux shows is found and corrected before.
- What fails only on Windows or on macOS is found late, when a code owner asks, and the correction needs another comment.
- GitHub runs only five machines of macOS at a time for the whole account, and one pull request takes three. With two asked for at once, the second waits in part for the first.
- A test that reads a document does not run for a change of documents alone, so what it would find is found in the next change of something else.
- The hooks before a commit stay, as a quick answer, and prove nothing to others.
- GitHub gives a pull request from a fork no identity to sign in to SonarQube Cloud with, so the analysis cannot run, its job fails, and that pull request cannot be merged, also after a code owner asked for everything, unless it is of documents alone, which has no analysis. Its commits enter by a pull request from a branch of this repository.
- xp is also released for Linux on arm64 and for macOS on Intel, where no test runs. Each is the same code as on the other processor of its system, and what would fail only there is found by who uses it.

## Revisions

- **2026-12-15:** the analysis went from a server of the owner, whose address is private, to SonarQube Cloud; the hook before the push is gone, since the server runs the same checks.
- **2026-12-21 and 2026-12-22:** Windows, first compiled, then with the tests, but for the ones at a terminal, and required.
- **2026-12-23:** the tests at a terminal run on Windows too; a decision of its own, taken out of ADR-010.
- **2026-12-25:** the tests run on macOS too, and are required. Until then its code was only compiled.
- **2026-12-25:** a pull request is also checked for vulnerable dependencies, for licences and for secrets.
- **2026-12-26:** the tests no longer run on macOS with Intel. GitHub lost the machine in the middle of 4 of 76 of those jobs, which were also the last to end, and nobody uses xp there.
- **2026-12-27:** some of the tests run on Windows on arm64 too, before xp is released for it.
- **2026-12-27:** a pull request runs on Windows and on macOS only when a code owner asks. Until then every update of it, by anybody, ran everything.
- **2026-12-28:** inputs that a tool makes are tried before each release.
- **2026-12-30:** those inputs are tried only in a pull request, when a code owner asks for everything, and hold no release.
- **2026-12-30:** a change of documents alone builds and tests nothing, and only its documents are checked.
