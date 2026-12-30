# ADR-008 — Writing the records on one host

**Date:** 2026-12-14

**Status:** Accepted — extends ADR-004 and ADR-007. Not all that is here is built ([what is](#consequences)). Last revised on 2026-12-30 ([revisions](#revisions)).

## Context

xp keeps the records of the work on a project, its stories, spikes and bugs, for AI assistants, which use its server, and for the users who use its command line. The records are markdown files in a git repository, so that a person can read and correct them with the editor and the git that they already use (ADR-004). On one host, then, the same folder is written by several assistants, by the command line and by that person, at the same time, and any of them may be interrupted. An editor takes no lock, and git says nothing about a file that was saved after it looked.

The question is: **whose folder is it, while all of them write in it?**

The answer has to keep the records readable at every moment and lose nobody's text, and it cannot take from the user the editing by hand, which is one of the reasons why the records are files.

## Alternatives considered

**xp owns the folder.** Only xp writes in it, and the user asks xp for each change. It is the model of version 0.1.0 of xp, which kept the structure of the records in a database, and the easiest one to make safe: one writer, one lock, a library of git inside the program, and no other git to deal with. Rejected: it takes away the editing by hand, for which the files took the place of the database.

**xp is the gatekeeper.** The user may write in the folder, and xp refuses to write while something there is not committed, or contradicts itself. The history is exact, and xp never has to judge what it finds. Rejected: the user would have to commit before each command, and would be locked out of the very commands that correct a contradiction.

**xp is a guest in a repository of the user.** It works with the same git that they use, under its locks and its rules, takes in what they did by hand, and does not write over it. It is the one that costs most to build, because xp comes to depend on a program and on systems that it does not control. **Chosen,** because it is the only one that leaves the folder to the user.

## Decision

xp writes the records as a guest in a repository that is of the user. The rest follows from that.

**It keeps its work apart from theirs.** Each write of xp is one commit, by the author `xp`, with only the paths that it changed, and with none of what the git of the user is set to do at a commit, such as a hook of their own or a signature. The hooks that xp offers to check the records, and that the user accepted, are run by xp itself before the commit (ADR-012). What was changed by hand is committed by xp first, apart from the write, so that the history tells one from the other. A record that contradicts itself, such as an open item in an iteration that is closed, is shown and refuses nothing, since the write may be what corrects it ([design](../design/writing.md#the-commit-of-a-write)).

**It does not throw away what it finds.** Right before a file is replaced, git is asked about it, and the write is refused when it has a change made by hand that could not be committed before, as in a file that git ignores ([design](../design/writing.md#before-a-file-is-replaced)). A record that is a symbolic link was put there by someone, and is not written over ([design](../design/writing.md#a-link)). The code of a spike, an experiment kept beside its record, may have a file that git ignores: it may have a secret, and is not committed ([design](../design/writing.md#the-code-of-a-spike-that-git-ignores)). What the editor of `xp edit` opens is a draft apart, so that nobody reads or commits what is half done ([design](../design/editing.md#drafts)).

**It waits for its turn.** Among themselves, the processes of xp take turns by locks of the system, which frees one when the last process that holds it ends, so that a crash does not leave it behind ([design](../design/writing.md#the-locks)). A write holds the lock of its project from its start to its end, so that the next one in the same project waits for all of it. The lock of the records, one for all the projects in the folder, it holds only while it looks at the files and while it records. The hooks run in between, with nobody of another project waiting for them, unless the files change again and again meanwhile. After them xp looks again: when a file that the change came from is another by then, the change is made again from the new one, or refused when it is no longer valid, so that it does not undo what another process or the user did meanwhile. What is recorded is what the hooks saw. The exception is the move of a spike whose code has a git repository inside, because there git reads the files by itself. What is not of one project alone, such as a new project or the joining of what came from another host, holds the lock of the records from its start to its end, and keeps every other write out.

The records of all the projects of an organization stay in one folder and on one branch, although the writes wait for each other there. With nine writes at once, on a machine that other work kept busy, a single lock made a write wait some 5 seconds, 20 at the worst, and a few gave up; the hooks were most of that time. With a lock for each project, in a prototype and with the writes in different projects, it was 1 second, 4 at the worst, and none gave up. A queue by order of arrival was tried and rejected: nobody is passed, but the usual wait was twice as long, because a command stands in line more than once. Records apart for each project were rejected without a trial: git has a branch in one folder only, so each project would need a branch, and something would have to join them all, for no shorter wait than the locks already give.

Only a write needs its turn. A command that only reads waits a moment for the write in course and, if it has not ended, answers with what was last committed, and says so ([design](../design/writing.md#a-reading-while-another-writes)). A write that waited in vain says which process holds the lock. No network is used while the lock of the records is held (ADR-011). An editor and the git of the user take no part in the locks, so xp waits for a git that is at work, and takes away only a lock of git that no living git holds. When it waited in vain, the refusal names the git, or each one that it may be, and says who started it, so that the user knows which one to let finish or to end. It learns which git is at work from what the system publishes about the processes that run, and opens no other process to read its memory, on any system: a program that keeps records has no reason to look into the other programs of the user ([design](../design/processes.md#a-git-at-work-in-the-repository)).

**It cleans up after itself.** A write that could not be finished is undone, or finished by the next command. When what stopped it is a file that the system does not let xp change, the refusal names the file, gives the reason, and says that nothing was written and when the same command can go on ([design](../design/writing.md#a-file-that-the-system-does-not-let-xp-change)). A program that xp started and that reaches its limit is ended with all that it had started ([design](../design/processes.md#what-is-started-as-a-tree)).

What is checked before it enters the records is a decision of its own, ADR-012.

## Consequences

- On 2026-12-30 all of this is built, but for the folder of each organization (ADR-002). Until it is, the projects of all the organizations share one folder and its lock, unless the file of the machine gives a project a folder of its own.
- The user goes on working in the folder with their own tools, and any state can be taken back with git.
- xp depends on the git of the host and on what each system offers: how a program is ended, whether a file that is open can be replaced, whether a folder keeps the mode of a file or a link. The rules above are the same on every system. How they are met is not, and the design documents say it for each one.
- A git of the user makes xp wait, and may make it refuse. On Linux that is a git at work in the records. On macOS and on Windows xp does not know where a git works, so when a lock of git was left behind, any git that runs counts ([design](../design/processes.md#a-git-at-work-in-the-repository)).
- Between the last look at a file and its replacement there is an instant in which a save of an editor is lost. No lock closes it, since editors take none.
- A write whose files were changed while the hooks ran goes through them once more, so it takes longer. Where the user goes on saving, the hooks run in the end with the lock of the records held, and the other projects wait for them, as they all did before.
- When xp is killed, what it had started does not end the same way everywhere. On Windows it ends with xp, except the editor and where Windows refuses xp the means for it. On Linux and macOS it goes on with no limit of time. What a write had started holds a lock along with xp, so a hook that hangs makes each next write of its project wait and give up, until a person ends it. The other projects go on, unless the hooks were running with the lock of the records held ([design](../design/processes.md#when-xp-is-killed)).

## Revisions

- **2026-12-16:** another title and file name. It told how the database of a project was opened; with the files in git (ADR-004) it came to tell how they are written beside a person.
- **2026-12-17:** what xp writes goes through the hooks that the user accepted.
- **2026-12-21 and 2026-12-22:** how the decision is met on Windows; xp reads the memory of no other process.
- **2026-12-23:** a record that is a link is not written over on any system. The text is led by the question that it answers; how the decision is met went to `docs/design/`, and the hooks to ADR-012.
- **2026-12-25:** a reading no longer waits for a slow write, which on a loaded machine kept every project from being read. A write no longer waits for the hooks of another project: each project has a lock, and the hooks run outside the one of the records. What is committed is the very text that the hooks saw, also when a person saves in the moment of the commit. What a write says when the system refuses a file, or when a git kept it waiting, holds on every system, and not on Windows alone.
- **2026-12-30:** the records that stay in one folder and on one branch are those of an organization, and no longer all of them (ADR-002).
