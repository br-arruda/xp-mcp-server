# ADR-009 — The grammar of the command line

**Date:** 2026-12-15
**Status:** Accepted

## Context
The command line grew one command at a time: `backlog`, `show`, `create <type>`, `edit`, `move`,
`status`, `close`, `delete`, `recover`. It mostly put the verb first, without a stated rule:
`create` named a type, `close` assumed an iteration, and nothing listed what is done or closed,
so a person could not find the label of a record to act on it. Texts and settings are about to
become commands too, and a second way of closing (a project) is planned.

## Decision
- A command is `xp <verb> [type] [flags] <label>`: the verb first, then the type of record.
- The type is required where the label alone does not say what is meant: in `list` and `create`,
  and for an iteration or a project in any verb (`xp show iteration 3`, `xp close iteration 3`).
- For a story or a spike the type may be left out, because one label names one story or spike
  in the whole project: `xp show 12`, `xp edit 12`, `xp status 12 done`. Given, it is checked
  against the record.
- The type may also come after the flags, right before the label (`xp show --output yaml story
  12`): flags come before what is not a flag, and a person adds the type where the label is.
- `list` takes the plural: `projects`, `iterations`, `items`, `stories`, `spikes`.
- New kinds of record enter as types, not as verbs: the text of an item and the settings of a
  project are read with `show` and changed with `edit`.
- `xp backlog` stays as a named view, the open work in order; it is not a type.
- The verbs match the tools of the MCP server, which already put the verb first
  (`create_story`, `read_item`, `close_iteration`).

## Alternatives considered
- The type always required, as in `kubectl` — rejected because the person would type `story`
  in every command for a label that already names one record.
- The record first and its verbs after, as in `docker` — rejected: it pays when each kind of
  record has verbs of its own, and here the same few verbs serve almost every kind; the help
  would repeat them under each record, and the command line would stop mirroring the tools.

## Consequences
- `xp close <label>` becomes `xp close iteration <label>`; the listing of deleted items moves
  from `xp backlog` to `xp list`.
- A label equal to a type word is still reachable, because the number of arguments tells the
  two forms apart.
- A verb that serves only one kind (`move`, `status`, `recover`) still reads as the others.
