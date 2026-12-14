# ADR-001 — Split of the records between repository, database and local files

**Date:** 2026-12-13
**Status:** Accepted — revised in place on 2026-12-14: the database also keeps the record of a spike;
until the server keeps the long text, the skill keeps it in one file per iteration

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
- **In ordinary files outside the repository:** the long text. Each story and each iteration has
  at most one markdown file, at a path derived from its identifier, holding context, refinement,
  breakdown, results, lessons learned and review defects. The server creates and reads the whole
  file and never interprets its content. Until the server does that, the skill keeps this text
  itself, in one file per iteration, `iterations/<iteration label>.md` in the folder of the
  project, with a heading per item; the story that brings the texts to the server decides what
  becomes of those files.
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
