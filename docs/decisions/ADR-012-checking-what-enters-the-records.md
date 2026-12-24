# ADR-012 — Checking what enters the records

**Date:** 2026-12-17

**Status:** Accepted — extends ADR-008, where it was written until 2026-12-23. Last revised on 2026-12-23 ([revisions](#revisions)).

## Context

xp keeps the records of the work on a project, its stories, spikes and bugs, as files in a git repository. AI assistants write them through the server of xp, and users by its command line or by hand. A record is free text, so a secret may get into one. Once committed, it stays in the history also after it is taken out of the file, and the remote brings it to every other host, as the machines that share the records are called here (ADR-011). pre-commit is a program that runs checks, its hooks, before a commit, and some of them find such things. But they are programs: they are downloaded, they run at each write, and the files that configure them are in the same repository, so they travel with the records.

The question is: **who decides that something checks the records on a machine, and what it runs there?**

## Alternatives considered

**Nothing checks.** xp commits with no hook, as it did until then, and a secret is a matter of the care of who writes. It costs nothing and downloads nothing. The default `.gitignore` keeps out the files that usually have secrets, but not a secret written in a record. Not kept: the mistake cannot be taken back, and it reaches every host.

**The check comes with the records.** The first write, or a tool of the server, installs the hooks, and each host runs what the files that arrive say. Every host would be guarded with nobody having to remember it. Rejected: it would download programs and make each write slower with no question, and it trusts the remote, so whoever writes in the records could run programs on every machine.

**The check is offered to the user, on each machine.** xp says that it exists, the user says yes or no there, and the yes is for the files that they saw. A host where nobody said yes has no check. **Chosen,** because what is run on a machine is for its person to decide.

## Decision

xp offers the hooks and never imposes them.

**The yes is of the user.** `xp setup` says what is downloaded and that each write takes longer, and asks. No tool of the server runs it, and an assistant does not accept for them ([design](../design/hooks.md#when-the-hooks-are-in-place)).

**The yes is for what they saw.** When a file that the hooks run with, such as the configuration of pre-commit at the root of the records, is new or changed, by another host, by hand or by a release of xp, no hook runs and xp writes no record until the user looks at the difference and answers: with a yes the hooks run with it, and with a no xp writes with no hooks. Readings go on, and so does bringing what other hosts wrote ([design](../design/hooks.md#the-files-that-the-yes-is-for)).

**Once given, it holds for the writes of xp too.** A hook that is installed sees only the commits that the user makes, because xp commits with the hooks of git off, so that those that the user set for their own work do not act on it (ADR-008). So xp runs them itself, before it changes anything, and what they refuse reaches neither the records nor the objects of git ([design](../design/hooks.md#how-a-write-goes-through-the-hooks)).

**A check refuses what should not enter, and corrects only the form of a text.** What is refused is a secret or a private key, a file that is too large, the marks of a conflict that was not solved, and a name that Windows cannot have. What is corrected is the markdown, and the rules for it that would change what a text says are off ([design](../design/hooks.md#what-the-hooks-search-and-correct)).

**The versions are fixed, and change with a release of xp.** A newer version is a change of the files, which asks every person again, so it is made by hand and not more often than it has to be ([design](../design/hooks.md#the-fixed-versions)).

## Consequences

- A host where nobody accepted writes with no check, and what it writes reaches the others.
- Each write takes longer, and on Windows some seconds more ([design](../design/hooks.md#what-the-hooks-cost)). A write whose hooks cannot run, or pass their limit of time, is refused ([design](../design/hooks.md#the-limit-of-the-hooks)).
- What a person changed by hand and a check refuses stops the writes of that project, and the exchange of records with the other hosts, until they correct it. Reading goes on.
- Nothing warns when a fixed version grows old.
- A secret still gets in where the searches do not look: in a binary file, in the name of a file or of a project, and in what the files that the user accepted tell them to pass over.

## Revisions

- **2026-12-20:** the limit of time counts only what the hooks run.
- **2026-12-22:** the hooks refuse a name that Windows cannot have.
- **2026-12-23:** the hooks are offered on Windows too; the version of Node, which the check of the markdown runs with, is one of the fixed versions; a decision of its own, taken out of ADR-008.
