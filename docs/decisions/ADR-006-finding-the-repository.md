# ADR-006 — Finding the repository, and staying out of its files

**Date:** 2026-12-13
**Status:** Accepted — extends ADR-002 and ADR-003. Revised in place on 2026-12-16: the file of the host
says where the records are, and `XDG_CONFIG_HOME` is followed to find that file. Revised in place on 2026-12-17: git is asked about the commits that an item names.
Revised in place on 2026-12-21: the folder of the user on Windows, and the project of a checkout as Claude Code keeps it
there

## Context
ADR-002 says the server identifies its target from the git `origin`, which assumes the server
knows where the checkout is. Two spikes checked how Claude Code and Codex start a server over
standard input and output. The server process is born in the
working directory of the session, which may be a subdirectory or a linked worktree. Neither
assistant restarts the server when the session later enters a worktree or changes directory, so
the server keeps seeing the checkout it was born in. Every linked worktree reports the same
`origin`.

## Decision
- The server identifies the repository once, at start, or else at the first call where it can: it reads
  the process working directory,
  resolves the top level with `git rev-parse --show-toplevel` and reads `origin`. It does not use
  the protocol roots or the `CLAUDE_PROJECT_DIR` variable.
- The records are in `~/.local/share/xp/<organization>/<repository>/`, unless the file of the host says another
  folder (ADR-002). `~` is the folder of the user: `HOME`, and on Windows, where cmd and PowerShell set none,
  `USERPROFILE` when `HOME` is not set, as for Go, git and the assistants. One function answers it for all of xp: the
  configuration, the records, the skill and the agents, and what is read of the assistants. `XDG_DATA_HOME` is not
  consulted. `XDG_CONFIG_HOME` is, to find that file, as a person who sets it expects.
- What xp reads of an assistant about the checkout is found by its path, through links and with a slash at the end:
  Claude Code keeps a project on Windows by its path with forward slashes and its drive, and there a path is the same
  in any case of its letters (ADR-002).
- Outside a git repository, or without an `origin`, the server refuses with an error that says
  what is missing and creates nothing. An `origin` that cannot name the repository is refused without
  showing its address, which may have a credential.
- xp asks the git of the repository whether what looks like a commit, in the decisions or the result of an item, is
  one (ADR-004). It brings nothing by the network for that.
- The server never reads or writes files of the repository. For destinations inside the
  repository it returns paths relative to the repository root, and the assistant resolves them
  in the checkout it is in.
- The program is a single binary named `xp`, with subcommands: one starts the MCP server and the
  others are the command line.

## Alternatives considered
- Every tool receives the path of the checkout — rejected because it costs one argument on every
  call, which the assistant can get wrong; it stays as the fallback if the relative paths fail.
- The protocol roots — rejected because they are deprecated since protocol version 2026-07-28,
  Codex answers an empty list, and the SDK blocks when the client stays silent.
- The `CLAUDE_PROJECT_DIR` variable — rejected because only Claude Code sets it.
- Honouring `XDG_DATA_HOME` — rejected because Codex forwards only seven environment variables to
  the server, none of them `XDG_*`, so the records of one project would be in two places depending on
  the assistant. The file of the host has the same risk for who sets `XDG_CONFIG_HOME`; the
  `README.md` warns of it.
- A manual mapping from folder to repository for checkouts without an `origin` — postponed until
  a real project needs it.
- Documenting that the session must restart the server when it changes worktree — rejected
  because relative paths make the restart unnecessary.
- The binary named after the repository — rejected as too long for daily use on the command
  line.

## Consequences
- Whichever worktree the session is in, the repository and the folder of its records are
  the same.
- A repository just created, still without a remote, cannot use the server until it has an
  `origin`.
- The owner accepted the relative paths as a strategy to try, on the condition that it is tested
  broadly: sessions in Claude Code native worktrees, in Codex worktrees and in plain git
  worktrees, including a layout with one worktree per project in a folder next to the
  repository.
- Not checked by the spikes: Codex changing directory or worktree inside an interactive session,
  an interactive Claude Code reconnect, a server registered through a configuration file, and
  macOS.
