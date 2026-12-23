# ADR-009 — The grammar of the command line

**Date:** 2026-12-15
**Status:** Accepted — revised in place on 2026-12-15: the type after the flags; the words of
the command line reserved, so that no label can be one; the flags of the program itself and the
verb that installs the skill. Revised in place on 2026-12-16: items and iterations are named by their
number, and only a project has a label; the verbs `sync` and `check`; a flag given more
than once.
Revised in place on 2026-12-17: the verb `setup`; `show` prints a record whole, and `show text` is gone;
the lists take `--only` too, and are narrowed by days; `edit` marks the acceptance criteria by their places; `list criteria`,
which alone among the lists takes a number; the type `bug`; `edit --blocked`; the questions of `create`;
what is read is markdown, with style at a terminal; the lists in CSV and TSV

## Context
The command line grew one command at a time: `backlog`, `show`, `create <type>`, `edit`, `move`,
`status`, `close`, `delete`, `recover`. It mostly put the verb first, without a stated rule:
`create` named a type, `close` assumed an iteration, and nothing listed what is done or closed,
so a person could not find the name of a record to act on it.

## Decision
- A command is `xp <verb> [type] [flags] <number>`: the verb first, then the type of record.
- The type is required where the number alone does not say what is meant: in `list` and `create`,
  and for an iteration in any verb (`xp show iteration 3`, `xp close iteration 3`).
- For a story, a spike or a bug the type may be left out, because one number names one of them
  in the whole project: `xp show 12`, `xp edit 12`, `xp status 12 done`. Given, it is checked
  against the record. The number may be written as the file is named, `S012`, `K012`, `B012` or `it03`, and then
  the letter is checked too.
- In the verbs that take a number (`show`, `edit`, `move`, `status`, `close`, `delete`,
  `recover`) the type may also come after the flags, right before the number (`xp show --output
  yaml story 12`): flags come before what is not a flag, and a person adds the type where the
  number is. `create` and `list`, where the type is required, take it right after the verb.
- A bug has no verb and no flag of its own but `--evidence`, in `create bug` and `edit`. Its root cause is in the text of
  `--findings`, under its heading, which `edit` takes while the bug is open and `status` at `done`.
- `create` takes no number, since xp gives it, but the title; `create project` takes the label.
- `create story`, `spike` and `bug` with nothing after them ask for each field, at a terminal only. With something given they
  ask only with `--interactive`, and fill it in, so that a command that lacks something is refused and never waits; at a terminal the refusal
  names the flag. Where there is no terminal nothing is asked, also with the flag.
  - A form has no rule of its own: each answer is checked as the creation would, and the item is shown as it would be written.
  - Giving up asks first when the person wrote something, and a second Ctrl+C gives up at once. It exits with 130, as a program stopped with Ctrl+C, so that a script tells it from a refusal.
  - All the questions are one program at the terminal, because a second one could lose a key to the first. A refusal at the
    creation goes back to them, with the answers filled in.
- `list` takes the plural: `projects`, `iterations`, `items`, `stories`, `spikes`, `bugs`, `criteria`.
- `xp list criteria` takes `--iteration`, `--status` of the item and `--client`, and may end with the number of one story or bug,
  as the other verbs do: `xp list criteria --client 12`. It is a list, and no flag of `show`, because with no number it
  goes through all the open items; the other lists take no number, since their filters already choose the items.
- New kinds of record enter as types, not as verbs: the settings of a project are read with `show` and
  changed with `edit`. `text` is a type only of `edit`, and goes before the type and the number of the record
  it belongs to (`xp edit text iteration 3`).
- There is one way of showing a record: `xp show 12` and `xp show iteration 3` print what it is and its state,
  and then all its text, in the order and with the headings of the file. `--only` chooses sections, and the title
  stays: `xp show --only decisions,result 12`. Several names go in one value, with commas, as in `--sort`. A name is
  the heading in the file or the one that the settings give to the section (`acceptance_criteria`, also with a
  hyphen), in any case; one that is of no section is refused with the ones there are. With `--output json` or `yaml`, a
  section with no field of its own is in `other_sections`, and `--only` keeps the type, the number, the title and
  the version.
- `xp list items`, `stories`, `spikes` and `bugs` take `--only` with the same names, and it is the view of what came out:
  `xp list items --only decisions,result --iteration 9`, `xp list spikes --only findings`. It is a flag of the lists, and no
  verb, because their filters choose the items.
  - In place of the table there is each item, its title as a heading, with the sections asked for. The order is the one
    in which they were done, the oldest first, then what is open, then what was discarded; these two say their state.
  - A done item that lacks a section says so and is no refusal, unlike in `show`, because few lists have it in all. Refused is
    a name that no item chosen has and that is none of the settings.
  - With `--output json` or `yaml`, each item has the fields of the list and the sections as `show` has them, with
    `missing_sections`, and `is_unreadable` when its file cannot be read.
  - `read_iteration` answers the same with `item_sections`, and then no tracks or proposals. The name is another because
    `--only` in `xp show iteration` is of the text of the iteration itself.
