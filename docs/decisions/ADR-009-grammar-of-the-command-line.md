# ADR-009 — The grammar of the command line

**Date:** 2026-12-15

**Status:** Accepted — extends ADR-003, by which one program serves the assistants and the user at a terminal. Last revised on 2026-12-30 ([revisions](#revisions)).

## Context

The command line of xp gives a person, at a terminal, the records that an AI assistant reaches through the tools of the server of xp: projects, iterations, stories, spikes and bugs. It grew one command at a time, as `backlog`, `show`, `create`, `move` or `close`. Most of them put the verb first, but by no stated rule: `create` named the type of the record, `close` assumed an iteration, and nothing listed what was already closed, so a person could not find the name of a record to act on it. Each new command was one more thing to learn.

The question is: **how does a command say what to do, and on what?**

## Alternatives considered

**The record first, and then its verbs,** as in `docker container ls`. The help of each kind of record shows all that can be done with it. Rejected: it pays when each kind has verbs of its own, and here the same few verbs serve almost every kind. The help would repeat them under each one, and the command line would stop mirroring the tools of the server, which start with the verb (`create_story`, `read_item`).

**The verb first, and always the type,** as in `kubectl get pod`. It is the most regular form, and no command is an exception. Rejected: a number already names one story, spike or bug in the whole project, so the user would type `story` in every command to say what xp knows.

**The verb first, and the type only when the number is not enough.** **Chosen,** because it keeps one rule for all the commands and asks for no word that says nothing.

## Decision

A command is `xp <verb> [type] [flags] <number>`, with no number where there is none to give, and with the new status after it in `status`. It reads as a sentence: `xp show 12`, `xp status 12 done`, `xp create story`, `xp close iteration 3`.

**The type is said when the number alone would not tell.** That is when there is no number, as in `create story`, `list items` and `show settings`, and for an iteration, whose numbers are apart: there can be an iteration 3 and a story 3. For the other records it may be left out, and when it is given it is checked.

**What is new enters as a type or a flag, and seldom as a verb.** The settings of a project are read with `show settings` and changed with `edit settings`; a bug is one more type of `create`, and flags of `edit` mark an acceptance criterion as met, or an item as blocked by something outside the records. So a project is to be renamed by `xp edit project --label <new>` (ADR-007), decided and, on 2026-12-30, not built. So the user learns a few verbs once. The exceptions act on no single record: `backlog` prints what is open, `search` finds items by their words, `use` keeps the project of a folder, says which one it is or, with `--clear`, forgets it (ADR-007), `sync` exchanges the records with the other machines, `check` says what there is to correct in the records or, as `check decisions`, in the form of the decisions of the project, and `setup` prepares the machine.

**What says where a command looks is a flag, and the same in every command that takes it.** `-p` (`--project`) names the project, and `-A` shows all of them, so the two do not go together, and what writes refuses `-A` (ADR-007). `-o` (`--organization`) names the organization whose records are looked at (ADR-002). It is a flag of its own, and not a part of the label as in `-p acme/shop`. In the backlog, `-r` (`--related`) adds what other projects have about its items, and `--repository` keeps what touches one repository of code (ADR-022); these two and `-o` are decided and, on 2026-12-30, not built. The ones that are typed most have a short form. A verb `related` was not made, since it would print the backlog once more.

**Nothing that the user wrote is lost in silence.** A flag of one value given twice, a type that is not the one of the number, or a flag that the command does not take is refused, with the reason. A command that lacks something is refused too, instead of waiting for an answer that a script or an assistant would not give. xp asks only a person at a terminal, and in few cases. `create story` with nothing after it opens a form. And since xp runs the `git` of the machine, by the path that the user confirmed, a command that writes asks which one to use when that one is gone, or when the `PATH` now finds another (ADR-014).

**What a command reads is printed as markdown,** which is what the records are made of. It has style at a terminal, and in a pipe it is the plain text. A program asks for JSON or YAML, and for CSV or TSV where the answer is a table ([design](../design/command-line.md)).

## Consequences

- The words of the command line, such as `show`, `use`, `story` or `settings`, cannot be the label of a project, so that each always means the same in a command. Each verb or type that is added takes one more word away.
- A verb that serves a single kind of record, such as `close`, which closes only an iteration, still has the form of the others: it is `xp close iteration 3`, and without the type it is refused.
- A person who comes from a tool that puts the record first has to turn the order around.
- What `xp show` prints at once, the fields of an item and its whole text, the server answers in two tools, because an assistant pays, in tokens, for what it reads.

## Revisions

- **2026-12-16:** records are named by their number; before, by a label that the user chose.
- **2026-12-17:** `show` prints a record whole, and `show text`, so alike that a person had to guess between the two, is gone; what is read is markdown.
- **2026-12-23:** the text is led by the question that it answers; what each command takes is in its help, and how the text is shown in `docs/design/`.
- **2026-12-25:** `search`, which finds the items by their words, is one more verb that acts on no single record.
- **2026-12-29:** `use` is one more of these verbs; the flags that say in which projects a command looks.
- **2026-12-30:** `-o` names the organization, and `edit project --label` renames a project.
