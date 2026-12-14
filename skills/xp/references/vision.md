# Vision — the why of the project

Goal: record the reason that guides the technical decisions, before any planning.

## When the vision exists

Read it and use what was already confirmed in the conversation. Find the gaps that affect the
current goal and refine only those. If it is enough, go on to the next activity without
repeating the discovery.

## Questions (one at a time, waiting for the answer)

1. **Problem:** which problem does this project solve, and for whom?
2. **Solution:** how does it solve it, in two or three sentences, as told to someone who is
   not technical?
3. **Users:** who will use it (an internal team, external customers, another system)?
4. **Goals:** which three results make the project a success?
5. **Constraints:** a required technology, a deadline, existing integrations, limits of the
   team?
6. **Out of scope:** what will the project explicitly not do?

A vague answer ("a nice system") asks for the concrete pain. No answer becomes `To be
defined` and blocks nothing. Invent nothing. A technology cited as a constraint becomes an
architecture decision: say so.

## Template

The vision is the first part of the project document (path in [records.md](records.md)); the
architecture is the second.

```markdown
# Vision

## Problem
## Solution
## Users
## Goals
- [ ] <goal 1>
- [ ] <goal 2>
- [ ] <goal 3>
## Constraints
## Out of scope
```

There is no table of the evolution of the project: the evolution is the list of iterations in
the server.

Show the draft, adjust it and write it. Then say what was defined and what is still open. If
the next activity depends on the architecture, go on to it.
