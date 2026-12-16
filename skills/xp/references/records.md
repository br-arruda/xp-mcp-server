# Records — what lives where, and how to use the server

The xp MCP server keeps the structure of the work in progress in a local database, one per
project, outside the checkout, and the long text of each item and iteration in files beside it.
You read and change one record at a time through its tools. The server only stores and serves
records and refuses what breaks a rule. Nothing about the progress of the work goes into the
repository.

## Vocabulary

- **Repository:** the git repository. The server finds it by itself, from its `origin`. A
  repository without an `origin` cannot use the server yet: tell the user.
- **Project:** an initiative with a life cycle inside a repository. A repository may have
  several. Most have one open, and then you never name it.
- **Iteration:** the set of stories, and the spikes that clear their way, that came out of a
  planning game. The one exception is the iteration `discovery`, described under "Writing".
- **Story:** one deliverable behaviour, with acceptance criteria and points.
- **Spike:** a time-boxed experiment that answers stated uncertainties and ends with a
  discovery. It is an item of the iteration, next to the stories, not a kind of story.
- **Label:** the identifier the user sees and says. One label names one story or spike in the
  whole project, whatever its iteration. A label is text: use a running number written as text
  (`"7"`) and never reuse one. The next number is one more than the items of every iteration,
  open and closed, which `read_iterations` counts by status. A deleted item is not counted and
  keeps its label, so when the server refuses the label as taken, take the next number. A label
  cannot be a word of the command line; when the server refuses one, it answers the list.

## A new project

When `read_backlog` answers that there is no open project, ask the user for a short label for
the initiative and call `create_project`. When it answers that more than one is open, it
lists them: ask the user which, and pass `project` in every call from then on. Never pick one
yourself.

## Reading

1. `read_backlog` is small on purpose: the label of the project it read, in `project`, the
   open iterations, their pending and in-progress items in order, only a count of what is
   done or discarded, and the number of closed iterations.
2. `read_item` brings one whole item: acceptance criteria or uncertainties, dates, who
   started it, and its `version`. Read the item you will work on, not the ones you will not
   touch.
3. `read_iterations` lists every iteration, open and closed, with how many items each has in
   each status: use it to see what is closed and to count the labels already used.
4. `read_iteration` brings one iteration whole, closed or open, with all its items, done and
   discarded included: use it to see what was done in it.
5. `read_text` brings the long text of a story, a spike or an iteration; see "The texts".
6. `read_settings` answers where each artifact of the project lives and in which language its
   records are written; see "What stays in files" and "The language of the records".
7. The user, or another session, may change records without telling you. Read an item again
   before relying on what you read earlier in the session.

## The version of an item

Every answer of a story or a spike carries `version`, a mark of what the item held when it was
read. Every tool that changes an item takes the version of your last read of it, and every
answer brings the next one. `read_backlog` does not list versions: call `read_item` before the
first change.

When the item changed since your read, the server changes nothing and answers the item as it
is now, with its version. Someone else wrote to it: the user at the terminal, or another
session. Read what changed, merge your change into that content, and call again with the new
version. Never send the new version with your old content unread: that erases the other
change, which is what the version exists to prevent. When the two changes contradict each
other, ask the user.

## The texts

What does not fit in short fields is prose, and the server keeps it in one file for each story,
each spike and each iteration: the context, the refinement and the results of an item; for an
iteration, its goal, the lessons learned, the technical debts found on the way, the point
reached by the last review and its closing. The server keeps each text whole and never reads
what is in it. Headings such as `Context`, `Refinement`, `Result` and `Learned` help the next
reader; nothing checks them.

- **Reading.** `read_text`, with the label, and `type: iteration` for the text of an
  iteration. It answers the whole text, its `version` and the `path` of the file; a text not
  yet written comes empty, with the path where it will be. `read_item` and `read_iteration`
  answer `text_place` for a record whose text was written through the server.
- **An item with no text.** Look in the text of its iteration. A project that used this skill
  before the server kept the texts has one file per iteration, with a heading per item; it is
  served as the text of that iteration. Do not split it: write the new text of an item in the
  item, and leave the old sections where they are.
