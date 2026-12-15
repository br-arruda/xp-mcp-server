# ADR-004 — SQLite per project, with fixed columns and a JSON document

**Date:** 2026-12-13
**Status:** Accepted — revised in place on 2026-12-14: the spike is its own record type, and the label of an
item is unique in the project; a write to an item requires the version that was read; a deleted
item is a status, set and undone only at the command line

## Context
The real content of the records is irregular: the label of a story may be `14a` or `B1` and
repeats across iterations, a spike shows up as a story whose points read "Spike 2h", and each
project carries fields the
others do not have. The methodology itself has already changed format. A schema made only of
columns would force a database migration at every variation; one free document per artifact would
bring back the problem of the huge file.

## Decision
- The database is SQLite, one file per project, in the project's local folder and next to the
  texts: `~/.local/share/xp/<organization>/<repository>/<project>/xp.db` (the `<project>` level
  comes from ADR-007).
- There are six record types: project, iteration, story, spike, review and technical debt.
- Each record has a few fixed columns, used to find, filter and order: internal identifier, type,
  visible label, title, status, parent, order, created at, updated at and closed at.
- The content specific to the type goes in a JSON document: for a story, acceptance criteria,
  points, theme, origin and discard reason. The server validates the document against a schema
  with few required fields and accepts extra fields.
- A spike is not a story with special points. It is an item of an iteration, ordered together
  with the stories, with its own document: the uncertainties it sets out to answer and its time
  box, both required when it is created, and the discovery, required to conclude it. The points
  of a story are a number; a time box belongs to a spike.
- The key is the internal identifier. The visible label of a story or a spike is unique in the
  project, so one label names one item whatever its iteration. Iterations have their own labels,
  also unique in the project.
- Every answer of a story or a spike carries a version: a short hash of what the item holds,
  computed when it is read. A tool that changes the item takes the version of the caller's last
  read; inside the write transaction the server computes it again and, when they differ, changes
  nothing and answers the current item. The version is not stored, so it needs no column, and
  the order of the item is left out of it: reordering one item never makes stale what was read of
  the others.
- Deleting a story or a spike sets the status `deleted`; nothing leaves the database, and the
  document keeps the status the item had and the date. The label stays taken. A deleted item is
  left out of every listing and count, and a tool that names it answers only that the label
  belongs to a deleted item. Only the command line deletes, lists the deleted and recovers, and a
  recovery returns the item to the status it had. A closed iteration takes back only what agrees
  with its record: no open item, and a discarded one only when it ended. So a discarded item
  deleted before its iteration closed as finished stays deleted, readable at the command line.
- The database itself refuses a repeated label: a unique index for the stories and spikes of the
  project and one for its iterations. Every write creates the table and the indexes when they are
  missing, so a database written before an index existed gains it at its first write. That is as
  far as the schema changes by itself: there is no mechanism to alter a column.
- Links (implements, supersedes, extends, inherits from, origin of) live in their own table,
  because they are queried in both directions.
- The server enforces the methodology's invariants: an identifier is never reused, a discard
  requires a date and a reason, an iteration is archived only whole.

## Alternatives considered
- Everything in columns — rejected by the owner; it does not fit the irregularity of the real
  records.
- One whole JSON document per artifact, such as the entire backlog in one record — rejected
  because it repeats the huge file.
- A single database per machine for all projects — rejected because it mixes the projects, makes
  them compete for the same write lock and separates the database from the texts.
- Invariants only in the skills, with the server merely storing — rejected because it repeats the
  risk of the files: nothing prevents marking an abandoned story as done.
- A version counter in a column — rejected because the table of an existing database would have
  to be altered, and nothing alters a column; the hash needs none.
- Deletion as a tool of the MCP server — rejected by the owner because of the risk: an assistant
  must not be able to take a record out of sight, nor to bring one back.
- A recovery to any status — rejected because changing the status alone would leave a done item
  without its date or a concluded spike without its discovery; the item returns as it was and a
  change of status follows the usual rules.

## Consequences
- Backing up a project is copying a folder; a corrupted file affects a single project.
- Servers of different projects never touch the same file. SQLite allows one writer at a time per
  database file, so contention exists only between agents working on the same project.
- A field inside the JSON has no guarantee of being the same across projects, and searching by it
  is worse; whatever is used to filter stays in a column.
- Listing every project on a machine requires walking the folders.
- Labels that repeat across iterations in records written before the server have to be made
  unique when those records are migrated.
- Two callers that read the same item and both write: the second is refused and has to read
  again and merge. Every write to an item costs one read before it.
- An assistant that meets a deleted label can only tell the person; it cannot see what was there.
- Risk: the decision assumes that the cgo-free SQLite driver offers the JSON functions. The
  package documentation suggests it does without stating it; a test in the first story that
  touches the database confirms it.
