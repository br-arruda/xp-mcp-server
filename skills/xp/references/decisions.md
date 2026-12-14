# Decisions (ADR)

Record a decision when a technical choice was made and someone changing the code later needs
to know it and why. The context, the alternatives and the reasons come from the user and from
what was verified: **do not invent them**; ask one thing at a time, and use what was already
confirmed. If the decision still has to be taken, rather than recorded, go back to the
refinement or the architecture.

## Writing one

1. Take the next free number in the directory of decisions (empty: `001`). The path is in
   [records.md](records.md).
2. Recover from the context why the decision was needed, the alternatives and the reasons,
   the consequences and the restrictions. Ask only what is missing for a faithful record.
3. Write it with the template below, in the file `ADR-NNN-short-title.md`. The title is short
   and says the subject (`ADR-002-token-authentication.md`).
4. Add its line to "Recorded decisions" in the architecture.
5. Ask whether the decision generates a rule every agent must follow; if so, go on to
   [contract.md](contract.md).

```markdown
# ADR-NNN — <short title>

**Date:** YYYY-MM-DD
**Status:** Accepted

## Context
<why the decision was needed; which problem it solves>

## Decision
<what was decided, clear and direct>

## Alternatives considered
- <alternative> — rejected because <reason>

## Consequences
- <what changes>
- <what becomes restricted>
- <what becomes easier>
```

## When a decision changes

Revise the decision that covers the subject, in place, and add to its status line the date
and what changed (`Accepted — revised in place on YYYY-MM-DD: <what changed>`). Write a new
decision only when none covers the subject. A decision that stops being valid keeps its file,
with the status saying so and which decision replaced it.

## Rules

- One decision per relevant choice; group smaller related choices (frontend conventions, for
  example).
- A decision affected by an implementation (implemented, invalidated, changed) has its status
  and its consequences updated in the same commit or pull request.
- A decision born from a spike kept outside the repository carries the conclusion written in
  it, because the reader of the repository cannot open the spike.
