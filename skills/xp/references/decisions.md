# Decisions (ADR)

Record a decision when a technical choice was made and someone changing the code later needs to know it and why. The context, the alternatives and the reasons come from the user and from what was verified: **do not invent them**; ask one thing at a time, and use what was already confirmed. If the decision still has to be taken, rather than recorded, go back to the refinement or the architecture.

A choice that shapes nothing else, such as that of most libraries, needs no ADR: it goes with its reason in its layer of the architecture, or in the design document of the decision that it follows from.

## Whether the project uses ADRs, and how

When a project starts, and before you write or propose an ADR, look in the contract and in the directory of decisions (paths in [records.md](records.md)). The first of these that is true holds:

- **A rule of the contract says that the project uses none:** write and propose none. Where this skill asks to record a decision, what governs the code goes in a rule of the contract or in its layer of the architecture, besides the `decisions` of the item while it is open. Asked for an ADR, say that the user chose not to use them, and in which document that is written. Only if they change the choice, revoke the rule and go on as with neither.
- **An ADR says how the project uses them:** follow it. Where it says something else than this file, it prevails.
- **Neither:** suggest deciding it now, before any other decision, in one question: ADRs as this file says, which you propose; ADRs with something different, which they tell; or no ADRs. Write what they choose only after their yes; the ADRs that exist stay as they are, unless they ask. Without an answer the work goes on, by this file, and you ask again before the next ADR.

**The ADR about ADRs** answers "how are the decisions of this project recorded?", in the form that it defines. Its alternatives are the ways that the user weighed: ask which. Its decision says what a decision is for the project, what goes without an ADR, where the detail goes, when an optional section is there, and, in this table, an exception to the prose, the lines at the top, every section of level 2 that an ADR may have (those of level 3 are free) and, below its section, a line that the section has to have, in the order of the file:

```markdown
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
```

What is outside `<` and `>` is in every ADR exactly so, its names in the language of the records. The last row says that the section is there when the line that starts with `**Status:**` has the word `revised`, in capitals or not, and only then. Never translate the header of the table, `always`, `optional`, `when`, `says`, `<NNN>` (the number in the name of the file), `<YYYY-MM-DD>` (a day) and `<text>` (any text).

**The check of the form** is in "Checking the form", below: propose it with this ADR.

**No ADRs** is a rule under "Convention" in the [contract](contract.md), with the day, and the reason if the user gives one. No ADR is created to say it, and an architecture without "Recorded decisions" gets none. Where there are ADRs, they and that index stay, and the status of the one about ADRs, if any, says that they were given up, and names the contract.

```markdown
- **Write no ADR and propose none.** _Source: owner's decision YYYY-MM-DD: <reason>_
```

## Writing one

1. Find the one question that the decision answers, before you write; the context says it. A text that answers two questions is two decisions.
2. Recover from the context why the question came up, the alternatives and the reasons, the consequences and the restrictions. Ask only what is missing for a faithful record: an alternative that nothing shows to have been weighed is asked about, and when there was only one way, the ADR says so.
3. Write it as the next section says, with the template below, in the file `ADR-NNN-short-title.md`, with the next free number in the directory of decisions (empty: `001`), whose path is in [records.md](records.md). The title is short and says the subject (`ADR-002-token-authentication.md`).
4. Have it read before you give it as done: you already know the answers, so you do not see what is missing. Hand it to a new reviewer, `xp-reviewer`, as "Which subagent" in [navigator.md](navigator.md) says. The request asks for "The reading by a newcomer" and carries only the paths of the ADR and of `references/reviewer.md` of this skill, which has that section. Where the reviewer had to guess, correct the text with what you know or the user confirms, changing nothing of what was decided, and show it to the user. One reading is enough, unless you then rewrite most of the text. Without subagents, read it yourself and say so to the user.
5. Add its line to "Recorded decisions" in the architecture or, with no architecture yet, when it is written.
6. Ask whether the decision generates a rule every agent must follow; if so, go on to [contract.md](contract.md).

## What goes in it

An ADR is one decision, with one set of alternatives and one of consequences. A simple one takes a few sentences in each section.

- **Alternatives:** the models that were really in dispute as an answer to the question, as many as there were, the one that won among them. Tell each one whole, with what weighed for it and against it.
- **Decision:** prose led by the idea of the model that won, from which the rest follows. A list of small decisions shows the parts and hides the whole.
- **How the decision is met** stays out of the ADR: the steps, the cases, the measurements of the implementation, and what was weighed inside the model that won, which is no alternative here. The code and its tests already tell most of it, and it is written nowhere else.
- **A design document** is the exception, and one more text to keep true: avoid it. Write one only when the subject took much investigation, trial and fine adjustment to come out right, so that who changes it without knowing that would go through it all again. It goes in `design/` beside the directory of decisions (`docs/design/`), unless the project has another place, and the ADR links it at the sentence that it supports.
- **Reader:** someone who knows nothing of the project understands the ADR at the first reading, with no other document open. Say who and what you speak of, instead of leaving it to be guessed, and explain in a few words, where it first appears, what only who took part knows. Not "It is how the import worked, and they lost orders", but "It is how the import of orders worked until version 2, and the shops lost orders". This takes a few words more, not a longer text, and what any programmer knows is not explained.
- **Size:** there is no limit of lines, but the ADR keeps to the decision.
- **Lines:** a paragraph is one line in the file, and so is an item of a list; where it wraps is for the editor to say.

Test the draft, and correct what fails:

- Can the question be said in one sentence, without joining two? If not, split the decision.
- Is each alternative an answer to that question? One that answers how to build the model that won is not.
- For each sentence of the decision: would the decision be another if it said something else? If not, it is implementation, or a restriction, which goes to the consequences.
- Would someone new to the project have to guess who or what a sentence speaks of? If so, name it there.

```markdown
# ADR-NNN — <short title>

**Date:** YYYY-MM-DD

**Status:** Accepted

## Context
<why the decision was needed, and what was known then>

The question is: **<the question, in one sentence>?**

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
- After a change of more than a word, have it read, as step 4 of "Writing one" says.

A decision whose question is gone, or is now answered by another decision, keeps its file, with the status saying so and which one replaced it.

## Checking the form

`xp check decisions <file>...` compares ADRs with the table of the ADR about ADRs, and refuses the ones that depart from it, with the line and what to correct. With no such table it refuses nothing. In a project that uses ADRs, propose it as a hook of [pre-commit](https://pre-commit.com), in `.pre-commit-config.yaml`, with the folder of the decisions of this project in `files`; who commits needs `xp` in the `PATH`. Where the project chose no ADRs, do not propose it.

```yaml
  - repo: local
    hooks:
      - id: decisions
        name: form of the decisions
        entry: xp check decisions
        language: system
        files: ^docs/decisions/ADR-.*\.md$
        require_serial: true
```

Another model of ADR, with other lines, other sections or their names in another language, is a change of that table and of nothing else. Correct in the same commit the ADRs that then depart from it, which `pre-commit run decisions --all-files` lists.

## Rules

- A decision affected by an implementation (implemented, invalidated, changed) has its status and its consequences updated in the same commit or pull request.
- An ADR is one of "The texts for others" in [records.md](records.md): one born from a spike tells the conclusion, and names the spike only as that section allows.
