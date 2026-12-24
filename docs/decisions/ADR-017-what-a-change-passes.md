# ADR-017 — What a change passes before it reaches master

**Date:** 2026-12-15

**Status:** Accepted — it was in ADR-010 until 2026-12-23. Last revised on 2026-12-23 ([revisions](#revisions)).

## Context

What reaches `master` is published (ADR-010), so there is no later moment to find a mistake. The changes are written mostly by assistants, and the owner does not review code line by line. xp keeps the records of other people and asks much of the system: locks, processes, links, terminals. These are not the same on Linux, macOS and Windows. Until the fourth iteration the checks ran only on the machine of whoever pushed, before the commit and before the push.

The question is: **what proves that a change can enter `master`?**

## Alternatives considered

**The checks on the machine of whoever pushes.** The answer comes at once, and costs nobody a wait. Rejected: it proves only that one machine, with one system, and only when the hooks are installed there. Nobody else sees the result.

**The checks on a server, on one system,** with the code for the others compiled but not run. It was so for the first releases, and is the fastest. Rejected when xp came to Windows: what a program asks of a system is proven only by running there.

**The checks on a server, on each system for which the tests can run.** **Chosen,** because it is the only one that proves what is published, though it is slow where the system is slow.

## Decision

A change enters `master` by a pull request, and only when GitHub Actions ran the checks and all passed. The lint and the tests on Linux are the same command that a person runs on their machine. All the checks run again on `master`, before a release.

**Three answers are required.** The first is of the lint and the tests on Linux. The second is of the tests on Windows, where no test is left out that Linux does not leave out too. The third is of the analysis of the code by SonarQube Cloud, which reads the coverage of both. The owner's own server made the analysis at first, and was replaced because its address is private and it could show no public badge.

**An answer that did not come is a no.** GitHub takes a job that was skipped for one that passed, so the jobs that are required always run, and fail when what they waited for did not pass ([design](../design/checks.md#the-jobs-that-are-never-skipped)).

**The checks cannot be used against the project.** The repository is public. Every action is pinned by its commit, each job has only the permission that it needs, and no token of the analysis is stored.

## Consequences

- Windows takes much longer to start a program, and the tests start git thousands of times. So they run there in parts, side by side, with what did not change taken from a cache ([design](../design/checks.md)). It is still the longest wait of a pull request.
- The hooks before a commit stay, as a quick answer, and prove nothing to others.
- A pull request from a fork gets no identity for the analysis, so that job fails and somebody has to decide.
- No job runs the tests on macOS. What is particular to it is only compiled.

## Revisions

- **2026-12-15:** the analysis went to SonarQube Cloud, and the hook before the push is gone.
- **2026-12-21 and 2026-12-22:** Windows, first compiled, then with all the tests, and required.
- **2026-12-23:** the tests at a terminal run on Windows too; a decision of its own, taken out of ADR-010.
