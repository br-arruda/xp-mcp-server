# The records: what xp reads in an item

Supports [ADR-004](../decisions/ADR-004-records-as-files-in-git.md), [ADR-015](../decisions/ADR-015-the-rules-of-the-method.md), [ADR-007](../decisions/ADR-007-projects-inside-a-repository.md).

## The evidence of the decisions and of the result

An item has the sections `Decisions` and `Result`, or the field `decisions: none` in place of the first, and the
evidence in both is permalinks ([ADR-015](../decisions/ADR-015-the-rules-of-the-method.md)). Other links are free. A
commit of the repository of the code that is named with no link is refused too, with the link to put there, when git
knows it and the repository has a web address: an assistant wrote the bare numbers. The field and the section together
are a problem to correct by hand, also after two hosts are joined. What was there before a write is not judged, and what
is done without these sections is no problem: an item that is done never changes.

## The acceptance criteria

A criterion is a task of markdown, `- [ ]` or `- [x]`, that xp marks by its place, and one that only the person can
validate starts with `(client)` ([ADR-015](../decisions/ADR-015-the-rules-of-the-method.md)).

- A criterion is an item of a list at the first level of the section, also of one with numbers, and the places follow
  the order of the section. What is nested in it, boxes too, is its detail. Prose around a list is no criterion, and a
  section with no list is one.
- A box is what GitHub reads as one, so there is none outside a list. A criterion with none is not met, and gets its box
  when xp writes that section: at the creation, at a mark, at an edit of the criteria. No reading writes one, nor does a
  change of another field, and the records were not rewritten at once. Nothing of a closed item is judged or changed.
- A mark without the day, or with one after today, is refused, also in a whole text that an assistant gives, where a
  criterion is matched with the one before it by its words and by its place. Any other start of `(client` is refused at
  the write, with its form. What the person ticks in an editor needs no day: it is their hand. An edit that takes
  `(client)` out, followed by another that ticks the criterion, is not refused: the history shows both.

## The view of what is left

What is left is in one view, `xp list criteria` and `read_backlog` with `criteria`
([ADR-015](../decisions/ADR-015-the-rules-of-the-method.md)). The iterations come in their order, and in each first the
items that hold back the most open items of any iteration, directly or through others, then the priority, then the order
of the backlog; a done item holds nothing back. Across iterations it would put the refinements of a later one before the
work of the first.

## The block

An item that waits for something outside the backlog has two fields: `blocked`, the reason, and `blocked_at`, the date
([ADR-015](../decisions/ADR-015-the-rules-of-the-method.md)).

- A reason is needed: an empty value takes both fields away, a blank one is refused, and so is the field left empty in a
  file. Another reason keeps the date of the first.
- In a closed item, where a join of two hosts may leave the fields, they say nothing.
- What a bug interrupts does not name it, because it cannot be resumed.

## The tags

An item may have `tags`, a list of words to find it by ([ADR-004](../decisions/ADR-004-records-as-files-in-git.md)).

- A tag is a word of letters and digits, which may have `-`, `_`, `.` or `/` after the first letter or digit. What is
  not a list of such words is a problem, with its line, and the words that can be read stay.
- `--tags`, and `tags` in the tools, give all of them, in place of the ones the item has; nothing, or an empty list,
  takes them away. `--tag` narrows the backlog and the lists to the items that have all those given.

## Names that Windows cannot have

No write of xp creates a file or a folder with a name that Windows refuses
([ADR-004](../decisions/ADR-004-records-as-files-in-git.md)). Windows refuses a name with `< > : " / \ | ? *` or a
control character, one that ends with a dot or a space, and the names of its devices, `CON`, `PRN`, `AUX`, `NUL`, `COM0`
to `COM9` and `LPT0` to `LPT9`, also with `¹ ² ³` in the place of the digit, in any case and with any extension.
