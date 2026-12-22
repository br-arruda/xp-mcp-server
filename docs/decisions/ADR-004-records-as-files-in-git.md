# ADR-004 — The records are markdown files in a git repository

**Date:** 2026-12-13
**Status:** Accepted — revised in place on 2026-12-14: the spike is its own record type; a write to an
item requires the version that was read; a deleted item is a status, set and undone only at the command
line. Revised in place on 2026-12-16, with another title and file name: markdown files in git take the
place of SQLite with a JSON document; xp gives the numbers; the order is computed. Revised in place on
2026-12-17: an item is done only with its result, and with its decisions or the word that there were none; an
acceptance criterion is a box to tick, and a story is done only with all of them met; what is left to validate is
listed in one view, and the backlog counts what waits for the person; the bug is an item of its own; an open item
may be blocked. Revised in place on 2026-12-18: an item may have tags. Revised in place on 2026-12-22: a name that
Windows cannot have is created by no write, and `xp check` tells the ones there are

## Context
Version 0.1.0 kept the structure in a SQLite database per project, on one machine. The owner works on
more than one machine, sometimes with no network, and wants the same backlog on all of them. They also
want to read and correct a record in any editor, and to know who changed what and when. A database
file is none of that: it cannot be opened in an editor, and two copies of it cannot be joined.

## Decision
**Where.** The records are in an ordinary git repository, `~/.local/share/xp/` unless the configuration
says another (ADR-002). A repository may hold the projects of many repositories of code:

```text
<organization>/<repository>/<project>/
  project.md
  it06/
    iteration.md
    S066.md
    B112.md
    K074/
      README.md
```

**What a record is.** One markdown file, with YAML front matter for the fields and headings for the
sections. The type, the number and the iteration come from the path alone, so they cannot contradict
it; the title is a field. The fields and their values are a closed list, and an unknown one is a
problem to correct, with its file and line.

**The code of a spike.** The field `code`, only of a spike and optional, is
`<branch>@<commit>:<folder>`, for code in the repository of the code. xp adds the folder, from the setting
(ADR-002) and the number, when it was not given; it is written because both may be others later. xp never
checks the commit, and shows it as given. Code beside the report needs no field: xp looks at the folder.

**The bug.** A defect has to be solved before the work goes on, and its investigation needs a place. So a bug is
an item of its own, `B112.md`, with the fields of a story but the points.

- Its section `Evidence` is needed from the creation: what was seen (the message, the log or the command, with secrets taken
  out), where, and what was expected. It is one text, and xp refuses only an empty one, for it cannot judge the prose. Output is
  allowed there, because it is the symptom.
- Its findings are the path followed, with what was ruled out and how, and the root cause, apart from the symptom. They are
  written while the bug is open, as the decisions are. The root cause is under a heading of level 3 in them,
  `### Root cause`, so that `done` is refused without it; its name is a setting (ADR-005). A cause that was not proven is said
  as a hypothesis.
- Acceptance criteria are optional, and follow the rules below when there are some. A commit is never asked for: the cause may be
  outside the project, and the result says so. A bug that was none is discarded, and keeps its findings.
- An open bug comes before all the rest: first in its iteration, also when it waits, and as `next`, over what is in
  progress and over an iteration that comes before. One that waits, or that another host has, is not `next`. Among the bugs
  the order is the usual one.
- What was in progress stays so, and nothing is written in it. The answer to the start of a bug names what is in
  progress on that host, and the answer to its end names it again, to be resumed.

**The decisions and the result.** A decision that mattered to the owner was once left in the text of a
conversation. So an item has the section `Decisions`, each with its reason, written when it is taken, and
`Result`, what came out; a spike and a bug keep their findings, with the detail. They are given with the change to `done`, or
are already in the file. When there was no decision, the field `decisions: none` says so, and there is no such section: a
reader tells it from one that was forgotten. The evidence in both is permalinks: a link to a file, a folder or a
commit of the repository of the code, or of the one of the records, is refused without a full commit, in the forms that GitHub
and GitLab give to it. Other links are free. A commit of the repository of the code that is named with no link is refused too, with the link to put
there, when git knows it and the repository has a web address: an assistant wrote the bare numbers. The field and
the section together are a problem to correct by hand, also after two hosts are joined. What was there before a write is not judged, and what is done without these sections is no problem: an
item that is done never changes.

**The acceptance criteria.** A validation asked of the owner was once lost among other subjects, and the story was
marked as done without it. So a criterion is a task of markdown, `- [ ]` or `- [x]`, that a person ticks in any editor
and xp marks by its place.

- A criterion is an item of a list at the first level of the section, also of one with numbers, and the places follow
  the order of the section. What is nested in it, boxes too, is its detail. Prose around a list is no criterion, and a
  section with no list is one.
- A box is what GitHub reads as one, so there is none outside a list. A criterion with none is not met, and gets its box when xp writes that section: at
  the creation, at a mark, at an edit of the criteria. No reading writes one, nor does a change of another field, and the
  records were not rewritten at once. Nothing of a closed item is judged or changed.
