# ADR-007 — Projects inside a repository

**Date:** 2026-12-13
**Status:** Accepted — extends ADR-002 and ADR-004

## Context
The earlier decisions treated "project" and "repository" as the same thing. They are not: a
repository may be a monorepo with different projects, whose backlogs would mix, and in any
repository one initiative may end and another begin. The owner defined a project as an initiative
with a life cycle, and asked for the projects of a repository to be kept apart. A spike
(`spikes/database-per-project/`) validated one database file per project.

## Decision
- A project is an initiative with a life cycle, recorded inside a repository. A repository may
  have several, at the same time or in sequence.
- The `origin` identifies the repository. Inside it each project has its own label and its own
  database file, `~/.local/share/xp/<organization>/<repository>/<project>/xp.db`, with its item
  texts next to it, in `iterations/` by default (ADR-002).
- The list of projects of a repository comes from the folders. Each project keeps in its own file
  whether it is open or closed and which other projects it may read.
- Every tool accepts the label of the project. Without it, the only open project of the repository
  is used; with more than one open, the server refuses and lists the open ones.
- The storage configuration (ADR-002) and the record language (ADR-005) belong to each project.
  Projects of the same repository may point to the same folders of decisions and contracts, and
  each points to its own project document.
- A project sees only its own records. Reading another project requires an authorization recorded
  in the project that reads, created through the command line.
- A project is born open and is closed with a date. It closes only when it has no open iteration,
  and a closed project does not reopen.
- Every write to a database uses WAL, a busy timeout and immediate transactions.

## Alternatives considered
- One file per repository with all its projects inside, separated only logically — rejected by
  the owner in favour of physical separation; it was not measured, only reasoned about.
- The place decides the project, such as a subfolder or the name of the worktree — rejected as
  the base because it fails when the session enters the worktree after the server has started and
  when two projects share a worktree; it may come later as a shortcut.
- A "current project" stored by the server and switched by a command — rejected because two
  agents on different projects of the same repository would switch each other's.
- A small file of the repository holding the list of projects and the authorizations — rejected
  because it brings back a file every project writes to.
- No barrier in the server for reading another project, only a rule in the skills — rejected.

## Consequences
- The path in ADR-004 gains the `<project>` level, and "one file per project" there now reads
  with this meaning of project.
- Servers of different projects never wait for each other. Measured in the spike: two processes
  writing 2,000 records each to two files had no failed or delayed write; on the same file,
  without a busy timeout most writes failed, and with one they all succeeded in a queue.
- What belongs to the repository has no database of its own. Listing the projects costs one
  read-only open per folder, about 0.27 ms each in the spike.
- The authorization is a barrier against accidents, not against bad faith: the server cannot tell
  a call of the user from one of the assistant, and the assistant can run the command line.
- The busy timeout covers the database only; how a text file is replaced without dropping a
  concurrent save is in ADR-001.
