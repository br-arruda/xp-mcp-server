# ADR-004 — The records are markdown files in a git repository

**Date:** 2026-12-13

**Status:** Accepted — extends ADR-001. Last revised on 2026-12-30 ([revisions](#revisions)).

## Context

The records of the work, its iterations, stories, spikes and bugs, are kept outside the repository of the code (ADR-001). The owner works on more than one machine, sometimes with no network, and wants the same backlog on all of them. They also want to read and correct a record with the editor that they already use.

The question is: **in what are the records kept, so that a person opens them in any editor and has the same on every machine, also with no network?**

## Alternatives considered

**A database on each machine,** SQLite. It is fast, it checks what is written, and two writers at once are its business. It was tried, with the prose in files beside it. Rejected: an item was in two places, no editor opens the database, nothing tells who changed what, and the copies of two machines cannot be joined without writing a synchronization.

**A database on a server.** All the machines see the same, always. PostgreSQL asks for a server to keep, which is more than it gives. libSQL and Turso were tried on a server of the owner's own. Rejected: with no network one could at most read a copy, and a server with its certificates is much to keep for a few hundred kilobytes of text. Besides, the maintainers of libSQL had moved their new work to Turso, whose server, when it was tried, had no authentication and mixed the transactions of two clients.

**The issues of GitHub.** They have an interface, a history and links to the code, with nothing to install. Rejected: every reading needs the network and a credential. They may still show the backlog one day, copied there by an AI assistant, but never be its source.

**Files in a repository of git.** Any editor opens them, git is already on every machine, and it gives the history, the exchange and the work with no network. It has two costs: every file has to be read and checked, and nothing protects two writers at once. **Chosen,** because the other ways cost more than these two, which xp can pay: it says the file and the line of what it cannot read, and writes under a lock (ADR-008).

## Decision

Each record is one markdown file, in an ordinary repository of git that belongs to the user, with its working tree, so that they walk through it with their own tools. A bare one would have nothing to corrupt, and nothing to open either. Each organization has a repository of its own, in a folder with its name, such as `~/.local/share/xp/acme/`, so that what is of one never meets what is of another (ADR-002).

**A file says each thing once.** The fields are at the top, in YAML, and the text is below. The kind of the record and its number come from the path alone, so no field can contradict them: `stories/S066.md` is the story 66, `bugs/B112.md` is the bug 112, `iterations/06.md` is the iteration 6, and `spikes/K074/` is the spike 74, a folder with its report, `README.md`, and its code. The title is the first line of the text, a heading `# <title>`, and is in no field. YAML and TOML were both measured over some 1,600 items and iterations of real projects, and lost nothing; YAML is what people and tools expect there.

**A file stays where it was created.** The iteration of an item is a field, `iteration: 6`, and an item with no such field is in the backlog. To plan an item changes a field, and not the path, which changes only when the project is renamed (ADR-007) or the exchange between machines gives the record another number (ADR-011). In a folder for each iteration, to plan an item would be to move its file, and each move would break every link to it, in its project and in the others (ADR-022), since an editor or the page of a git host follows only a path. One folder for all the items would serve the links as well; the owner chose a folder for each type, because they find their way better among subfolders.

**The title is a heading because the tools of markdown look for one.** A language server, the program that tells an editor where a link leads and what cites a file, was tried with one (marksman): it finds what cites an item only from a heading of level 1, and answers nothing for a title in the fields. With the title in both places there would be two to keep equal, and a checker of markdown that counts the field as a heading would see two first headings. The rest of the line is the title as it is written, with nothing escaped but a line break. Whoever asks xp for an item, or creates one, gets and gives the title by itself.

**A line break in a title is written as `<br>`.** A title may have one, and a heading is one line. The mark goes in the place of each break, and the title is kept whole. The other ways were to refuse such a title, to change the break into a space, or to keep the title in a field too, with its first line as the heading. The first asks for work by hand, the second changes what a person wrote, and the third has the title in two places. In a heading `<br>` is always a line break, also when a person wrote it, and nothing escapes it. The cost, which the owner accepted, is that a title cannot show the text `<br>`.

**A project is in `projects/<project>/`,** in the repository of its organization, whether it has a repository of code or not. In a folder named after the repository of code, its place would depend on one that the project may not have, or may get later (ADR-007), and to move it would break the links to all its items. By its label alone, it moves only if the project is renamed. The organization is in no path inside the records: it is the folder where the whole repository of them is.

**An item may be in no iteration.** What is not planned yet needs only a title, and is in the backlog. To plan it is to write its iteration, and its number and its file stay. An iteration made only to hold such items was the other way, and it would look like planned work, with an end that never comes.

**The iterations have their folder too,** `iterations/`, beside the ones of the types of item, with one file for each, such as `iterations/06.md`. The owner wants each type of record in its own folder, and a folder for each iteration would hold a single file. The title of an iteration is the first heading of its text, as the one of an item, so that a language server also finds what cites an iteration, and there is one rule for both. A field that names an iteration that does not exist, or a file in the folder of another type, is shown as a problem, as any other thing that a person has to correct.

**xp gives the numbers.** Stories, spikes and bugs share one sequence in the project, because a number is what a person says aloud. Nobody chooses it, and it is never given again. It changes only when two machines, working apart, gave the same one to two items (ADR-011).

**xp reads only what an item needs.** The fields are a closed list, and so are the few sections with a meaning, as the acceptance criteria or the result. Any other heading or text is kept as it is and given no meaning. What must be consulted as data becomes a field.

**A person is a writer like any other.** They create and change records with any editor, and plan an item by writing its iteration in the field. xp judges the state that it finds, says what to correct in which line, and lets no broken file hide the others.

**An assistant that changes what an item says tells xp which version it read,** so that it does not write over a change made meanwhile by another. The version is a short hash of what the item holds. With an old one xp changes nothing, and answers the item as it is now. Adding to the end of the text needs no version, and neither does the command line, where `xp edit` with a flag changes the item as it is at that moment, and in the editor compares it with what was opened. Nor does a move to another iteration or to the backlog: it changes only the field of the iteration and nothing else that the item says, so it writes over nobody, and what could make it wrong, as an item that another started or concluded meanwhile, xp looks at in the item as it is at that moment. One case is left: when a join gave a number to another record and one session was told of it, another session, which had read the number before, moves that other record, and sees its title in the answer. A counter in a field was the other way, and would not notice a change made by hand.

**Every name can be checked out on every system.** The records made on one machine are checked out on the others, and Windows refuses some names, so xp creates none of those, on any system. The folder of an organization is around the records and not in them, so git carries it to no machine: each one makes it, with the name that the address of a repository or a person gave (ADR-006).

### Left open

The owner did not decide this, and it waits for them.

- **An organization whose name a system cannot have as a folder.** What xp does with it there was not said.

## Consequences

- Every command reads the files of the project; there is no index to go out of date, and none to make it fast.
- An assistant that changes an item pays for a reading before, and of two that read the same version the second is refused.
- A person can write by hand what xp would refuse, and xp then shows as a problem what it can see in the files as they are (ADR-015).
- A link to an item never breaks because the item was planned, and an editor or the page of a git host can follow it.
- An iteration has no folder to open in a file manager and see its items. Who wants them asks xp, or searches the files for `iteration: 6`. The command `xp edit iteration` opens all the items of one, in a copy that xp gathers.
- An iteration that gets another number, because two machines created the same one, takes the field of its items along (ADR-011).
- A number written in prose, such as "see 66", is only text, and does not follow a record whose number changes (ADR-011).
- An organization without a remote has its folder as the only copy, which is for the user to back up.

## Revisions

- **2026-12-14:** a write to an item requires the version that was read.
- **2026-12-16:** another title and file name; files in git take the place of the database.
- **2026-12-17 and 2026-12-18:** a bug is an item of its own; an item may have tags.
- **2026-12-22:** no write creates a name that Windows cannot have.
- **2026-12-23:** the text is led by the question that it answers; the rules of the method went to ADR-015, and the order of the work to ADR-016.
- **2026-12-27:** an item may be in the backlog, in no iteration; a move needs no version.
- **2026-12-29:** an item is in the folder of its type, and its iteration is a field; the title of an item and of an iteration is the first heading of its text; a project is in `projects/<project>/`.
- **2026-12-30:** each organization has a repository of records of its own; a line break in a title is written as `<br>`; the iterations are in `iterations/`, one file for each. The text tells only the model, and no longer how the records come to it nor what is built.
