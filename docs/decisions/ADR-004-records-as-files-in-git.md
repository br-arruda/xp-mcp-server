# ADR-004 — The records are markdown files in a git repository

**Date:** 2026-12-13

**Status:** Accepted — extends ADR-001. Last revised on 2026-12-29 ([revisions](#revisions)).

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

**A file says each thing once.** The fields are at the top, in YAML, and the text is below. The kind of the record and its number come from the path alone, so no field can contradict them: `stories/S066.md` is the story 66, `bugs/B112.md` is the bug 112, and `spikes/K074/` is the spike 74, a folder with its report, `README.md`, and its code. The title is the first line of the text, a heading `# <title>`, and is in no field. YAML and TOML were both measured over some 1,600 items and iterations of real projects, and lost nothing; YAML is what people and tools expect there.

**A file stays where it was created.** Until model 5 of the records, the number that says what they may hold (ADR-021), an item was in the folder of its iteration, and to plan it was to move its file. Each move broke every link to it, in its project and in the others (ADR-022), and an editor or the page of a git host follows only a path. Now the iteration is a field, `iteration: 6`, and an item with no such field is in the backlog. What may change is a field, and what never changes is the path. One folder for all the items would serve the links as well; the owner chose a folder for each type, because they find their way better among subfolders.

**The title is a heading because the tools of markdown look for one.** A language server, the program that tells an editor where a link leads and what cites a file, was tried with one (marksman): it finds what cites an item only from a heading of level 1, and answers nothing for a title in the fields. With the title in both places there would be two to keep equal, and a checker of markdown that counts the field as a heading would see two first headings. The rest of the line is the title as it is written, with nothing escaped. Whoever asks xp for an item, or creates one, still gets and gives the title by itself.

**An item may be in no iteration.** What is not planned yet needs only a title, and is in the backlog. To plan it is to write its iteration, and its number and its file stay. An iteration made only to hold such items was the other way, and it would look like planned work, with an end that never comes.

**An iteration keeps its folder,** `it06/`, with its file `iteration.md` and its title in a field. Its items are not there anymore. A field that names an iteration that does not exist, or a file in the folder of another type, is shown as a problem, as any other thing that a person has to correct.

**xp gives the numbers.** Stories, spikes and bugs share one sequence in the project, because a number is what a person says aloud. Nobody chooses it, and it is never given again. It changes only when two machines, working apart, gave the same one to two items (ADR-011).

**xp reads only what an item needs.** The fields are a closed list, and so are the few sections with a meaning, as the acceptance criteria or the result. Any other heading or text is kept as it is and given no meaning. What must be consulted as data becomes a field.

**A person is a writer like any other.** They create, change and move records with any editor. xp judges the state that it finds, says what to correct in which line, and lets no broken file hide the others.

**An assistant that changes what an item says tells xp which version it read,** so that it does not write over a change made meanwhile by another. The version is a short hash of what the item holds. With an old one xp changes nothing, and answers the item as it is now. Adding to the end of the text needs no version, and neither does the command line, where `xp edit` with a flag changes the item as it is at that moment, and in the editor compares it with what was opened. Nor does a move to another iteration or to the backlog: it changes only the field of the iteration and nothing else that the item says, so it writes over nobody, and what could make it wrong, as an item that another started or concluded meanwhile, xp looks at in the item as it is at that moment. One case is left: when a join gave a number to another record and one session was told of it, another session, which had read the number before, moves that other record, and sees its title in the answer. A counter in a field was the other way, and would not notice a change made by hand.

**Every name can be checked out on every system.** The records made on one machine are checked out on the others, and Windows refuses some names, so xp creates none of those, on any system. The folders of the organization and of the repository are the exception, since their names come from the address of the repository and nobody chooses them in xp.

### How the records of before pass to this

The new places are model 6 of the records. All the projects of a repository of records pass to it together, in one commit of its own, right before the first write of an xp that knows it (ADR-021). A project at a time was the other way, and was left because the model is one for all of them, so an older xp would stop at the first project anyway, and because a link from one project to another would have to be written again each time that one of the two passed. Until that write, the xp that knows the new places reads the old ones as they are.

**What moves.** Each story, bug and spike, whatever its status, goes to the folder of its type, a spike with all that is in its folder. The number of the iteration goes from the path to the field, and the title from the field to the first line. The text that an item already had stays below it, also when it has a heading of level 1 of its own; only when it already starts with that same title is the line not written twice. No date of an item changes, because nobody changed the item.

**The links are kept.** The new folders are as deep as the old ones, so a relative link that leaves the project, or that goes to its settings, is still right. In every record of the repository, xp writes again the relative links to an item that moves, and those of an item to a file that was beside it and stays. A link that led nowhere stays as it was. A link with a whole commit in its address leads to the same text for ever. A link to the page of a file on a branch, written outside the records, as in a pull request, breaks once, and xp cannot correct it.

**The folders of before stay with what is not an item.** The folder of an iteration has its own file, and any file that a person put there. `backlog/` goes away when nothing is left in it. An item created or moved by hand into one of these folders after that is shown as a problem that says where it goes, and is not read until it is there.

**Nothing is lost, and xp proves it before the commit.** What was changed by hand is committed apart, before, as in every write (ADR-008). Then xp reads the records as they were and as they will be, and commits only when every item has the same type, number, iteration, title, fields and text. When a file cannot be read, or two items have the same number, nothing passes, and the refusal names each file to correct. Until it is corrected nothing is written in these records, and reading goes on. The commit can be undone with git, with the model in it, for as long as nothing was written after it.

**Two machines that pass apart meet with no conflict,** because the passage depends only on the files and says nothing of the day or of the machine. What another machine wrote in the old places and did not send yet waits there. Once that machine is updated, xp takes the three texts of a join, what it had before and the two sides, to the new places, and only then joins them (ADR-011).

**A machine with an older xp writes nothing, and sees no item.** It says that the records are of a later model and which release to install, refuses every write, and still receives what the others send. But it looks for the items in the old places. With xp 0.24.0 it was tried: the backlog comes empty, and each file is told as one to be moved into the folder of an iteration. That advice is wrong, and to follow it by hand undoes the passage of that item, so the machine has to be updated before it is used. The same holds for the server of an assistant that was open during the update, until the assistant is started again.

## Consequences

- Every command reads the files of the project; there is no index to go out of date, and none to make it fast.
- An assistant that changes an item pays for a reading before, and of two that read the same version the second is refused.
- A person can write by hand what xp would refuse, and xp then shows as a problem what it can see in the files as they are (ADR-015).
- On 2026-12-29 the new places of the files are decided and not built. xp 0.24.0 writes model 5.
- A link to an item never breaks because the item was planned, and an editor or the page of a git host can follow it.
- Who opens the folder of an iteration no longer finds its items there. What an iteration has is asked of xp, or searched in the fields. `xp edit iteration` still opens a copy with its items, which xp gathers.
- An iteration that gets another number, because two machines created the same one, takes the field of its items along (ADR-011). Before, the folder did it.
- The passage is one large commit. Every item goes once through the checks that the user accepted (ADR-012), so what they refuse in an old item has to be corrected first.
- A number written in prose, such as "see 66", is only text, and does not follow a record whose number changes (ADR-011).
- Without a remote the folder is the only copy, and is for the user to back up.
- The records of version 0.1.0 are not read, and nothing migrates them.

### Left open

The owner did not decide these. Each says what holds until they do, chosen as what changes least.

- **The iterations.** They keep their folders and their title in a field. The title could become a heading too, in the same passage, so that a language server finds what cites an iteration.
- **When the records pass.** At the first write, with no question, as the rule of the models says. It could wait for a yes of the user, because every other machine then has to be updated.

## Revisions

- **2026-12-14:** a write to an item requires the version that was read.
- **2026-12-16:** another title and file name; files in git take the place of the database.
- **2026-12-17 and 2026-12-18:** a bug is an item of its own; an item may have tags.
- **2026-12-22:** no write creates a name that Windows cannot have.
- **2026-12-23:** the text is led by the question that it answers; the rules of the method went to ADR-015, and the order of the work to ADR-016.
- **2026-12-27:** an item may be in the backlog, in no iteration; a move needs no version.
- **2026-12-29:** an item is in the folder of its type and no longer in the one of its iteration, which is a field; its title is the first heading of its text and no longer a field; how the records of before pass to it.
