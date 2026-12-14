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
  planning game.
- **Story:** one deliverable behaviour, with acceptance criteria and points.
- **Spike:** a time-boxed experiment that answers stated uncertainties and ends with a
  discovery. It is an item of the iteration, next to the stories, not a kind of story.
- **Label:** the identifier the user sees and says. One label names one story or spike in the
  whole project, whatever its iteration. Use a running number and never reuse one.

## A new project

When `read_backlog` answers that there is no open project, ask the user for a short label for
the initiative and call `create_project`. When it answers that more than one is open, it
lists them: ask the user which, and pass `project` in every call from then on. Never pick one
yourself.

## Reading

1. `read_backlog` is small on purpose: the open iterations, their pending and in-progress
   items in order, and only a count of what is done or discarded.
2. `read_item` brings one whole item: acceptance criteria or uncertainties, dates, who
   started it. Read the item you will work on, not the ones you will not touch.
3. The user may change records at the terminal without telling you. Read an item again
   before relying on what you read earlier in the session.

## Writing

- **Creating.** `create_iteration`, then `create_story` and `create_spike` in the order the
  work will be done: an item enters at the end of its iteration and nothing reorders it yet.
  A story needs acceptance criteria; points are a number. A spike needs its uncertainties and
  a time box, such as `2h`. Short fields the server does not know are kept as given: use
  `theme`, `origin`, `layers` and `test_strategy` in the document of a story.
- **Nothing edits an item after it is created yet,** except its status. Create an item once
  its content is settled. To change one that is not started, discard it with the reason and
  create another with a new label.
- **Starting.** Set the item to `in_progress`, with `by` saying who you are (a session name
  or an id). If the server answers that it is already in progress, someone else has it: tell
  the user and take another item.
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
another label to get past a rule.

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

`<organization>` and `<repository>` come from the `origin`; `<project>` is the label of the
project. Write these files only in that folder and never next to the code.

## Not possible yet

- **Closing an iteration.** When nothing is left open in it, follow
  [closing.md](closing.md): the iteration stays listed, with no open item, until the server
  can close it.
- **Links between items** (depends on, replaces, extends). Say it in the text of the items
  involved, in the iteration file.

## For the person at the terminal

The same binary is a command line over the same records: `xp backlog` and
`xp status <label> <status>`. A development build answers as `xp-dev`.