- One that only the person can validate starts with `(client)`. Marked, it keeps the day: `- [x] (client, 2026-12-17) ...`.
  A mark without the day, or with one after today, is refused, also in a whole text that an assistant gives, where a
  criterion is matched with the one before it by its words and by its place. Any other start of `(client` is refused at the
  write, with its form. What the person ticks in an editor
  needs no day: it is their hand. An edit that takes `(client)` out, followed by another that ticks the criterion, is not
  refused: the history shows both.
- `done` is refused while one is not met, naming each, and of a story with no criterion; a bug may have none. One that will not be met is taken out, with the reason in the
  decisions. The uncertainties of a spike have no boxes: its findings answer them.
- What is left is in one view, `xp list criteria` and `read_backlog` with `criteria`: the criteria not met of the open items of
  the open iterations, each item with how many are met. The iterations come in their order, and in each first the items that
  hold back the most open items of any iteration, directly or through others, then the priority, then the order of the backlog;
  a done item holds nothing back. Across iterations it would put the refinements of a later one before the work of the first. `xp backlog` and
  `read_backlog` count in one line the criteria of `(client)` not met, so that neither the person nor the assistant of a new
  session misses them, and say nothing when there are none.

**The block.** An item that waits for something outside the backlog (a person, another machine, a service) has two fields:
`blocked`, the reason, and `blocked_at`, the date, which xp writes. What waits for another item is said by `depends_on` alone.

- It is no status: the item stays pending or in progress, and so goes back to where it was by itself. The lists show
  it as `blocked` in the place of that, and are narrowed to it.
- A reason is needed: an empty value takes both fields away, a blank one is refused, and so is the field left empty in a file.
  Another reason keeps the date of the first.
- It is never `next`, also when it is a bug or in progress, and its start is refused with the reason, also with `take_over`. To go on,
  the block is taken away first, with the yes of the person; no flag starts it in one step.
- It is open: it keeps its iteration from closing, and what depends on it waits. `done` and `discarded` are accepted and take
  the block away, because the answer of the person ended it; git has what it was. In a closed item, where a join of two hosts may
  leave the fields, they say nothing.
- What a bug interrupts does not name it, because it cannot be resumed.

**Tags.** A story, a spike or a bug may have `tags`, a list of words to find it by, as labels on GitHub: `tags: [cli, docs]`.
With none, the field is not there. `theme` stays apart: it is one value, and says what the item belongs to.

- A tag is a word of letters and digits, which may have `-`, `_`, `.` or `/` after the first letter or digit. What is not a list of
  such words is a problem, with its line, and the words that can be read stay.
- One is the same with other capitals and with spaces around it, and a repeated one is kept once. xp writes them in lower case, in
  the order in which each came first, on one line: what a person saves in the editor in another form is written again so. Lower
  case, and not the form of the first time, because a tag is then one text in every file and on every host, so that a list
  narrowed by it, a join and a person reading the files see one spelling; the form of the first time would leave `API` in one
  item and `api` in another, and two hosts that wrote it apart would not agree on which was first.
- `--tags`, and `tags` in the tools, give all of them, in place of the ones the item has; nothing, or an empty list, takes them
  away. `--tag` narrows the backlog and the lists to the items that have all those given.
- When two hosts changed the tags of one item, the join keeps a tag that either added and that neither took out: one added on
  each host is no conflict, and one taken out on a host stays out while the other adds another. A tag is a mark to find the
  item by, which nobody writes against another; a value of any other field changed on both is still a conflict.

**Numbers.** Stories, spikes and bugs share one sequence in the project, and iterations have their own. xp
gives the next number at creation; nobody chooses it. The commands and the tools take the number.

**A person is a writer too.** A record may be edited, created or moved with any editor. xp judges the
state it finds and points at what to correct; a broken file hides no other, and is shown with what could
be read of it.

**The order is computed.** An item has a `priority` (high, normal or low) and `depends_on`, the numbers
of what has to be done before it. The backlog has, in this order, what is in progress, what is ready, what is blocked and
what waits, each group by priority and number, with the open bugs before all that, and says which item is `next`. An iteration shows its
tracks: what goes in sequence, and so what can go in parallel.

**Every name can be checked out on Windows.** Records made on one system are checked out on every other, and
Windows refuses a name with `< > : " / \ | ? *` or a control character, one that ends with a dot or a space, and the
names of its devices, `CON`, `PRN`, `AUX`, `NUL`, `COM0` to `COM9` and `LPT0` to `LPT9`, also with `¹ ² ³` in the
place of the digit, in any case and with any extension: the same names that the hook `check-illegal-windows-names`
of pre-commit-hooks refuses (ADR-008). No write of xp creates such a file or folder, on any system; the refusal names
the part of the path and the rule. One that is already there is still written, as the file of the person that it is.
`xp check` tells each one, by the first part of its path that Windows refuses, and leaves out what git ignores, which
goes to no other host; it is a problem to correct by renaming, and holds back no write.

