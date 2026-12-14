# ADR-004 — SQLite per project, with fixed columns and a JSON document

**Date:** 2026-12-13
**Status:** Accepted — revised in place on 2026-12-14: the spike is its own record type, and the label of an
item is unique in the project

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

## Consequences
- Backing up a project is copying a folder; a corrupted file affects a single project.
- Servers of different projects never touch the same file. SQLite allows one writer at a time per
  database file, so contention exists only between agents working on the same project.
- A field inside the JSON has no guarantee of being the same across projects, and searching by it
  is worse; whatever is used to filter stays in a column.
- Listing every project on a machine requires walking the folders.
- Labels that repeat across iterations in records written before the server have to be made
  unique when those records are migrated.
- Risk: the decision assumes that the cgo-free SQLite driver offers the JSON functions. The
  package documentation suggests it does without stating it; a test in the first story that
  touches the database confirms it.
