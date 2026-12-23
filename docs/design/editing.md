# Editing the records in an editor

Supports [ADR-008](../decisions/ADR-008-writing-the-records.md).

## A folder

`xp edit iteration` and `xp edit project` open a copy of the folder
([ADR-008](../decisions/ADR-008-writing-the-records.md)). A new markdown file with fields is a new story, or a new bug
when its name starts as `B9`, and a new folder with such a `README.md` a new spike: the number of its name is kept when
no file of the project has it or almost has it. A file in another iteration is the item moved. Of a file that is gone or
renamed the person is asked whether the item is deleted or the file comes back; where there is no terminal that is
refused. Iterations are not created, closed or deleted there, nor the settings changed, which have commands of their
own. What the person changed has to be there as it was opened. The spike that receives code, and the iteration that
receives an item, only have to be the same record, by its `created_at`, and not deleted, because their numbers may be of
others after a sync. Another process may change everything else meanwhile.

## Drafts

What `xp edit` opens is a file or a folder in `.drafts/` ([ADR-008](../decisions/ADR-008-writing-the-records.md)).
Refused for what is in it, it opens again in the terminal with the reason above the text, in lines that start with
`# xp: ` and are taken out when it is read back. It is kept, without them, when the person leaves it as it is, when what
refused it is not in the text, and where there is no terminal. In a folder, the reasons are in the file they are about,
and what is not of a record is named and stays in the copy, which is then kept with it.
