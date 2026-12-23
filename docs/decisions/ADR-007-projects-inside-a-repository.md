# ADR-007 — Projects inside a repository

**Date:** 2026-12-13
**Status:** Accepted — extends ADR-002 and ADR-004. Revised in place on 2026-12-16: a project is a folder
with a `project.md`, with no database; closing a project and reading another one stay decided, and are not built yet.
Revised in place on 2026-12-22: a label is a name that Windows can have

## Context
The earlier decisions treated "project" and "repository" as the same thing. They are not: a
repository may be a monorepo with different projects, whose backlogs would mix, and in any
repository one initiative may end and another begin. The owner defined a project as an initiative
with a life cycle, and asked for the projects of a repository to be kept apart.

## Decision
- A project is an initiative with a life cycle, recorded inside a repository. A repository may
  have several, at the same time or in sequence.
- The `origin` identifies the repository. Inside it each project has its own label, which is
  the name of its folder, `<organization>/<repository>/<project>/` in the repository of the records
  (ADR-004), and its own numbers.
- The list of projects of a repository comes from the folders that have a `project.md`. That file also
  says the host, the organization and the name of the repository, and a project of another repository
  with the same path is refused, with both named.
- Every tool accepts the label of the project. Without it, the only project of the repository is used;
  with more than one, the server refuses and lists them.
- A label cannot be a word of the command line (ADR-009), nor a name that Windows cannot have (ADR-004,
  [design](../design/records.md#names-that-windows-cannot-have)), on any
  system, since the folder of the project is checked out there too. The parts of the address of the repository are
  not judged so: they name the repository, which the person does not choose in xp.
- The places of the artifacts (ADR-002) and the record language (ADR-005) belong to each project.
  Projects of the same repository may point to the same folders of decisions and contracts, and
  each points to its own project document.
- A project sees only its own records: today no tool and no command shows two at once.
- A project with no open iteration can be closed, with a date, and does not reopen. Not built yet.
- A project can read another with an authorization recorded in the one that reads, created through the
  command line. Not built yet.

## Alternatives considered
- The projects of a repository together, separated only logically — rejected by the owner in favour of
  physical separation.
- The place decides the project, such as a subfolder or the name of the worktree — rejected as
  the base because it fails when the session enters the worktree after the server has started and
  when two projects share a worktree; it may come later as a shortcut.
- A "current project" stored by the server and switched by a command — rejected because two
  agents on different projects of the same repository would switch each other's.
- A small file of the repository holding the list of projects — rejected because it brings back a file
  every project writes to.

## Consequences
- The projects in one repository of records share its lock and its history (ADR-008), so a write of one
  waits for a write of another, for the time of a commit. A project that needs its own lock, history or
  remote gets a folder of its own in the configuration of the host (ADR-002).
- Listing the projects reads one small file in each folder.
- Until closing is built, a repository with a finished project and a new one needs the label in each
  call.

A spike had validated one database file for each project, the way of
version 0.1.0.
