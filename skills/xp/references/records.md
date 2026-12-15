# Records — what lives where, and how to use the server

The xp MCP server keeps the structure of the work in progress in a local database, one per
project, outside the checkout. You read and change one item at a time through its tools. The
server only stores and serves records and refuses what breaks a rule. Nothing about the
progress of the work goes into the repository.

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
  (`"7"`) and never reuse one. `read_backlog` does not list what is done or discarded, so count
  them in: the next number is one more than the items listed plus the done and discarded counts
  of every iteration. If the server refuses the label as taken, take the next number.

## A new project

When `read_backlog` answers that there is no open project, ask the user for a short label for
the initiative and call `create_project`. When it answers that more than one is open, it
lists them: ask the user which, and pass `project` in every call from then on. Never pick one
yourself.

## Reading

1. `read_backlog` is small on purpose: the label of the project it read, in `project`, the
   open iterations, their pending and in-progress items in order, and only a count of what is
   done or discarded.
2. `read_item` brings one whole item: acceptance criteria or uncertainties, dates, who
   started it. Read the item you will work on, not the ones you will not touch.
3. The user may change records at the terminal without telling you. Read an item again
   before relying on what you read earlier in the session.

## Writing

- **Creating.** `create_iteration`, then `create_story` and `create_spike` in the order the
  work will be done: an item enters at the end of its iteration.
  A story needs acceptance criteria; points are a number; `theme` and `origin` are text. A
  spike needs its uncertainties and a time box, such as `2h`. Short fields the server does not
  know are kept as given: use `layers` and `test_strategy` in the document of a story.
- **A spike needs an iteration.** In a planning game it goes into the iteration being planned.
  Outside one, it goes into the open iteration it serves. When there is none, as in a spike
  asked by the vision, the architecture or a refinement of a new project, create an iteration
  for that work first, with the label `discovery`, and put there every spike of that kind.
  It is a standing place for discovery, not a planned delivery: [closing.md](closing.md) does
  not apply to it.
- **Editing an item.** `change_item`, with the label, the `version` that `read_item` answered,
  and only the title or the document fields that change; what is not given stays. When the
  item changed since that read, the server refuses and answers the item as it is now, with its
  version: merge your change into that content and call again with the new version.
- **Reordering or moving an item.** `change_item_position`, with the label, the `version` of
  your last read of the item, `before` with the label of the item it goes before (without it,
  it goes to the end), and `iteration` to send a pending item to another open iteration. The
  versions of the other items stay valid.
- **Changing a status.** `change_item_status`, with the label and the new status, is the one
  tool for every change below. It takes the `version` of your last read of the item, and every
  answer brings the next one.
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

## What the server refuses

Treat a refusal as information about the state of the work, not as an obstacle to get around.

- A label already used by a story or a spike of the project.
- A story without acceptance criteria; a spike without uncertainties or without a time box.
- Concluding a spike without its discovery; discarding without a reason.
- Any change to an item that is done or discarded.
- The status the item already has. The answer says since when, and by whom when known.
- A call without a project when the choice is not certain.

Never open or edit the database files yourself, and never recreate a refused record under
another label to get past a rule. A label refused as taken is not such a rule: it only asks
for the next number.

## What stays in files

**In the repository, written by you,** because someone with only the clone needs them to
change the code without breaking a decision:

| Record | Default path |
|---|---|
| Project document: vision and architecture | `docs/project.md` |
| Frontend conventions | `docs/frontend.md` |
| Decisions | `docs/decisions/ADR-NNN-short-title.md` |
| Project contract | `docs/contract.md` |
| Spikes: code and a `README` | `spikes/<short-name>/` |

A path set by the project's instructions wins over the default. Some repositories accept no
methodology file: when the user says so, or the instructions do, keep these files in the
project's local folder instead, under `docs/` and `spikes/`. Ask once when it is not evident;
a repository that already has these files accepts them.

**In the project's local folder, until the server keeps them:**
`~/.local/share/xp/<organization>/<repository>/<project>/iterations/<iteration label>.md`, one
file per iteration, with a heading per item. It holds what does not fit in short fields:

- the context, the refinement and the results of an item;
- the lessons learned;
- the technical debts found on the way;
- the point reached by the last review (`Reviewed up to <short hash> on YYYY-MM-DD`).

`<organization>` and `<repository>` come from the `origin`; `<project>` is the label
`read_backlog` returns in `project`. In the name of the file, replace every character of the
iteration label that is not a letter, a digit, `-` or `_` with `-`. Write these files only in
that folder and never next to the code.

## Not possible yet

- **Closing an iteration** is possible now: `close_iteration` closes it, and refuses while a
  story or spike of it is pending or in progress. It needs `reason` when one of them was
  discarded.
- **Links between items** (depends on, replaces, extends). Say it in the text of the items
  involved, in the iteration file.

## For the person at the terminal

The same binary is a command line over the same records: `xp backlog` and
`xp status <label> <status>`. A development build answers as `xp-dev`.
