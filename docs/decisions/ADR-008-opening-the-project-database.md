# ADR-008 — Opening the project database

**Date:** 2026-12-14
**Status:** Accepted — extends ADR-004 and ADR-007

## Context
Building the first iteration settled points that ADR-004 and ADR-007 left open, and the review of
the iteration asked for them to be recorded. The busy timeout does not cover two processes
creating the same database at the same instant: when two connections switch a brand-new file to
WAL together, SQLite answers `SQLITE_BUSY` at once instead of waiting. A reader without a busy
timeout fails at random while a writer holds the lock. A folder of a project can be copied as a
backup, and two hosts can serve the same organization and repository path.

## Decision
- A new database is created directly at its final path. Only the switch to WAL is tried again,
  for a bounded time; once the file is in WAL, the busy timeout alone makes writers wait. The
  owner rejected writing a draft file and hard-linking it to the final path.
- Readers open the database through a read-only connection that also has the busy timeout, and
  every read of one answer runs inside one transaction, so it sees a single snapshot.
- The project record keeps the host and the path of its repository. A database recorded for
  another host with the same path is not used, and the error names both repositories.
- The name of the folder is the identity of the project. A database whose recorded label differs
  from the name of its folder is not a project of the repository.
- A database that cannot be read affects only its own project: the others are still used when
  named by their label. Without a label, a folder that cannot be read or that holds the record of
  another project makes the choice refuse and say which folder it is, because the server cannot
  tell whether that folder is an open project.

## Alternatives considered
- A draft file hard-linked to the final path once written — rejected by the owner.
- Returning an error to the process that loses the race at creation, to be tried again by hand —
  rejected by the owner in favour of the bounded retry.
- A lock file created exclusively while the database is born — rejected because a crash leaves
  the lock behind.
- The host as a level of the path — not adopted now; the path decided in ADR-006 stays, and the
  record carries the host.

## Consequences
- Two processes creating the same project at the same instant both succeed, and so do two
  processes writing to an existing project; both are tested with real processes.
- A crash during creation leaves a file that the next creation completes.
- A copy of a project folder inside the repository folder never answers as the project it was
  copied from; until it is renamed back or removed, calls without a label are refused.
- Only `https`, `ssh` and `user@host:path` origins are accepted.
- The start date of a story or a spike, and who started it when the caller says so, live in the
  item document and are written only by the server, like the discard reason and the discovery of
  a spike.
