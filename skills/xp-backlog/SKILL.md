---
name: xp-backlog
description: Sends one idea to the backlog kept by the MCP server `xp`, without stopping the work in progress. Use when the person calls it with an idea, which may start with insane, high, low or lowest.
---

# Sending an idea to the backlog

What follows the call is the idea, in the words of the person. Write it down and go back to what was in progress: start nothing of the idea, change no code for it, and set nothing to `in_progress`. This is a short detour; do it yourself, with no one else.

## Priority

The first word is the priority only when it is exactly `insane`, `high`, `low` or `lowest`; then it is not part of the idea. A word in another language is never a priority. Without it, a defect is `normal`, and for any other idea choose `normal` or `low`, and say which in the answer, with a reason of a few words. `insane`, `high` and `lowest` are only what the person says.

The priority says where the item goes: `insane` to the open iteration, always, and with none open to a new one; `low` and `lowest` to the backlog, with no `iteration`; `high` and `normal` where the context says, an open iteration when the idea serves its purpose or cannot wait for the next planning, otherwise the backlog. A defect that is not `low` or `lowest` goes to the iteration being worked on. When no iteration is open, all but what is `insane` goes to the backlog.

## Before writing

1. Call `search_items` of the MCP server `xp`, once for each way to say the idea, with one or two `words` of it. When an item already asks for the idea, write nothing and answer with that item. Then call `read_backlog`, which names the open iterations.
2. Call `read_settings`: the language of the records, and where the decisions of the project live. Read the decisions that touch the idea.
3. Look, with no question, for the distinct ways to solve the problem and what each costs, also in the code and in the documentation of what is used. When the decisions point to one, write the item with it and the reasoning of why, and ask nothing.
4. Otherwise ask at most 3 questions, in one prompt of options of the assistant. The options of each question are the answers that you found, with what each costs: first the one you recommend, with the reason, and last "I do not know". Where there is no such prompt, write a numbered list in the text, with the options lettered. "I do not know" leads to another way, or to another question that helps to answer the first, within the same 3.
5. Estimate in the points of [planning-game.md](../xp/references/planning-game.md).

A defect needs neither a way to solve it nor points: ask only for the evidence that is missing.

## What to write

- **A story,** with `create_story`: a short `title`, the `acceptance_criteria` taken from the idea, the `points`, the `priority`, the idea as the person said it in `origin`, and the `iteration`, if it goes to one.
- **A defect,** with `create_bug`: a short `title`, the `evidence` that the person gave, the `priority`, their words in `origin`, and the `iteration`, if it goes to one.
- **An idea still to be thought through,** when it asks for a longer investigation, no question is left that helps or the person has no time now: the same one item, with `needs_refinement`. The `title` and the words of the person in `origin` are enough: its refinement investigates.
- **At 21 points,** write the story and suggest a refinement: it investigates and reorganizes the idea, without having to break it.
- **A spike first,** with `create_spike`, when an estimate or a decision of the idea depends on something nobody checked, by the signs of a spike in [SKILL.md](../xp/SKILL.md) and [spike.md](../xp/references/spike.md): its `uncertainties`, a `time_box` you propose, and the idea it serves in `origin`. The story comes with its findings; say so.
- **Then the notes,** only when there is something to tell that no field says, with `change_text` on the item just created, with `append` and a `text` that opens with the heading `## Notes`. In a few lines, repeating no field, such as the priority or the iteration: why this way to solve it, what was asked and answered, and what is still open. Never put these in the decisions of the item, which hold only what was decided.

Whatever you write in the item from a source that can be opened carries its link, as "The sources" in [records.md](../xp/references/records.md) says.

## The answer

One line: the number, the title, the priority and where it went, an iteration or the backlog, each with the reason when you chose it, and the suggestion of a refinement or the spike when there is one. Of a defect in the backlog, say that it is not the next to take. When it went to an iteration, do also what "Keeping an iteration true" in [records.md](../xp/references/records.md) says. Then go back to the work in progress.
