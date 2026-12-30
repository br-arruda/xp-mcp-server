# ADR-004 — The records are markdown files in a git repository

**Date:** 2026-12-13

**Status:** Accepted — extends ADR-001. Not all that is here is built ([what is](#consequences)). Last revised on 2026-12-30 ([revisions](#revisions)).

## Context

The records of the work, its iterations, stories, spikes and bugs, are kept outside the repository of the code (ADR-001). Version 0.1.0 of xp had their structure in a SQLite database, on one machine, and their prose in files beside it. It did not last: an item was in two places, no editor opened the database, and nothing carried it to another machine or told who changed what. The owner works on more than one machine, sometimes with no network, and wants the same backlog on all of them. They also want to read and correct a record with the editor that they already use.

The question is: **in what are the records kept, so that a person opens them in any editor and has the same on every machine, also with no network?**

## Alternatives considered

**A database on each machine,** SQLite, as in 0.1.0. It is fast, it checks what is written, and two writers at once are its business. Rejected: no editor opens it, and the copies of two machines cannot be joined without writing a synchronization.

**A database on a server.** All the machines see the same, always. PostgreSQL was the choice for one day, and was left because a server to keep asked more than it gave. libSQL and Turso were tried on a server of the owner's own. Rejected: with no network one could at most read a copy, and a server with its certificates is much to keep for a few hundred kilobytes of text. Besides, the maintainers of libSQL had moved their new work to Turso, whose server had no authentication and mixed the transactions of two clients.

**The issues of GitHub.** They have an interface, a history and links to the code, with nothing to install. Rejected: every reading needs the network and a credential. They may still show the backlog one day, copied there by an AI assistant, but never be its source.

**Files in a repository of git.** Any editor opens them, git is already on every machine, and it gives the history, the exchange and the work with no network. It had been set aside when xp was first designed, for two costs: every file has to be read and checked, and nothing protects two writers at once. **Chosen,** when the other ways had shown costs greater than these two, which xp can pay: it says the file and the line of what it cannot read, and writes under a lock (ADR-008).

## Decision

Each record is one markdown file, in an ordinary repository of git that belongs to the user, with its working tree, so that they walk through it with their own tools. A bare one would have nothing to corrupt, and nothing to open either. Each organization has a repository of its own, in a folder with its name, such as `~/.local/share/xp/acme/`, so that what is of one never meets what is of another (ADR-002).

**A file says each thing once.** The fields are at the top, in YAML, and the text is below. The kind of the record and its number come from the path alone, so no field can contradict them: `stories/S066.md` is the story 66, `bugs/B112.md` is the bug 112, `iterations/06.md` is the iteration 6, and `spikes/K074/` is the spike 74, a folder with its report, `README.md`, and its code. The title is the first line of the text, a heading `# <title>`, and is in no field. YAML and TOML were both measured over some 1,600 items and iterations of real projects, and lost nothing; YAML is what people and tools expect there.

**A file stays where it was created.** Before, an item was in the folder of its iteration, and to plan it was to move its file. Each move broke every link to it, in its project and in the others (ADR-022), and an editor or the page of a git host follows only a path. Now the iteration is a field, `iteration: 6`, and an item with no such field is in the backlog. What may change is a field, and what never changes is the path. One folder for all the items would serve the links as well; the owner chose a folder for each type, because they find their way better among subfolders.

**The title is a heading because the tools of markdown look for one.** A language server, the program that tells an editor where a link leads and what cites a file, was tried with one (marksman): it finds what cites an item only from a heading of level 1, and answers nothing for a title in the fields. With the title in both places there would be two to keep equal, and a checker of markdown that counts the field as a heading would see two first headings. The rest of the line is the title as it is written, with nothing escaped but a line break. Whoever asks xp for an item, or creates one, still gets and gives the title by itself.

**A line break in a title is written as `<br>`.** A title may have one, because a field in YAML could hold it, and a heading is one line. The mark goes in the place of each break, and the title is kept whole. The other ways were to leave the record in its old folder until a person corrected the title, to change the break into a space, or to keep such a title in a field too, with its first line as the heading. The first asks for work by hand, the second changes what a person wrote, and the third has the title in two places. In a heading `<br>` is always a line break, also when a person wrote it, or when a title of before had it as text, and nothing escapes it. The cost, which the owner accepted, is that a title cannot show the text `<br>`.

**A project is in `projects/<project>/`,** in the repository of its organization, whether it has a repository of code or not. Before, its folder was inside two others, named after the organization and the repository. Its place would then depend on a repository that the project may not have, or may get later (ADR-007), and to move it would break the links to all its items. By its label alone, it moves only if the project is renamed. The organization stays, but outside: it is the folder where the whole repository of records is, and in no path inside it.

**An item may be in no iteration.** What is not planned yet needs only a title, and is in the backlog. To plan it is to write its iteration, and its number and its file stay. An iteration made only to hold such items was the other way, and it would look like planned work, with an end that never comes.

**The iterations have their folder too,** `iterations/`, beside the ones of the types of item, with one file for each, such as `iterations/06.md`. The owner wants each type of record in its own folder. Before, each iteration was a folder, `it06/`, with its file `iteration.md` and its items; without the items, a folder for each would hold a single file. The title of an iteration is the first heading of its text, as the one of an item, so that a language server also finds what cites an iteration, and there is one rule for both. A field that names an iteration that does not exist, or a file in the folder of another type, is shown as a problem, as any other thing that a person has to correct.

**xp gives the numbers.** Stories, spikes and bugs share one sequence in the project, because a number is what a person says aloud. Nobody chooses it, and it is never given again. It changes only when two machines, working apart, gave the same one to two items (ADR-011).

**xp reads only what an item needs.** The fields are a closed list, and so are the few sections with a meaning, as the acceptance criteria or the result. Any other heading or text is kept as it is and given no meaning. What must be consulted as data becomes a field.

**A person is a writer like any other.** They create and change records with any editor, and plan an item by writing its iteration in the field. xp judges the state that it finds, says what to correct in which line, and lets no broken file hide the others.

**An assistant that changes what an item says tells xp which version it read,** so that it does not write over a change made meanwhile by another. The version is a short hash of what the item holds. With an old one xp changes nothing, and answers the item as it is now. Adding to the end of the text needs no version, and neither does the command line, where `xp edit` with a flag changes the item as it is at that moment, and in the editor compares it with what was opened. Nor does a move to another iteration or to the backlog: it changes only the field of the iteration and nothing else that the item says, so it writes over nobody, and what could make it wrong, as an item that another started or concluded meanwhile, xp looks at in the item as it is at that moment. One case is left: when a join gave a number to another record and one session was told of it, another session, which had read the number before, moves that other record, and sees its title in the answer. A counter in a field was the other way, and would not notice a change made by hand.

**Every name can be checked out on every system.** The records made on one machine are checked out on the others, and Windows refuses some names, so xp creates none of those, on any system. Before, the folders of the organization and of the repository were an exception, since their names came from the address of the repository. Inside the records there are none of them anymore. The folder of an organization still has a name that came from there, but it is around the records and not in them, so git carries it to no machine.

### How the records of before pass to this

What the records may hold is told by a number at their root, their model, and an xp writes only up to the model that it knows (ADR-021). Until model 5 the items are in the folders of the iterations, and each project in `<organization>/<repository>/<project>/`. The new places are model 6.

**The records go to the folder of their organization.** Today one repository may have projects of several, told by the first folder of each. After the passage each organization is a repository apart. What follows is told of a repository whose projects are all of one organization, and each organization has a model of its own. How one with several is divided is [left open](#left-open). To take a clone to another folder is in no commit, so git does not bring it to the other machines.

**All the projects of a repository of records pass together, in one commit of its own,** before anything else is written by an xp that knows the new places. Until then it reads the old ones as they are. One project at a time was the other way. It was left because the model is one for all of them, so an older xp would stop at the first project anyway, and because a link from one project to another would have to be corrected each time that one of the two passed.

**Two projects of one organization with the same label are told apart before.** They would get the same folder. The passage is refused while there are any, and names them, for the user to rename all but one. In two organizations the same label is no obstacle. It is done with `xp edit project --label <new>` (ADR-007).

**The user says yes first.** An older xp shows no backlog once the records have passed, as told below, so nobody should find it out by surprise. xp says so, asks at `xp setup`, and refuses every write until then, with what to run; reading goes on. The other way was that the first write does the passage with no question, as with the other models, and it was left for that surprise. An assistant never answers for the user. Only the machine that does the passage asks: the others receive it done.

**The files at the root are corrected before.** The root of the records may have files that name the old folders. One is the configuration of the hooks, the checks that the user accepted (ADR-012), which leaves the code of a spike out of what is corrected in a text by the folder where it is. Left as it is, the hooks would rewrite the notes beside a spike in `spikes/`. So the release that brings model 6 brings a configuration that knows the old and the new folders. xp puts it in the place of the one that an earlier release wrote, and since the file changed, each machine that runs the hooks asks its user for the yes to them again, and writes nothing until then. That yes comes before the one of the passage. A file that the user changed xp does not touch: it names each one at the root that has an old folder in it, such as that configuration, the `.gitignore` or the list of what the search for secrets passes over, and the passage waits until the user corrected it or said that it is right.

**What moves.** The folder of each project goes to `projects/<project>/`, with all that is in it, and moves only this once. In it each story, bug and spike, whatever its status, goes to the folder of its type, a spike with all that is in its folder. The number of the iteration goes from the path to the field, and the title from the field to the first line, above the text that was there. The file of each iteration goes from `it06/iteration.md` to `iterations/06.md`, and its title to the first line, in the same passage. No date changes, because nobody changed the record.

**A text that already has a heading of level 1 is kept whole,** below the title, also when it starts with the same words, and the title is then seen twice. To drop the first line when it is equal to the title would take away something that a person wrote.

**A file that cannot be read holds back no other.** It stays in its old folder, and is shown with what could be read and with what to correct. So do two items of one number that would get the same place, and the items of a project whose settings cannot be read. The next write after the correction takes them. If nothing passed until every file of every project were right, no file would be left behind, and one of them would stop everybody.

**The links are corrected.** `it06/`, `backlog/`, `stories/` and `iterations/` are all one level below the project, so a relative link from an item or an iteration to something else in its project, outside these folders, still leads there. Three kinds of link would break, and xp writes them again, in every record of every project: the ones that lead to an item or to an iteration, since both moved, the ones from one of them to a file that stayed in the folder where it was, such as a picture, and the ones that leave the folder of the project, since it moved. A link that already led nowhere stays as it was. A link on the page of a git host that names a commit still opens the file as it was in that commit. One that names a branch, written outside the records, as in a pull request, breaks, and xp cannot correct it.

**Nothing is lost, and xp proves it before the commit.** What was changed by hand is committed apart, before, as in every write (ADR-008). Then xp reads the records as they were and as they will be. Each item must have the same type, number, iteration and title, though the last two are written elsewhere, the same other fields, and below the title the same text, but for the links that were corrected. Of an iteration the same is asked. Otherwise nothing is committed.

**The passage does not go through the hooks.** They have a limit of time, and in it would not fit a thousand items on every machine. They also have nothing to find: xp only puts in another place what was already in the records, as when an item moved from one iteration to another, which they never looked at either. What was changed by hand before does go through them.

**There is no way back once the others received it.** The passage is sent as any write is. The history keeps each file as it was, and any text can be taken from there, but what goes wrong is corrected forward.

**Two machines that pass apart meet with no conflict,** because the new files depend only on the old ones, and not on the day or on the machine. A machine that was behind may still have changes, in the old folders, that it did not send. They stay in it, and once it is updated xp first takes them to the new places, with the version that both machines had in common, and then joins them with what came (ADR-011).

**A machine with an older xp writes nothing, and sees no project.** It says that the records are of a later model and which release to install, refuses every write, and still receives what the others send. But it looks for the projects and the items in the old folders. With xp 0.24.0 it was tried with only the items in the new places: the backlog comes empty, and xp says of each file that it should be moved into the folder of an iteration. With the project in another folder too, which was not tried, it should find no project at all. What it then advises, to move the files or to create the project, is wrong, and the machine has to be updated instead. The same happens in an assistant that was open during the update, whose server is still the older xp, until it is started again. On the machine where the records went to the folder of their organization, an older xp also looks for the repository one folder above it. What it does there was not tried.

### Left open

The owner did not decide this, and it waits for them.

- **How a repository with projects of several organizations is divided.** It was not said how each one keeps its history, which one keeps the remote of today and which gets a new one, what becomes of the old repository, whether one yes is enough for all of them, or how a machine that did not do the passage gets its records in the new folders. Nor was it said what becomes of a link, written by hand, from a project to one of another organization, or of a project that has today a folder and a remote of its own, when the rest of its organization is elsewhere.

## Consequences

- On 2026-12-30 the records are files in git, and the repository for each organization, the new places of the files, the title as a heading, with `<br>` for a line break, and the passage to all of it are decided and not built. xp writes model 5. Until the rest is built, all the organizations are in one repository, a project is in `<organization>/<repository>/<project>/`, an item is in the folder of its iteration, or in `backlog/`, which says its iteration, the file of an iteration is `iteration.md` in that folder, the title of both is a field, and to plan an item moves its file, which breaks the links to it.
- Every command reads the files of the project; there is no index to go out of date, and none to make it fast.
- An assistant that changes an item pays for a reading before, and of two that read the same version the second is refused.
- A person can write by hand what xp would refuse, and xp then shows as a problem what it can see in the files as they are (ADR-015).
- An item that somebody puts back by hand in an old folder, after the passage, is read and keeps its number, and is shown as something to correct. It is told from one that did not pass by its title, which is no longer in a field. Its field, and not the folder, says its iteration, and xp does not move it.
- A link to an item never breaks because the item was planned, and an editor or the page of a git host can follow it.
- An iteration has no folder to open in a file manager and see its items. Who wants them asks xp, or searches the files for `iteration: 6`. The command `xp edit iteration` still opens all the items of one, in a copy that xp gathers.
- An iteration that gets another number, because two machines created the same one, takes the field of its items along (ADR-011). Before, the folder did it.
- The passage holds the lock of the records from its start to its end, so the writes of every project wait for it, and the ones that waited in vain are tried again. How long it takes was not measured.
- Two rules of the [contract](../contract.md) change with the release that brings model 6, in the same change as the code. The one that takes the type, the number and the iteration of a record from its path alone will take only the type and the number. The one by which the model is raised only in the commit of the write that first uses it will have the passage as its exception, with the yes of the user.
- A number written in prose, such as "see 66", is only text, and does not follow a record whose number changes (ADR-011).
- An organization without a remote has its folder as the only copy, which is for the user to back up.
- The records of version 0.1.0 are not read, and nothing migrates them.

## Revisions

- **2026-12-14:** a write to an item requires the version that was read.
- **2026-12-16:** another title and file name; files in git take the place of the database.
- **2026-12-17 and 2026-12-18:** a bug is an item of its own; an item may have tags.
- **2026-12-22:** no write creates a name that Windows cannot have.
- **2026-12-23:** the text is led by the question that it answers; the rules of the method went to ADR-015, and the order of the work to ADR-016.
- **2026-12-27:** an item may be in the backlog, in no iteration; a move needs no version.
- **2026-12-29:** an item is in the folder of its type and no longer in the one of its iteration, which is a field; its title is the first heading of its text and no longer a field; how the records of before pass to it. On the same day the owner decided what was left open: the title of an iteration is a heading too; the passage waits for a yes; what becomes of a file that cannot be read, of an item in an old folder and of a text that has a heading of level 1. Then also that every project is in `projects/<project>/`, and that the passage waits until no two have the same label. What becomes of a title with a line break was then seen to be missing, and was left open.
- **2026-12-30:** each organization has a repository of records of its own, to whose folder the passage takes the records of today, and the label of a project is unique only in its organization. A line break in a title is written as `<br>` in the heading, where that text is always a break. The iterations are in `iterations/`, one file for each, and no longer each in a folder of its own. What these leave without an answer is [left open](#left-open).