- The lists of iterations and of items take `--created-since`, `--created-until`, `--closed-since` and `--closed-until`, with a day as
  `2026-12-17`, of this host and included. Closed is what is done or discarded, as the field `closed_at` says; with
  `--status done` only the first. `--deleted` takes no filter.
- The acceptance criteria are marked with `edit`, and no verb of their own: `xp edit --met 1,3 12` and `xp edit --not-met 2 12`,
  with their places in the section, from 1, and `--validated-on 2026-12-17` for the ones of `--met` that only the client
  validates (ADR-004). `status` does not mark: a mark in the same command as `done` would be one given to get past the refusal.
  `change_item` has the same names.
- An item is blocked with `edit`, and no verb of its own: `xp edit --blocked "The service is down" 12`, and `--blocked ""` takes the
  block away, as an empty value does with the other fields. `--status blocked` narrows the lists to it, though it is no status
  (ADR-004), and so `status` does not take it.
- `xp edit iteration 3` and `xp edit project` open a folder with all its records. `project` takes no number and no
  label there: as in every command, `--project` names it when there is more than one.
- `settings` is a type that takes no number, since a project has one set of them.
- The words of the command line are reserved: no project can be created with a label equal to one of
  them, through a tool or through the command line. They are the verbs, the type words in the singular
  and in the plural, the status values and the names in the settings; the refusal lists them. The
  comparison is exact, so `Story` or `settings-2` is an ordinary label. So a type word is always a
  type, and a reserved word where a number is expected is a wrong use.
- `xp backlog` stays as a named view, the open work in the order in which it is to be done; it is not a
  type.
- `xp sync` is a verb with no type: it acts on all the records of the repository (ADR-011). It exits with
  1 while something waits to be sent or a merge is open.
- `xp check` is a verb with no type: it reads the records of one project, open and closed, lists all that is to
  correct by hand, and writes nothing. It exits with 1 when there is something, so that a script can tell.
  Apart from that, it says what to think about in the priorities and the dependencies of what is open
  (ADR-004), which alone exits with 0.
- `xp setup` is a verb with no type: it installs the skill and its agents, which are of the host, and acts on one
  repository of records, the one of the project that `--project` names, or of the only one. `--only skill` or
  `--only hooks` chooses one part, and a flag of the part left out is refused. Outside a repository of code it installs the
  skill and says how to have the records. It exits with 0 when only the hooks wait for an answer or for `pre-commit`.
- The program has flags of its own, read only as its first word: `--help` and `--version`.
  They are not verbs and reserve no word.
- `xp install skill` followed the grammar with a type that takes no number, as `settings` does. It goes away in
  0.10.0, and until then it warns that `xp setup --only skill` takes its place, which needs no project and no
  repository (ADR-010), as `xp edit settings --program`, which is of the host (ADR-003).
- A flag is given only once, and given again it is refused, so that nothing the person wrote is lost in silence.
  `--program` may be repeated, and so may `--acceptance-criteria` and `--uncertainties`, which hold one
  markdown text: given more than once, each is an item of a list, in the order given.
- What a command has to say besides its answer, as what waits to be sent or a number that changed, goes to
  the error output, and into the record with `--output json` or `--output yaml`.
- What a command that reads prints as text is markdown, with headings, tables and lists: `backlog`, `show`, `list`, `check`, and the item
  or the settings that `edit` shows after a change. The sentences of a write, the refusals, the help and what opens in the editor are not.
  - In a pipe, in a file, with `NO_COLOR` or in a terminal with no colors it is the markdown itself, with its tables aligned. The text of a
    record goes as it is in the file. A title, or another text of one line, is escaped when it has a mark that markdown would take;
    its code and its addresses stay.
  - A terminal is a device of characters, other than the null one, whose `TERM` is set and is not `dumb`. On Windows it is a console
    that obeys the sequences of a style, whatever `TERM` says: a console, in `cmd`, in PowerShell or in Windows Terminal, sets none,
    and one that a shell or the person set says nothing of a console that prints the sequences as text. xp turns that on in the console
    that has it off, as the one before Windows Terminal, and leaves it on. A `TERM` of `dumb` is of no style on any system.
    `colorprofile` takes the number of colors there from the version of Windows.
  - At a terminal it has style, at the width of the window. In a table of items only the title shrinks, to 24 columns. With less room come
    the short headers, then no lines between the columns, and then each row as `COLUMN: value`, so that no column is cut.
  - The colors are read on a light and on a dark background; those of the tables are the ones that the person gave to the terminal.
  - A code has the colors of its language, by `chroma`, only when the background is known: `XP_STYLE` (`dark`, `light` or `none`),
    then the last field of `COLORFGBG`, then the answer of the terminal. It is asked only when the text has a code, when the input and
    the output are both the terminal, and never under the form of `create`, which reads the terminal itself; never in a pipe or by
    `xp mcp`. `lipgloss` asks for it together with the attributes of the device, which every terminal answers, and reads until that
    answer, so that nothing of it is left on the screen or in the input; one that answers nothing at all is waited for 2 s on the input
    and 2 s on the output. With no answer for the background the code has no colors. An `XP_STYLE` of another value is refused with the
    three. The styles are `modus-vivendi` and `modus-operandi`, the ones of chroma with the most contrast on a dark and on a light
    background, without their own background. Measured at a pseudo-terminal, `xp show` of an item with a code: 27 ms when the terminal
    answered at once, 276 ms when it answered after 250 ms, 24 ms when it answered only the attributes, as tmux with no client, and
    4 s when it answered nothing. A console of Windows is not asked, and has the dark
    background unless `XP_STYLE` or `COLORFGBG` says another: the one before Windows Terminal does not answer for its background, the
    wait for one that answers nothing is of seconds, and nearly all of them are dark.
  - An address, a path and the lines of a code are not broken. What is wider than the window goes on in the next row by the terminal
    itself, which copies it whole; one of `http`, `https` or `mailto` can also be clicked where the terminal knows how.
  - What is seen is what a reader of markdown shows: escapes and entities are resolved in a text, and not inside a code.
  - What a terminal would obey in a text is shown, as `␛` or `<U+202E>`, and not passed on, in the markdown too; at a terminal also what an entity
    such as `&#27;` would become. The data of `--output` is shown so only at a terminal; in a pipe or a file its bytes stay as they are.
  - The places of the criteria in `list criteria` are written out and not a numbered list, because markdown counts the items by itself.
