# ADR-001 — Split of the records between repository, database and local files

**Date:** 2026-12-13
**Status:** Accepted — revised in place on 2026-12-14: the database also keeps the record of a spike.
Revised in place on 2026-12-15: the server keeps the long text, records where each file is and
replaces it without dropping what somebody else saved

## Context
The XP methodology keeps every record in markdown files inside the repository today. The backlog
changes in two out of every three commits, the history of closed iterations exceeds 1 MB in one of
the measured projects, and structure written as text tables decays: the status column shows up in
more than a dozen shapes. At the same time, the code cites decisions by identifier, and the owner
wants to keep reading, editing and running texts and spikes in the editor of his choice.

## Decision
The splitting rule: what goes into the repository is what someone with only the clone needs in
order to change the code without breaking a decision; the progress of the work stays out of it.

- **In the repository, as markdown files written by the skills:** decisions (ADR), the project
  contract, the UX contract with its `UX-NNN` records, and a single project document with the
  vision and the architecture. The server keeps no copy of them, only the link by label
  (`ADR-020`, `UX-004.1`).
- **In the database:** the structure of the work in progress, that is, iterations, stories,
  spikes, reviews and technical debts, with status, dates, order, links and short fields.
- **In ordinary files outside the repository:** the long text. Each story, each spike and each
  iteration has at most one markdown file, holding context, refinement, breakdown, results,
  lessons learned and review defects. The server reads and writes the whole file and never
  interprets its content: it imposes no structure, the headings are a suggestion of the skill,
  and what must be consulted as data becomes a field of the record, not a section of text.
  - **Where a text is.** By default `iterations/<iteration label>.md` for an iteration and
    `iterations/<iteration label>/<item label>.md` for a story or a spike, in the folder of the
    project. A write through the server records the place in the document of the record, as
    `text_place` (the storage and the path relative to it), and from then on the record says
    where the text is. A record with no place has its text at the default place, which is how a
    file that existed before is served with no step of the person. A recorded place that the
    server did not write (another shape, a path that leaves the folder) refuses the text of that
    record alone. The place is written only by the server and stays out of the version of an
    item. A label that cannot be a file name cannot have a text.
  - **Files that existed before.** The skill kept one file per iteration with a heading per
    item. Such a file stays as the text of its iteration; nothing is split or migrated, and a
    new item gets a file of its own.
  - **Replacing a text.** A caller gives the version of the text it read. The new text is
    written whole beside the file; the current file is moved aside and what was moved is
    compared with that version; when it differs, it goes back and nothing is written; the new
    file is put in place only where no file is, by a rename that does not replace. What was
    moved becomes `<name>.previous`, the one previous copy, also when a save of an editor took
    the place meanwhile, since it is what that save replaced. No lock file, which an editor
    would ignore, and no hard link. Among agents the write queues on the write transaction of
    the database.
  - **Adding to the end.** A caller may add to the end of a text without giving a version,
    whatever the file holds then: it is the one write of a text that takes none, for what only
    accumulates (a result, a lesson, the point a review reached).
  - **Moving an item** to another iteration moves the file of its text and the previous copy,
    and refuses the move when the destination is taken.
  - **Through the tools** a text whose file is not valid UTF-8 is neither read nor written; the
    command line reads and writes its bytes.
- **Spikes:** a directory with code and a `README`, in the repository when it accepts it and in
  the local path when it does not. The record of the spike (uncertainties, time box, discovery
  and status) lives in the database, like the other items of an iteration.

The evolution table of the vision stops existing as hand-maintained text: the evolution is the
list of iterations in the database, with date, motivation and status.

## Alternatives considered
- Everything in files in the repository, as today — rejected because of the volume, the noise in
  the git history and the structure that decays in text.
- Everything in the database, with a web editor for the texts — rejected because it means
  building an editor, and spike code does not fit in a database.
- One file per story with a header of fields — rejected because the server would have to parse
  and validate every file, the status would be text again and two simultaneous writes would be
  unprotected.
- History exported to the repository when an iteration closes — rejected because it keeps the
  volume in git; the lessons that must last become a decision or a contract rule at closing.
- Vision in the database — rejected by the owner: it stays next to the architecture, in the
  project document.

## Consequences
- Closing an iteration becomes a status change; no text is cut and pasted between files.
- The database and the local texts are the only copy of the backlog and the history, with no git
  behind them. The backup is a copy of the project's local folder.
- The server cannot prevent an accepted decision from being edited, because it is a file; the git
  history is what protects it.
- A decision born from a spike kept outside the repository must carry the conclusion written in
  it.
- Deleting the text file of an item breaks nothing: the item is left without text.
- A write does not protect a text from a program that saves in place while the write runs. An
  editor that truncates and writes the same file can be read cut short; a program that appends
  to the file, creating it when it is not there, can create a short file while the text is moved
  aside, and that file is then taken as a save that replaced the text. In both the whole text
  goes to the previous copy, with a refusal that says so when a file took the place, and is gone
  at the next accepted write. In tests with more than 400 such saves or appends a second against
  three agents for 10 seconds, a few writes in thousands ended that way; at the pace of a person
  it needs a coincidence of microseconds. An editor that saves by rename lost nothing in more
  than 4000 saves.
- Where the filesystem has no rename that does not replace (other systems than Linux; 9p, NFS),
  the place is checked and then the file is renamed, and a save that lands between the two is
  replaced; it stays in no copy.
- A crash between moving the current file aside and putting the new one in place leaves the text
  in a hidden file beside it, and nothing brings it back by itself.
- A commit of the database that fails after a file was written or moved leaves the file as
  written and the record without the new place.
