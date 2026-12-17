# ADR-001 — Split between the repository of the code and the repository of the records

**Date:** 2026-12-13
**Status:** Accepted — revised in place on 2026-12-14: the spike is an item of an iteration, with a
record of its own. Revised in place on 2026-12-16: the structure and the prose of a record are one
file, in a git repository of the records; the database is gone, and with it the text files beside it.
Revised in place on 2026-12-17: the decisions and the result of an item are sections that xp reads; the bug is an
item too

## Context
The XP methodology kept every record in markdown files inside the repository of the code. The backlog
changed in two out of every three commits, the history of closed iterations exceeded 1 MB in one of the
measured projects, and structure written as text tables decayed: the status column showed up in more
than a dozen shapes. At the same time, the code cites decisions by identifier, and the owner wants to
keep reading, editing and running texts and spikes in the editor of their choice.

Version 0.1.0 answered with a database for the structure and text files beside it for the prose. One
item was then in two places, the database could not be opened in an editor, and nothing carried it to
another machine or kept its history.

## Decision
The splitting rule: what goes into the repository of the code is what someone with only the clone needs
in order to change the code without breaking a decision; the progress of the work stays out of it.

- **In the repository of the code, as markdown files written by the skills:** decisions (ADR), the
  project contract, the UX contract with its `UX-NNN` records, and a single project document with the
  vision and the architecture. The server never reads or writes them (ADR-006).
- **In the repository of the records** (ADR-004), outside the checkout: iterations, stories, spikes
  and bugs, one file each, with the fields on top and the prose below: acceptance criteria, evidence, uncertainties,
  findings, decisions, result, context, refinement, lessons and the point a review reached.
- **What is data and what is prose.** xp reads the fields and the few sections an item needs
  (acceptance criteria, evidence, uncertainties, findings, decisions, result). It keeps any other heading and text as it is, and
  gives it no meaning. What must be consulted as data becomes a field.
- **Spikes:** the file of a spike is the `README.md` of a folder of its own (`K074/`), where its report
  and its code stay together. A project may set the repository of the code for the code instead (ADR-002),
  in a folder of the spike (`spikes/K074/`); the record then keeps the branch and the commit, because a path
  alone means nothing in a checkout of another branch.
- **The evolution of the project** is the list of iterations, not a table maintained by hand.

A repository of records may be private while the code is public.

## Alternatives considered
- Everything in files in the repository of the code, as before — rejected because of the volume and the
  noise in its git history.
- Structure in a database and prose in files, as in 0.1.0 — replaced: see the context, and ADR-004.
- Everything in the database, with a web editor for the texts — rejected because it means building an
  editor, and spike code does not fit in a database.
- History exported to the repository of the code when an iteration closes — rejected because it keeps
  the volume there; the lessons that must last become a decision or a contract rule at closing.
- Vision among the records — rejected by the owner: it stays next to the architecture, in the project
  document.

One file per story with a header of fields had been rejected on 2026-12-13, because the server would
have to read and check every file and two simultaneous writes would be unprotected. Both costs were
accepted: xp says the file and the line of what it cannot read, and each write is a commit under a lock
(ADR-008).

## Consequences
- Closing an iteration is a change of status; no text is cut and pasted between files.
- The history of the records is in git, and a remote can hold a copy of it (ADR-011). Without a remote,
  the folder is the only copy, and the person backs it up.
- The server cannot prevent an accepted decision from being edited, because it is a file; the git
  history is what protects it.
- A decision born from a spike carries the conclusion written in it, because the reader of the code
  cannot open the records.
