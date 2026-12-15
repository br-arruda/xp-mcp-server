# ADR-002 — Storage configuration per project

**Date:** 2026-12-13
**Status:** Accepted — revised in place on 2026-12-14: until the server answers where each artifact
lives, the skill carries the default paths. Revised in place on 2026-12-15: the server answers and
changes the configuration; the texts of the items are kept only in the local folder

## Context
Projects differ in where each artifact may live: some repositories accept folders for decisions
and spikes, some accept no methodology file at all, and some mirror the backlog in GitHub issues.
Today this configuration is a section in the agent instructions, inside the repository itself,
which already requires writing to it.

## Decision
- Each project has a storage configuration kept in the project database and served by the
  server (`read_settings`, `change_settings`, `xp show settings`, `xp edit settings`). The skills
  ask the server where each artifact lives. A project with nothing set answers the defaults
  below, and only what was changed is kept.
- The server identifies the project from the git `origin`.
- Each kind of file (project document, decisions, contracts, spikes, item texts) has its own
  destination: a folder in the repository or a local folder outside it. The server answers a
  place in the repository as a path relative to its root, and a local one as an absolute path in
  the folder of the project.
- The server only keeps and answers the places of the project document, the decisions, the
  contracts and the spikes; it never reads or writes those files.
- The texts of the items are the files the server itself reads and writes, so they are kept only
  in the local folder of the project: the server never reads or writes files of the repository
  (ADR-006). Their path inside that folder can change. Decided by the owner on 2026-12-15; a
  text versioned in the repository is to be refined together with the remote destinations.
- Changing a destination moves no file. When the path of the item texts changes, every record
  that has a file at the place it had by default gets that place recorded (ADR-001), so no text
  goes out of sight; only texts created afterwards go under the new path.
- The structure of the backlog always lives in the database. GitHub Issues is only a projection,
  one issue per iteration, never the source.
- The server does not talk to GitHub: it hands over the finished issue body, and the skill
  publishes it.
- The configuration is changed through a server tool or the command line.

Defaults for a new project:

| Artifact | Destination | Path |
|---|---|---|
| Project document | repository | `docs/project.md` |
| Decisions | repository | `docs/decisions/` |
| Contracts | repository | `docs/` |
| Spikes | repository | `spikes/` |
| Item texts | local | `iterations/` |
| Backlog projection | none | |

## Alternatives considered
- Keep the section in the agent instructions — rejected because it requires writing to the
  repository, which is what some projects do not allow.
- An issue as the source of the backlog — rejected because the server would have to query GitHub
  on every read, with network and credentials, and the database would stop being the source.
- The server publishing the issues — rejected to keep it free of network and credentials.
- Configuration in a hand-editable TOML file — rejected because it puts structure back into
  text, which the server would have to validate.

## Consequences
- A repository that accepts nothing has every destination set to "local"; there is no separate
  rule for that case.
- The history of the items is not versioned in git for now: their texts stay local.
- The path of the item texts must be a folder: one that is or passes through a file is refused.
- The configuration is checked when it is changed through the server, not when it is read: one
  changed in the database by hand is used as it is, and can take the texts out of the folder of
  the project. The authorization is a barrier against accidents (ADR-007).
- A path of the item texts inside the folder of one iteration can make two records share a file.
- An existing project keeps its current paths by changing only the configuration.
- The projection in issues depends on the skill publishing it; the server does not know whether
  it was published.
