# ADR-002 — Storage configuration per project

**Date:** 2026-12-13
**Status:** Accepted — revised in place on 2026-12-14: until the server answers where each artifact
lives, the skill carries the default paths

## Context
Projects differ in where each artifact may live: some repositories accept folders for decisions
and spikes, some accept no methodology file at all, and some mirror the backlog in GitHub issues.
Today this configuration is a section in the agent instructions, inside the repository itself,
which already requires writing to it.

## Decision
- Each project has a storage configuration kept in the project database and served by the
  server. The skills ask the server where each artifact lives. Until a tool answers that, the
  skill carries the default paths itself and follows the project's instructions when they set
  another one.
- The server identifies the project from the git `origin`.
- Each kind of file (project document, decisions, contracts, spikes, item texts) has its own
  destination: a folder in the repository or a local folder outside it.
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
- Whoever wants the history versioned points the item texts at the repository.
- An existing project keeps its current paths by changing only the configuration.
- The projection in issues depends on the skill publishing it; the server does not know whether
  it was published.
