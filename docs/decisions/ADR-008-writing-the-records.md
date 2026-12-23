# ADR-008 — Writing the records on one host

**Date:** 2026-12-14

**Status:** Accepted — extends ADR-004 and ADR-007. Last revised on 2026-12-23 ([revisions](#revisions)).

## Context

xp keeps the records of the work on a project, its stories, spikes and bugs, for assistants, which use its server, and for persons, who use its command line. The records are markdown files in a git repository, so that a person can read and correct them with the editor and the git that they already use (ADR-004). On one host, then, the same folder is written by several assistants, by the command line and by that person, at the same time, and any of them may be interrupted. An editor takes no lock, and git says nothing about a file that was saved after it looked.

The question is: **whose folder is it, while all of them write in it?** The answer has to keep the records readable at every moment and lose nobody's text, and it cannot take from the person the editing by hand, which is one of the reasons why the records are files.

## Alternatives considered

**xp owns the folder.** Only xp writes in it, and the person asks xp for each change. It is the model of the database that the records came from, and the easiest one to make safe: one writer, one lock, a library of git inside the program, and no other git to deal with. Rejected: it takes away the editing by hand, for which the files took the place of the database.

**xp is the gatekeeper.** The person may write in the folder, and xp refuses to write while something there is not committed, or contradicts itself. The history is exact, and xp never has to judge what it finds. Rejected: the person would have to commit before each command, and would be locked out of the very commands that correct a contradiction.

**xp is a guest in a repository of the person.** It works with the same git that they use, under its locks and its rules, takes in what they did by hand, and does not write over it. It is the one that costs most to build, because xp comes to depend on a program and on systems that it does not control. **Chosen,** because it is the only one that leaves the folder to the person.

## Decision

xp writes the records as a guest in a repository that is of the person. The rest follows from that.

**It keeps its work apart from theirs.** Each write of xp is one commit, by the author `xp`, with only the paths that it changed, and with none of what the git of the person is set to do at a commit, such as a hook or a signature. What was changed by hand goes before it, in commits of its own, so that the history tells one from the other. What contradicts itself is shown and refuses nothing, since the write may be what corrects it ([design](../design/writing.md#the-commit-of-a-write)).

**It does not throw away what it finds.** Right before a file is replaced, git is asked about it, and the write is refused when it has a change that could not be committed ([design](../design/writing.md#before-a-file-is-replaced)). A record that is a link was put there by someone, and is not written over ([design](../design/writing.md#a-link)). The code of a spike, an experiment kept beside its record, may have a file that git ignores: it may have a secret, and is not committed ([design](../design/writing.md#the-code-of-a-spike-that-git-ignores)). What the editor of `xp edit` opens is a draft apart, so that nobody reads or commits what is half done ([design](../design/editing.md#drafts)).

**It waits for its turn.** Among themselves, the processes of xp share one lock, kept by the system, so that a crash does not leave it behind ([design](../design/writing.md#the-lock)). No network is used while it is held (ADR-011). An editor and the git of the person take no part in that lock, so xp waits for a git that is at work, and takes away only a lock of git that no living git holds. It learns which git is at work from what the system publishes about the processes that run, and opens no other process to read its memory, on any system: a program that keeps records has no reason to look into the other programs of the person ([design](../design/processes.md#a-git-at-work-in-the-repository)).

**It cleans up after itself.** A write that could not be finished is undone, or finished by the next command. A program that xp started and that reaches its limit is ended with all that it had started ([design](../design/processes.md#what-is-started-as-a-tree)).

What is checked before it enters the records is a decision of its own, ADR-012.

## Consequences

- The person goes on working in the folder with their own tools, and any state can be taken back with git.
- xp depends on the git of the host and on what each system offers: how a program is ended, whether a file that is open can be replaced, whether a folder keeps the mode of a file or a link. The rules above are the same on every system. How they are met is not, and the design documents say it for each one.
- A git of the person makes xp wait, and may make it refuse. On Linux that is a git at work in the records. On macOS and on Windows xp does not know where a git works, so when a lock of git was left behind, any git that runs counts ([design](../design/processes.md#a-git-at-work-in-the-repository)).
- Between the last look at a file and its replacement there is an instant in which a save of an editor is lost. No lock closes it, since editors take none.
- When xp is killed, what it had started does not end the same way everywhere. On Windows it ends with xp, except the editor and where Windows refuses xp the means for it. On Linux and macOS it goes on with no limit, and what a write had started keeps the lock, so a hook that hangs has each next command wait and give up, until a person ends it ([design](../design/processes.md#when-xp-is-killed)).

## Revisions

- **2026-12-16:** another title and file name. It told how the database of a project was opened; with the files in git (ADR-004) it came to tell how they are written beside a person.
- **2026-12-17:** what xp writes goes through the hooks that the person accepted.
- **2026-12-21 and 2026-12-22:** how the decision is met on Windows; xp reads the memory of no other process.
- **2026-12-23:** a record that is a link is not written over on any system. The text is led by the question that it answers; how the decision is met went to `docs/design/`, and the hooks to ADR-012.
