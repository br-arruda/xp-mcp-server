# Editing the records in an editor

Supports [ADR-002](../decisions/ADR-002-storage-configuration.md), [ADR-014](../decisions/ADR-014-the-programs-that-xp-calls.md), [ADR-008](../decisions/ADR-008-writing-the-records.md).

## Which editor

The person names the editor in the table `[editor]` of the file of the host, or else in `VISUAL`, or else in `EDITOR` ([ADR-014](../decisions/ADR-014-the-programs-that-xp-calls.md)). The value of the variable is the program when its whole value is one, and otherwise words that xp splits at the spaces outside quotes; nothing else in it is read.

## How the editor is started

xp starts the editor itself, with `exec.Command` and no shell, on every system, with the path of the file after the arguments. On Windows a `.cmd` or a `.bat` can be started only by `cmd.exe`: xp writes the line, `cmd.exe /d /v:off /s /c ""<program>" "<arg>" "%XP_EDITED_FILE%""`, given as it is through `SysProcAttr.CmdLine`, with the path of the file in that variable, and refuses an argument with a `%`, a `"` or a line break, or that ends in `\`, and a program whose path has a `%`. `cmd.exe` is the one of `SystemRoot`.

## The step that xp setup prints

The step that `xp setup` prints to open a file of settings names the editor. On Windows the line is for PowerShell, Windows PowerShell 5.1 and PowerShell 7, and starts with its operator of calls, `&`, when the program is quoted.

## An item

`xp edit` opens the file of the item as it is, and what is saved is checked by the reader of the records, with no rules of its own. An item is edited whole. It is refused when it changes a field that xp writes, with the command that does it, when it changes more than the prose of a done or discarded item, and when the file is not the one that was opened any more.

The fields in YAML, with the sections among them, and the prose apart, were replaced by this: the person saw the item in two pieces, in a form that is not the one of the file.

## A folder

`xp edit project` opens a copy of the folder of the project, with the names of the records and without what is deleted, and `xp edit iteration` one with the same places and only the file of the iteration and its items. What was saved is written in one commit, or nothing is; a refusal says what is wrong in each file. A new markdown file with fields is a new story in `stories/` and a new bug in `bugs/`, and a new folder with such a `README.md` in `spikes/` is a new spike; anywhere else it is refused. The number of its name is kept when no file of the project has it or almost has it. The iteration is what the field `iteration` says, so another number there moves the item, and no field takes it to the backlog; a new item with no such field is of the iteration that was opened, and of the backlog when the project was. Of a file that is gone or renamed the person is asked whether the item is deleted or the file comes back; where there is no terminal that is refused. Iterations are not created, closed or deleted there, nor the settings changed, which have commands of their own. What the person changed has to be there as it was opened. The spike that receives code, and the iteration that receives an item, only have to be the same record, by its `created_at`, and not deleted, because their numbers may be of others after a sync. Another process may change everything else meanwhile.

## Drafts

What `xp edit` opens in the editor is a file or a folder in `.drafts/`, at the root of the repository of the records, which git ignores. It is removed when it is written. Refused for what is in it, it opens again in the terminal with the reason above the text, in lines that start with `# xp: ` and are taken out when it is read back. It is kept, without them, when the person leaves it as it is, when what refused it is not in the text, and where there is no terminal. In a folder, the reasons are in the file they are about, and what is not of a record is named and stays in the copy, which is then kept with it.

Opening the folder of the records itself, with a check after it, was rejected: another process would read and commit what is half done, and nothing could refuse it.

## An editor that does not wait

An editor that does not wait is one that returns in less than 3 seconds with nothing changed. In a terminal, xp then waits for Enter before it reads the file.