- What is a table is also answered with `--output csv` or `tsv`: `backlog` and the lists of projects, iterations and items, with `--deleted`
  too. Anything else refuses the two with the reason, `--only` included, and the help of each command has only the formats it takes.
  - The columns have the names of the JSON and are always the same, also when empty. `backlog` is one table, with `iteration` a column and
    the group of the JSON in `state`, `unknown_status` too, whose `status` is empty; it fills in the type, the priority and the status that
    the JSON leaves out. Its items stay by iteration, and `--sort` sorts inside each, as in the other formats. `next`, the validations
    that wait and the iterations with no open item have no row.
  - CSV is the one of RFC 4180, in UTF-8 with no mark at the start, but a line ends in a line feed alone: the end of line that the RFC
    asks for would leave a carriage return in the last cell for `cut` and `read`, and Go would write it inside the texts too.
  - TSV has the same quotes, the form that Python and the spreadsheets read. `cut` and `awk` know neither quotes nor escapes, and read right
    every cell with no tab, quote or end of line, and with no space at its start, which Go quotes too.
  - The numbers of `needs` have a space between them, which needs no quotes in either; with a comma a spreadsheet may read a decimal number.
  - A text goes as it is, also its control characters and what a spreadsheet takes for a formula; only a terminal gets the control characters shown.
  - What is to correct goes to the error output, for it has no place in a table, and the exit status stays 0, as in the list.
- The verbs match the tools of the MCP server, which already put the verb first
  (`create_story`, `read_item`, `close_iteration`, `sync_records`).
- The server keeps `read_text` beside `read_item` and `read_iteration`, which the command line has as one `show`,
  because an assistant pays for what it reads. Measured on 2026-12-17 at four characters a token: of a story with
  long notes, `read_item` answers 422 tokens and `read_text` 1308; of a small one, 88 and 75. Most work needs only
  the first. `read_text` alone has the text byte by byte with the version that `change_text` takes. `read_iteration`
  answers 119 with the items, and the text of the same iteration, 237, is read only to review or to close it.

## Alternatives considered
- The type always required, as in `kubectl` — rejected because the person would type `story`
  in every command for a number that already names one record.
- The record first and its verbs after, as in `docker` — rejected: it pays when each kind of
  record has verbs of its own, and here the same few verbs serve almost every kind; the help
  would repeat them under each record, and the command line would stop mirroring the tools.
- Labels chosen by the person for items and iterations, as in 0.1.0 — replaced by the numbers of ADR-004,
  which are also the names of the files.

- `xp show text`, which printed the text alone and exactly as it is — removed: two commands so alike made the
  person guess which one had what. It is no value of `--only` either, because a section may be called `Text`, and
  because `xp edit text` already opens the exact text and writes it back, and `show` prints the path of the file.

- Asking the terminal for its background for every output — rejected: the colors that serve both cost nothing; only the colors of a
  code need it, which the owner wanted.
- Hiding the address behind the text of a link — rejected: where a terminal has no links it would be lost.

- Escapes in TSV, as `\t` and `\n` — rejected: no common program takes them back, and a text that starts with a quote would lose it in
  Python and in a spreadsheet. The form registered at IANA has no escape, and only forbids the tab in a text.
- A mark before a formula, as `'=1+1` — rejected: it changes the text for every program that is no spreadsheet, and nobody can tell
  it from one that was written.

## Consequences
- The listing of deleted items is in `xp list`, not in `xp backlog`.
- A verb, a type, a status or an artifact added later takes a word away from the labels of projects; a
  test fails when the command line gains a word that is not reserved. A project created before keeps
  its label, and is named with `--project`.
- A verb that serves only one kind (`move`, `status`, `recover`) still reads as the others.