**The order is judged, and only proposals come of it.** Of what is open, `xp check`, and an iteration for its
own items, say: an item of lower priority than one that depends on it, a circle, a dependency that will never be
done or is in a later iteration, an item started before what it depends on was done, and what is low and may
leave its iteration because nothing open depends on it. None of these is a problem: nothing is marked, refused or
changed for it, and a priority changes only with the yes of the client. The backlog does not have them, to stay
small. Nothing is judged until every file of the project can be read whole, for what is not read could make it false.

**Versions.** Every answer of an item carries a version, a short hash of what it holds. A tool that
changes the item takes the version of the caller's last read; when the item is another by then, nothing
changes and the answer has the item as it is now. Adding to the end of a text takes no version, because it
overwrites nothing; when it would change a section of the item, it is refused.

**Deletion.** Deleting an item sets the status `deleted` and keeps the file, with the status it
had and the date. It is left out of every list and count, and its number stays taken. Only the command
line deletes, lists the deleted and recovers; a recovery gives back the status the item had, and a
closed iteration takes back only what agrees with it.

**The methodology's invariants** are enforced by xp at each write: a number is never reused, a done or
discarded item never changes again, a discard requires a reason, a spike is concluded with its findings, a bug with its root cause, an
item is done only with its result, and with its decisions or the word that there were none, a story or a bug only with
every acceptance criterion met, an iteration closes only whole and never reopens.

## Alternatives considered
- SQLite on each host — it was the choice of 0.1.0, and was replaced: the copies of two hosts cannot be
  joined without writing a synchronization, and no editor opens them.
- libSQL or Turso, remote — both were tried on a server of the owner's own, and refused. libSQL worked, but
  its maintainers moved new work to Turso. The server of Turso that one can host had no authentication and
  mixed the transactions of two clients. With either, a host with no network could at most read a copy.
- PostgreSQL — chosen for one day, and left: the records are a few hundred kilobytes of text, and a server
  to keep, with certificates and a database, asked more than it gave. With no network one could only read.
  Git was already there, and gives history, joins and writes with no network.
- A bare repository — recommended by a spike, because it has no working tree to corrupt, and refused because
  the owner navigates and edits the files with their own tools.
- TOML on top of the markdown — measured with YAML over some 1,600 real items, and neither lost anything. YAML
  was chosen because it is what people and tools expect there, and GitHub shows it as a table, while TOML
  appears as loose lines.
- Whole files of YAML, TOML or JSON — rejected: the prose inside them is hard to write by hand.
- A strict position for each item — replaced by priority and dependencies, proposed by the owner, because
  they say why one comes first.
- Invariants only in the skills, with the server merely storing — rejected because nothing would prevent
  marking an abandoned story as done.
- A version counter as a field — rejected: an edit by hand would not raise it; the hash needs no field.
- An empty section `Decisions`, or one with a sentence, for an item that had none — rejected: the field says it in
  one word that xp can check.
- All the criteria rewritten with boxes at once — rejected: it would be a change of every record that nobody asked for, to
  join with what other hosts have open.
- A criterion that is given up marked as such in its place — rejected: the decisions already say why, and the section
  says what the story is.
- Blocked as a fifth status — rejected: the item would not know whether to go back to pending or to in progress.
- A bug as a story with a theme, or with a section more — rejected: it has its own path, and comes first.
- The root cause as a section of its own, or as an argument of its own — rejected: it belongs to the findings,
  and one text is the simplest thing to give and to read.
- The tags as one text, or in the field `theme` — rejected: an item may have many, and a list is what a filter and a join can
  compare tag by tag.
- The tags of two hosts as a conflict, as any other field — rejected: two machines that tag one item would stop the exchange
  for something that has an answer.
- Deletion as a tool of the MCP server — rejected by the owner because of the risk: an assistant must
  not be able to take a record out of sight, nor to bring one back.
- A recovery to any status — rejected because a done item would be left without its date, or a concluded
  spike without its findings.

## Consequences
- Every file of a project is read at each command; there is no index to go out of date.
- xp 0.4.0 reads the boxes as text of the criteria and changes none by itself. It also concludes a story with one not
  met, so every host needs the new version for the rule to hold.
- xp 0.5.0 takes the two fields of a block for a mistake, and does not write to that item, so every host needs the new version.
- The invariants hold for what xp writes. A person can write anything by hand, and xp shows as a problem
  only what it can see in the files as they are.
- Two callers that read the same item and both write: the second is refused and has to read again and
  merge. Every write to an item costs one read before it.
- A number in the prose of a record, such as "see 66", is text: xp changes only `depends_on` when a
  number changes (ADR-011).
- The records of 0.1.0 are not read, and nothing migrates them; their files stay where they are.
- An xp before 0.7.0 takes the field `tags` for a problem, and a join it makes of two sets of tags is a conflict, so every host
  needs the new version.
