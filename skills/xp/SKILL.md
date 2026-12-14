---
name: xp
description: Keep the records of XP work (projects, iterations, stories and spikes, with their status) in the local database served by the xp MCP server, instead of in backlog files. Use when starting or resuming work in a repository where the xp server is available, when asking what comes next, when creating or refining stories and spikes, and whenever a story or a spike starts, finishes or is discarded.
---

# XP records through the server

The xp MCP server keeps the structure of the work in progress in a local database, one per
project, outside the checkout. You read and change one item at a time through its tools. No
backlog file is written, and nothing about the progress of the work goes into the repository.

The server only stores and serves records and refuses what breaks a rule of the methodology.
It does not tell you how to plan, write or review. Those procedures come from the XP skills
you already follow; wherever they tell you to read or write the backlog file, use the tools
instead. Speak to the user in the user's language; write the records in the language of the
project.

## Vocabulary

- **Repository:** the git repository. The server finds it by itself, from its `origin`.
- **Project:** an initiative with a life cycle inside a repository. A repository may have
  several. Most have one open, and then you never name it.
- **Iteration:** the set of stories, and the spikes that clear their way, that came out of a
  planning game.
- **Story:** one deliverable behaviour, with acceptance criteria and points.
- **Spike:** a time-boxed experiment that answers stated uncertainties and ends with a
  discovery. It is an item of the iteration, next to the stories, not a kind of story.
- **Label:** the identifier the user sees and says. One label names one story or spike in the
  whole project, whatever its iteration.

## Starting or resuming

1. Call `read_backlog`. It is small on purpose: the open iterations, their pending and
   in-progress items in order, and only a count of what is done or discarded.
2. Prefer the item already in progress. Otherwise take the first pending item in the order of
   its iteration, unless the user asks for another.
3. Call `read_item` for the one item you will work on, to get its acceptance criteria or its
   uncertainties. Do not read items you will not touch.

When the server answers that there is no open project, ask the user for a label and call
`create_project`. When it answers that more than one is open, it lists them: ask the user
which, and pass `project` from then on. Never pick one yourself.

## Working on an item

- **Before the first change,** set the item to `in_progress`, with `by` saying who you are (a
  session name or an id). If the server answers that it is already in progress, someone else
  has it: tell the user and take another item. Do not work on it anyway.
- **A story is done** when its acceptance criteria are met and verified. Set it to `done`.
- **A spike is done** when its uncertainties have an answer. Set it to `done` with
  `discovery`: the answer in a few sentences, including what was not checked. The code and the
  write-up of the spike stay in its own directory.
- **An item the user gives up on** is set to `discarded` with `reason`. It is never marked as
  done to tidy up the iteration.
- **An item you stop without finishing** goes back to `pending`.

## Creating items

Stories and spikes come from the user's decisions, in a planning game or a refinement. Do not
invent them, their acceptance criteria or their estimates.

- A story needs acceptance criteria. Points are a number. Nothing changes a story after it is
  created yet, except its status, so create it once its criteria and estimate are settled.
- A spike needs the uncertainties it sets out to answer and a time box, such as `2h`. Propose
  a spike when the next decision or estimate depends on something nobody has done or checked:
  whether it can be done, how a library or a platform really behaves, a limit that only a
  measurement shows. A preference or a product choice is a question for the user, not a spike.
- Items enter at the end of their iteration. Use a label that was never used in the project;
  the server refuses a repeated one and says where it is.

## What the server refuses

Treat a refusal as information about the state of the work, not as an obstacle to get around.

- A label already used by a story or a spike of the project.
- A story without acceptance criteria; a spike without uncertainties or without a time box.
- Concluding a spike without its discovery; discarding without a reason.
- Any change to an item that is done or discarded. What is closed does not reopen: what comes
  after it is a new item.
- The status the item already has. The answer says since when, and by whom when known.
- A call without a project when the choice is not certain.

Never open or edit the database files yourself, and never recreate a refused record under
another label to get past a rule.

## What is not in the server yet

Until the server covers them, these stay as the XP skills describe today:

- the long text of an item (context, refinement, results, lessons learned);
- reviews, technical debts, links between items and the closing of an iteration.

These always stay as files in the repository, written by you: the decisions (ADR), the
project contract and the project document.

## For the person at the terminal

The same binary is a command line that shows and changes the same records: `xp backlog` and
`xp status <label> <status>`. A development build answers as `xp-dev`. The user may change
records there without telling you, so read an item again before relying on what you read
earlier in the session.
