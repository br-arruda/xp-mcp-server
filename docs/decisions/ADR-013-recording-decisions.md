# ADR-013 — How the decisions of this project are recorded

**Date:** 2026-12-23

**Status:** Accepted. Last revised on 2026-12-25 ([revisions](#revisions)).

## Context

This project records its decisions in files like this one, architecture decision records (ADR), so that whoever changes the code later knows what was chosen and why. They are written mostly by AI assistants, and read by people and by assistants. In ten days they had grown to where they no longer did their work. One of them passed 300 lines, and read as a list of dozens of small decisions, each with its own alternatives, among steps, measurements and names of files. The owner wants to be able to read them all in a day or two, and could not find in that one what had been decided.

The question is: **how are the decisions of this project recorded?**

## Alternatives considered

**One ADR for each subject,** with every decision about it and how each one works, corrected in place whenever something changes. It was how it was done until this day. Nothing is lost, and all about a subject is in one place. Rejected, though not for the correcting in place, which stays: the decision that gave rise to the rest is hidden among its consequences, and each change of the implementation makes the text longer.

**The same ADRs, with the detail moved to a design document for each subject.** The ADRs get shorter and the detail is still written down. It was tried on the same day, and left eleven documents more to keep true, of which four told nothing that the code and its tests did not. Rejected as the usual way: a document is worth its upkeep only where the code and its tests do not tell enough.

**One ADR for each question.** It tells what was asked, the models that were in dispute as an answer, the one that won and what follows from it. **Chosen,** because it is what a reader of later cannot find in the code: what was known, what else could have been done, and why it was not.

## Decision

An ADR turns around one question, which its context asks in one sentence. The alternatives are the whole answers that were really weighed. The decision is told in prose, led by the idea of the model that won. A text that answers two questions is two ADRs. There is no limit of size, and each is understood without opening another document.

**What goes without an ADR.** A choice that shapes nothing else, such as that of most libraries, goes with its reason in the architecture ([project.md](../project.md)). A choice made inside the model that won is implementation, and is told by the code.

**Where the detail goes.** The detail stays in the code and its tests, and is written nowhere else. A document in `docs/design/` is the exception, for a subject that took much investigation, trial and fine adjustment, so that who changes it without knowing that would go through it all again. The ADR links it at the sentence that it supports.

**The form.** Every ADR has these lines and these sections of level 2, in this order, with no other line at the top and no other section of level 2. The text of a section and those of level 3 are free. Before each commit a program reads this table and refuses an ADR that departs from it, so the form is changed here and nowhere else.

| Line | When |
|---|---|
| `# ADR-<NNN> — <text>` | always |
| `**Date:** <YYYY-MM-DD>` | always |
| `**Status:** <text>` | always |
| `## Context` | always |
| `The question is: **<text>?**` | always |
| `## Alternatives considered` | always |
| `## Decision` | always |
| `## Consequences` | always |
| `## Revisions` | when `**Status:**` says `revised` |

`## Revisions` is there from the first revision on. A decision that changes is corrected in the ADR that answers its question, which tells it as it is now, and the revision says on which day and what changed. The status has the day of the last one. A new ADR is written only when none answers the question.

## Consequences

- What an ADR no longer tells is found in the code, in its tests, in the history of git and, for a few subjects, in a design document, and not in one text.
- There are more ADRs, each shorter. The ones that answered several questions were divided.
- Writing one starts by finding its question, which takes longer than telling what was done.
- The check sees only the form. Whether an ADR answers one question, and tells it well, is still for a reader to say.

## Revisions

- **2026-12-25:** a program checks the form by the table, which has now the line of the question and says when there are revisions; before, nothing checked it.
