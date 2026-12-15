# ADR-009 — The grammar of the command line

**Date:** 2026-12-15
**Status:** Accepted — revised in place on 2026-12-15: the type after the flags; the words of
the command line reserved, so that no label can be one; the flags of the program itself and the
verb that installs the skill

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
- `settings` is a type that takes no label, since a project has one set of them.
- The words of the command line are reserved: no project, iteration, story or spike can be
  created with a label equal to one of them, through a tool or through the command line. They
  are the verbs, the type words in the singular and in the plural, the status values and the
  names of the artifacts of the settings; the refusal lists them. The comparison is exact, so
  `Story` or `settings-2` is an ordinary label. So a type word is always a type, nothing tells
  a type from a label by counting arguments, and a reserved word where a label is expected,
  with no type right before it, is a wrong use. Decided by the owner on 2026-12-15, after a
  review found `settings` meaning the settings in one verb and a story of that label in another.
- `xp backlog` stays as a named view, the open work in order; it is not a type.
- The program has flags of its own, read only as its first word: `--help` and `--version`.
  They are not verbs and reserve no word.
- `xp install skill` follows the grammar with a type that takes no label, as `settings` does.
  It is the one command that needs no project and no repository (ADR-010).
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
- A record that an earlier build labelled with a reserved word is not migrated: the tools still
  read and change it by its label, and the command line takes it as a label only right after
  its type, where the next word is the label whatever it is (`xp show story story`), or as the
  value of a flag that names a record (`--iteration`, `--before`, `--project`).
- A verb, a type, a status or an artifact added later takes a word away from the labels; a test
  fails when the command line gains a word that is not reserved.
- A verb that serves only one kind (`move`, `status`, `recover`) still reads as the others.
