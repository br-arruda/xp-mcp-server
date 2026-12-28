# ADR-004 — The records are markdown files in a git repository

**Date:** 2026-12-13

**Status:** Accepted — extends ADR-001. Last revised on 2026-12-27 ([revisions](#revisions)).

## Context

The records of the work, its iterations, stories, spikes and bugs, are kept outside the repository of the code (ADR-001). Version 0.1.0 of xp had their structure in a SQLite database, on one machine, and their prose in files beside it. It did not last: an item was in two places, no editor opened the database, and nothing carried it to another machine or told who changed what. The owner works on more than one machine, sometimes with no network, and wants the same backlog on all of them. They also want to read and correct a record with the editor that they already use.

The question is: **in what are the records kept, so that a person opens them in any editor and has the same on every machine, also with no network?**

## Alternatives considered

**A database on each machine,** SQLite, as in 0.1.0. It is fast, it checks what is written, and two writers at once are its business. Rejected: no editor opens it, and the copies of two machines cannot be joined without writing a synchronization.

**A database on a server.** All the machines see the same, always. PostgreSQL was the choice for one day, and was left because a server to keep asked more than it gave. libSQL and Turso were tried on a server of the owner's own. Rejected: with no network one could at most read a copy, and a server with its certificates is much to keep for a few hundred kilobytes of text. Besides, the maintainers of libSQL had moved their new work to Turso, whose server had no authentication and mixed the transactions of two clients.

**The issues of GitHub.** They have an interface, a history and links to the code, with nothing to install. Rejected: every reading needs the network and a credential. They may still show the backlog one day, copied there by an AI assistant, but never be its source.

**Files in a repository of git.** Any editor opens them, git is already on every machine, and it gives the history, the exchange and the work with no network. It had been set aside when xp was first designed, for two costs: every file has to be read and checked, and nothing protects two writers at once. **Chosen,** when the other ways had shown costs greater than these two, which xp can pay: it says the file and the line of what it cannot read, and writes under a lock (ADR-008).

## Decision

Each record is one markdown file, in an ordinary repository of git that belongs to the user, with its working tree, so that they walk through it with their own tools. A bare one would have nothing to corrupt, and nothing to open either.

**A file says each thing once.** The fields are at the top, in YAML, and the prose is below, under headings. The kind of the record, its number and its iteration come from the path alone, so no field can contradict them: `it06/S066.md` is the story 66, of iteration 6 (S is a story, K a spike and B a bug), and `backlog/S066.md` is the same story while no iteration has it. YAML and TOML were both measured over some 1,600 items and iterations of real projects, and lost nothing; YAML is what people and tools expect there.

**An item may be in no iteration.** What is not planned yet needs only a title, and has a folder of its own, the backlog, beside those of the iterations. To plan it is to move its file, and its number stays. An iteration made only to hold such items was the other way, and it would look like planned work, with an end that never comes.

**xp gives the numbers.** Stories, spikes and bugs share one sequence in the project, because a number is what a person says aloud. Nobody chooses it, and it is never given again. It changes only when two machines, working apart, gave the same one to two items (ADR-011).

**xp reads only what an item needs.** The fields are a closed list, and so are the few sections with a meaning, as the acceptance criteria or the result. Any other heading or text is kept as it is and given no meaning. What must be consulted as data becomes a field.

**A person is a writer like any other.** They create, change and move records with any editor. xp judges the state that it finds, says what to correct in which line, and lets no broken file hide the others.

**An assistant that changes what an item says tells xp which version it read,** so that it does not write over a change made meanwhile by another. The version is a short hash of what the item holds. With an old one xp changes nothing, and answers the item as it is now. Adding to the end of the text needs no version, and neither does the command line, where `xp edit` with a flag changes the item as it is at that moment, and in the editor compares it with what was opened. Nor does a move to another iteration or to the backlog: it changes where the item is and nothing that it says, so it writes over nobody, and what could make it wrong, as an item that another started or concluded meanwhile, xp looks at in the item as it is at that moment. One case is left: when a join gave a number to another record and one session was told of it, another session, which had read the number before, moves that other record, and sees its title in the answer. A counter in a field was the other way, and would not notice a change made by hand.

**Every name can be checked out on every system.** The records made on one machine are checked out on the others, and Windows refuses some names, so xp creates none of those, on any system. The folders of the organization and of the repository are the exception, since their names come from the address of the repository and nobody chooses them in xp.

## Consequences

- Every command reads the files of the project; there is no index to go out of date, and none to make it fast.
- An assistant that changes an item pays for a reading before, and of two that read the same version the second is refused.
- A person can write by hand what xp would refuse, and xp then shows as a problem what it can see in the files as they are (ADR-015).
- A number written in prose, such as "see 66", is only text, and does not follow a record whose number changes (ADR-011).
- Without a remote the folder is the only copy, and is for the user to back up.
- The records of version 0.1.0 are not read, and nothing migrates them.

## Revisions

- **2026-12-14:** a write to an item requires the version that was read.
- **2026-12-16:** another title and file name; files in git take the place of the database.
- **2026-12-17 and 2026-12-18:** a bug is an item of its own; an item may have tags.
- **2026-12-22:** no write creates a name that Windows cannot have.
- **2026-12-23:** the text is led by the question that it answers; the rules of the method went to ADR-015, and the order of the work to ADR-016.
- **2026-12-27:** an item may be in the backlog, in no iteration; a move needs no version.
