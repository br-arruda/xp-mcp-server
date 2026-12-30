# What the command line asks and prints

Supports [ADR-003](../decisions/ADR-003-single-local-program-in-go.md), [ADR-009](../decisions/ADR-009-grammar-of-the-command-line.md).

## The questions of create

`create story`, `spike` and `bug` ask for the fields of an item in a form, at a terminal only ([ADR-009](../decisions/ADR-009-grammar-of-the-command-line.md)).

- A form has no rule of its own: each answer is checked as the creation would, and the item is shown as it would be written.
- Giving up asks first when the person wrote something, and a second Ctrl+C gives up at once. It exits with 130, as a program stopped with Ctrl+C, so that a script tells it from a refusal.
- The tags and the dependencies are chosen in a field of our own. The one of `huh` needs a key before the search, chooses nothing during it, hides what was chosen and is not found, and cannot offer a new tag. In ours every letter goes to the search, so only Enter, Tab, Esc, the arrows and, with nothing typed, the space do something else. Enter and Tab never go on with something typed, so that no text is lost in silence, and giving up asks first. The field keeps its height, which `huh` measures once: when what was chosen takes too much room, only the last ones are named, so that the option that Enter chooses is always seen.
- The tags are suggested from every item but the deleted ones, in alphabetical order, whatever the accents, also while what is typed narrows them; one typed in full keeps its place, and is the one that Enter chooses. In the dependencies, what is typed in full comes before what only has it inside, so that 2 is not taken for 12. Accents count for nothing in the search, but a tag that differs only in them is a new one.
- All the questions are one program at the terminal, because a second one could lose a key to the first. A refusal at the creation goes back to them, with the answers filled in.

## The sections that only chooses

`--only` chooses sections of the record that `show` prints. Several names go in one value, with commas, as in `--sort`. A name is the heading in the file or the one that the settings give to the section (`acceptance_criteria`, also with a hyphen), in any case; one that is of no section is refused with the ones there are. With `--output json` or `yaml`, a section with no field of its own is in `other_sections`, and `--only` keeps the type, the number, the title and the version.

The lists of items take `--only` with the same names.

- In place of the table there is each item, its title as a heading, with the sections asked for. The order is the one in which they were done, the oldest first, then what is open, then what was discarded; these two say their state.
- A done item that lacks a section says so and is no refusal, unlike in `show`, because few lists have it in all. Refused is a name that no item chosen has and that is none of the settings.
- With `--output json` or `yaml`, each item has the fields of the list and the sections as `show` has them, with `missing_sections`, and `is_unreadable` when its file cannot be read.
- `read_iteration` answers the same with `item_sections`, and then no tracks or proposals. The name is another because `--only` in `xp show iteration` is of the text of the iteration itself.

## Markdown at a terminal

What a command that reads prints as text is markdown, with style at a terminal ([ADR-009](../decisions/ADR-009-grammar-of-the-command-line.md)).

- The text of a record goes as it is in the file. A title, or another text of one line, is escaped when it has a mark that markdown would take; its code and its addresses stay.
- On Windows a terminal is a console that obeys the sequences of a style. xp turns that on in the console that has it off, as the one before Windows Terminal, and leaves it on. A `TERM` of `dumb` is of no style on any system. `colorprofile` takes the number of colors there from the version of Windows.
- In a table of items only the title shrinks, and the line of a search with it, each to 24 columns. With less room come the short headers, then no lines between the columns, and then each row as `COLUMN: value`, so that no column is cut.
- What is seen is what a reader of markdown shows: escapes and entities are resolved in a text, and not inside a code.
- The places of the criteria in `list criteria` are written out and not a numbered list, because markdown counts the items by itself.

## The colors of a code

A code has the colors of its language only when the background is known: by `XP_STYLE`, then by `COLORFGBG`, then by the answer of the terminal. It is asked only when the text has a code, when the input and the output are both the terminal, and never under the form of `create`, which reads the terminal itself; never in a pipe or by `xp mcp`. `lipgloss` asks for it together with the attributes of the device, which every terminal answers, and reads until that answer, so that nothing of it is left on the screen or in the input; one that answers nothing at all is waited for 2 s on the input and 2 s on the output. With no answer for the background the code has no colors. A console of Windows is not asked, and its background is taken for dark unless `XP_STYLE` or `COLORFGBG` says another: the one before Windows Terminal does not answer for its background, one that answers nothing is waited for, and nearly all of them are dark. An `XP_STYLE` of another value is refused with the three. The styles are `modus-vivendi` and `modus-operandi`, the ones of chroma with the most contrast on a dark and on a light background, without their own background. Measured at a pseudo-terminal, `xp show` of an item with a code: 27 ms when the terminal answered at once, 276 ms when it answered after 250 ms, 24 ms when it answered only the attributes, as tmux with no client, and 4 s when it answered nothing.

## The order that sort gives

`--sort` names the columns to sort by, the first one first; what is equal in all of them goes by number.

- `xp backlog --sort` is one table of all the open iterations and of the backlog, with a column for the iteration, because what the person asks for, such as the priority, is not of one iteration. The points and what is done, which are of each iteration, are only in the backlog that is not sorted.
- JSON and YAML have the backlog by iteration and by state, which a program relies on, so `--sort` sorts only inside each state, and what is in no iteration, in `unplanned`, by itself.
- The lists of items take the same columns, `created` too, which their table does not show. They are one list in every format, so each has the same order, also with `--only`.
- With `-A` the items of every project of the repository are sorted together, and `project` is one more column to sort by. Without it `--sort project` is refused, for every item is of one project. JSON and YAML have in `projects` what each project answers alone, so there the sort is inside each.

## The tables in CSV and TSV

`backlog`, `search` and the lists of projects, iterations and items are also answered with `--output csv` or `tsv` ([ADR-009](../decisions/ADR-009-grammar-of-the-command-line.md)).

- The columns have the names of the JSON and are always the same, also when empty. Only `-A` changes them: `project` comes first. `backlog` is one table, with `iteration` a column and the group of the JSON in `state`, `unknown_status` too, whose `status` is empty; it fills in the type, the priority and the status that the JSON leaves out. With `--sort` it is sorted across the iterations, as the table for a person is, and without it stays by iteration. `next`, the validations that wait and the iterations with no open item have no row.
- The numbers of `needs` have a space between them, which needs no quotes in either; with a comma a spreadsheet may read a decimal number.
- What is to correct goes to the error output, for it has no place in a table, and the exit status stays 0, as in the list.

## What the libraries cost

`glamour` adds 13 ms to the start of every command, `xp mcp` too, on the machine where it was measured ([ADR-003](../decisions/ADR-003-single-local-program-in-go.md)): from 5 to 18 ms for `xp --version`, and from 26 to 38 ms for `xp mcp` until its first answer. Of these, 11 ms are of `chroma`, which colors code and reads all its languages and styles as the program starts, whether they are used or not; no version of it up to 2.27.0 does otherwise. `go-runewidth`, which cost more than that in other versions, builds its table only when it is needed since the one that the forms already brought, and so is not pinned.

The forms of `huh` do not work with a screen reader, and its accessible mode was tried and not used: it does not show what is filled in, refuses Enter on it, opens no editor and fails with Ctrl+D. With a screen reader an item is created with the flags.
