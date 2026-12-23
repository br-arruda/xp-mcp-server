# Decisions (ADR)

Record a decision when a technical choice was made and someone changing the code later needs
to know it and why. The context, the alternatives and the reasons come from the user and from
what was verified: **do not invent them**; ask one thing at a time, and use what was already
confirmed. If the decision still has to be taken, rather than recorded, go back to the
refinement or the architecture.

A choice that shapes nothing else, such as that of most libraries, needs no ADR: it goes with its reason in its layer of the architecture, or in the design document of the decision that it follows from.

## Writing one

1. Find the one question that the decision answers, before you write; the context says it. A text that answers two questions is two decisions.
2. Recover from the context why the question came up, the alternatives and the reasons, the consequences and the restrictions. Ask only what is missing for a faithful record: an alternative that nothing shows to have been weighed is asked about, and when there was only one way, the ADR says so.
3. Write it as the next section says, with the template below, in the file `ADR-NNN-short-title.md`, with the next free number in the directory of decisions (empty: `001`), whose path is in [records.md](records.md). The title is short and says the subject (`ADR-002-token-authentication.md`).
4. Add its line to "Recorded decisions" in the architecture.
5. Ask whether the decision generates a rule every agent must follow; if so, go on to
   [contract.md](contract.md).

## What goes in it

An ADR is one decision, with one set of alternatives and one of consequences. A simple one takes a few sentences in each section.

- **Alternatives:** the models that were really in dispute as an answer to the question, as many as there were, the one that won among them. Tell each one whole, with what weighed for it and against it.
- **Decision:** prose led by the idea of the model that won, from which the rest follows. A list of small decisions shows the parts and hides the whole.
- **How the decision is met** stays out of the ADR: the steps, the cases, the measurements of the implementation, and what was weighed inside the model that won, which is no alternative here. The code and its tests already tell most of it, and it is written nowhere else.
- **A design document** is the exception, and one more text to keep true: avoid it. Write one only when the subject took much investigation, trial and fine adjustment to come out right, so that who changes it without knowing that would go through it all again. It goes in `design/` beside the directory of decisions (`docs/design/`), unless the project has another place, and the ADR links it at the sentence that it supports.
- **Size:** there is no limit of lines. The ADR keeps to the decision, and is understood without opening the design document.
- **Lines:** a paragraph is one line in the file, and so is an item of a list; where it wraps is for the editor to say.

Test the draft, and correct what fails:

- Can the question be said in one sentence, without joining two? If not, split the decision.
- Is each alternative an answer to that question? One that answers how to build the model that won is not.
- For each sentence of the decision: would the decision be another if it said something else? If not, it is implementation, or a restriction, which goes to the consequences.

```markdown
# ADR-NNN — <short title>

**Date:** YYYY-MM-DD

**Status:** Accepted

## Context
<why the decision was needed, and what was known then>

The question is: **<the question, in one sentence>**

## Alternatives considered
**<Model>.** <what it is, what weighed for it and against it>. Rejected: <reason>.

**<Model>.** <the same>. **Chosen,** because <reason>.

## Decision
<the idea of the model that won, and what follows from it>

## Consequences
- <what changes>
- <what becomes restricted>
- <what becomes easier>
```

## When a decision changes

Revise the decision that answers the question, in place; write a new one only when none answers it.

- Correct the text, and the design document where there is one, so that they tell the decision as it is now. When another model wins, the one that had won stays among the alternatives, with why it lost.
- Say what changed in `## Revisions`, the last section, which the first revision adds after the consequences: `- **YYYY-MM-DD:** <what changed>`.
- Keep the status in one line, with the date of the last revision and not what changed: `Accepted. Last revised on YYYY-MM-DD.`

A decision whose question is gone, or is now answered by another decision, keeps its file, with the status saying so and which one replaced it.

## Rules

- A decision affected by an implementation (implemented, invalidated, changed) has its status
  and its consequences updated in the same commit or pull request.
- A decision born from a spike carries the conclusion written in it, because the reader of the
  repository cannot open the spike.
