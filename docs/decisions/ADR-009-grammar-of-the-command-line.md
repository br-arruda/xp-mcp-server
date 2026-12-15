# ADR-009 — The grammar of the command line

**Date:** 2026-12-15
**Status:** Accepted — revised in place on 2026-12-15: the type after the flags, and `settings` as a
type that takes no label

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
- In the verbs that take a label (`show`, `edit`, `move`, `status`, `close`, `delete`,
  `recover`) the type may also come after the flags, right before the label (`xp show --output
  yaml story 12`): flags come before what is not a flag, and a person adds the type where the
  label is. `create` and `list`, where the type is required, take it right after the verb.
- `list` takes the plural: `projects`, `iterations`, `items`, `stories`, `spikes`.
- New kinds of record enter as types, not as verbs: the text of an item and the settings of a
  project are read with `show` and changed with `edit`. `text` goes before the type and the
  label of the record it belongs to (`xp show text 12`, `xp edit text iteration 3`).
- `settings` is a type that takes no label, since a project has one set of them: alone where
  the label would be, it means the settings, in `show` and in `edit` alike. A story or a spike
  labelled `settings` is reached only with its type (`xp show story settings`). It is the one
  word for which the number of arguments does not tell a type from a label.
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
  two forms apart; `settings` is the exception above.
- A verb that serves only one kind (`move`, `status`, `recover`) still reads as the others.