- **Replacing.** `change_text`, with the whole new text and the `version` that `read_text`
  answered. When the file changed since, nothing is written and the answer carries the text
  as it is now and its version: the user saved it in an editor, or another session wrote.
  Merge your change into that text and call again, exactly as for an item.
- **Adding to the end.** `change_text` with `append: true` and no version adds your text after
  what is there, whatever it is. Use it for what only accumulates: a result, a lesson, a debt,
  `Reviewed up to <short hash> on YYYY-MM-DD`. Start what you add with a line break and its
  own heading or date.
- **Always through the tools.** Never write the file of a text with your own file tools, even
  though you know its path: the user may have it open in an editor, and only the tool notices.
  The path is for telling the user where to read or edit it; the user also has `xp show text`
  and `xp edit text`.
- **After the work is over.** The text of a done or discarded item, and of a closed iteration,
  can still be written: results and lessons arrive late.
- **When the answer says that another file took the place** of the text while it was written,
  the user saved at that instant: the text their save replaced is in `<file>.previous`. Tell
  them, and merge into the text as it is now.
- **A text that is not UTF-8** is refused by the tools. Tell the user, who reads and fixes it
  at the terminal.

Moving an item to another iteration takes its text along. The server keeps one previous copy of
each text, beside it, as `<file>.previous`.

## Writing

- **Creating.** `create_iteration`, then `create_story` and `create_spike` in the order the
  work will be done: an item enters at the end of its iteration.
  A story needs acceptance criteria; points are one of 1, 2, 3, 5, 8, 13 or 21; `theme` and `origin` are text. A
  spike needs its uncertainties and a time box, such as `2h`. Short fields the server does not
  know are kept as given: use `layers` and `test_strategy` in the document of a story.
- **A spike needs an iteration.** In a planning game it goes into the iteration being planned.
  Outside one, it goes into the open iteration it serves. When there is none, as in a spike
  asked by the vision, the architecture or a refinement of a new project, create an iteration
  for that work first, with the label `discovery`, and put there every spike of that kind.
  It is a standing place for discovery, not a planned delivery: [closing.md](closing.md) does
  not apply to it.
- **Editing an item.** `change_item`, with the label, the version, and only the title or the
  document fields that change; what is not given stays. A list, such as the acceptance
  criteria, is replaced whole: send the complete list. Correct an item this way instead of
  discarding it and creating another.
- **Reordering or moving an item.** `change_item_iteration`, with the label, the version,
  `before` with the label of the item it goes before (without it, it goes to the end), and
  `iteration` to send a pending item to another open iteration. The versions of the other
  items stay valid.
- **Changing a status.** `change_item_status`, with the label, the version and the new status,
  is the one tool for every change of status below.
- **Starting.** Set a pending item to `in_progress`, with `by` saying who you are (a session
  name or an id).
- **Resuming.** An item already in progress is not started again: the server refuses the
  status an item already has. When the user asked you to resume it, or the conversation shows
  that the work is yours, go on from where it stopped without changing its status. Otherwise
  another session may be working on it now: ask the user before touching it, and take another
  item if it is taken.
- **Finishing.** A story goes to `done` when its acceptance criteria are met and verified. A
  spike goes to `done` with `discovery`: the answer in a few sentences, including what was
  not checked.
- **Giving up.** `discarded`, with `reason`. Stopping without finishing: back to `pending`.
- **Closing an iteration.** `close_iteration`, with the label of the iteration, when none of
  its items is pending or in progress; [closing.md](closing.md) says what comes before it.

## What the server refuses

Treat a refusal as information about the state of the work, not as an obstacle to get around.

- A label already used by a story or a spike of the project.
- A story without acceptance criteria; a spike without uncertainties or without a time box.
- Concluding a spike without its discovery; discarding without a reason.
- Any change to an item that is done or discarded.
- The status the item already has. The answer says since when, and by whom when known.
- A change from a stale version. The answer carries the current item, text or settings.
- A text for a record whose label cannot be the name of a file, such as one with a `/`.
- An item in progress sent to another iteration; anything created in, or sent to, a closed
  iteration.
- Closing an iteration with an open item; one with a discarded item without `reason`; one
  with nothing discarded with a `reason`.
- A call without a project when the choice is not certain.

Never open or edit the database files yourself, and never recreate a refused record under
another label to get past a rule. A label refused as taken is not such a rule: it only asks
for the next number.

## A deleted item

The person at the terminal can delete a story or a spike and bring it back; no tool of the
server does either, on purpose. When the server answers that a label belongs to a deleted
item, you cannot read it, change it or use its label. Tell the user, who recovers it with
`xp recover` when it is wanted back. Do not create it again under another label, and do not
use the command line to delete or recover on your own: do it only when the user asks for that
item, in so many words.

## What stays in files

Some records are files you write yourself, because someone with only the clone needs them to
change the code without breaking a decision. `read_settings` answers where each one lives, in
`storage`:

| Artifact | What it is | Default |
|---|---|---|
| `project_document` | The project document: vision and architecture | `docs/project.md` |
| `decisions` | The folder of the decisions, `ADR-NNN-short-title.md` each | `docs/decisions/` |
| `contracts` | The folder of the project contract, `contract.md` | `docs/` |
| `spikes` | The folder of the spikes, `<short-name>/` each, with code and a `README` | `spikes/` |
| `item_texts` | The texts of the items and iterations, which the server keeps | local |

Use the place the server answers, never the default by heart. With the storage `repository`,
`resolved` is relative to the root of the checkout you are working in; with `local`, it is an
absolute path in the project's folder outside the checkout. The frontend conventions live
beside the project document, as `frontend.md`. A path the project's instructions set for one
of these is a reason to change the setting, with the user's agreement, not to ignore it.

Some repositories accept no methodology file. When the user says so, or the instructions do,
set `project_document`, `decisions`, `contracts` and `spikes` to `local` with
`change_settings`, one call each, with the `version` of the last answer. Ask once when it is
not evident; a repository that already has these files accepts them. Changing a setting moves
no file: move what exists yourself, and say so to the user.

The texts of the items are the server's own files and stay local: it refuses `repository` for
`item_texts`, and you never write there by hand.

## The language of the records

`read_settings` answers `language`, the language in which the records of the project are
written: titles, acceptance criteria, texts, decisions, the project document, the contract,
and the requests and reports of the subagents.

- `repository`, the default: the predominant language of the repository. It is the one its
  instructions or its contract set; without that, the predominant one in the READMEs and the
  documentation, then in the code comments, and English when it is still unclear.
- `user`: the language the user writes to you in.
- `fixed`: the language named in `language`.

The server only keeps the setting: it does not check what you write. Change it with
`change_settings` (`language_mode`, and `language` for `fixed`) only when the user asks. It
governs what is written from then on; do not translate what exists. With the user, always
speak the user's language, and leave the program's own words (tool names, status values,
messages of the server) as they are.

## Not possible yet

- **Links between items** (depends on, replaces, extends). Say it in the text of the items
  involved.
- **Texts versioned in the repository.** The texts of the items live only in the local folder.
- **Removing a field** from the document of an item. An edit changes or adds fields; it does
  not take one away.

## For the person at the terminal

The same binary is a command line over the same records and under the same rules. A command
puts the verb first and the type of record after it: `xp backlog`, `xp list items`, `xp show 7`,
`xp show iteration 2`, `xp show text 7`, `xp show settings`, `xp create story`, `xp edit 7`
(with flags, or in the person's editor), `xp edit text 7`, `xp edit settings`, `xp move`,
`xp status`, `xp close iteration`, and the two only the person has, `xp delete` and
`xp recover`. `xp install skill` installs this skill, and again after an upgrade replaces it with
the one of the new version; `xp --version` says which version runs. `xp --help` lists them all, and
`--output json` or `--output yaml` prints a record instead of text. The build that
`mise run install-dev` makes from a clone of the server answers as `xp-dev`.
