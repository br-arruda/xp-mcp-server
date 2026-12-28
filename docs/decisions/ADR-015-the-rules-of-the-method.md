# ADR-015 — The rules of the method are kept by xp

**Date:** 2026-12-13

**Status:** Accepted — extends ADR-004, where it was written until 2026-12-23. Last revised on 2026-12-27 ([revisions](#revisions)).

## Context

The records of the work follow a method, Extreme Programming, and it has rules: what was concluded does not change, a story is done when its acceptance criteria are met, a spike ends with what it found. The AI assistant learns them from a skill, a text that it reads when it starts. A text can be forgotten in a long session, or read in another way by another assistant. It happened here: a decision that mattered to the owner was left in a conversation and written nowhere, and a validation asked of them was lost among other subjects, and the story was marked as done without it.

The question is: **who makes sure that the rules of the method are followed?**

## Alternatives considered

**The skill alone, and xp only keeps what it is given.** The program is simple, and changing the method is changing a text. Rejected: nothing would prevent an abandoned story from being marked as done.

**xp, which refuses the write that breaks a rule.** Each rule is code, tested and released, and the skill still tells the method. **Chosen,** because the rule then holds, instead of being only told.

## Decision

xp keeps the rules that a program can judge, at each write, and says in the refusal what is missing. The same rules hold for the assistant, which calls the server of xp, and for the user at the command line.

**What is closed stays closed.** The fields and the sections of an item done or discarded do not change again. What is written in its file outside them, such as a note added later, still may, and the item may still be deleted. An iteration closes only when nothing in it is open, and what comes after is a new item. An abandoned item is discarded, with the reason, and never done.

**An item is done only with what makes it done.** It has a result, and the decisions that were taken on the way, or the word that there were none, so that nobody has to wonder whether they were forgotten. A story has every acceptance criterion met, each a box that is ticked; one that will not be met is taken out, with the reason in the decisions. They are ticked before, with another command: the one that concludes a story ticks no box, for a tick given there would be given to get past the refusal. A spike has its findings. A bug has its evidence from the moment it is in an iteration, unless it still needs refinement, and at the end its root cause, apart from the symptom.

**An item is planned with what it needs.** In the backlog, where it is in no iteration, a title is enough, so that an idea is written down when it comes. An iteration takes only a story with its acceptance criteria, a spike with its uncertainties and its time box, and a bug with its evidence, and only there does an item start.

**What still needs refinement does not start.** To refine an item is to think it through with the user until it can be worked on, and the item says in a field of its own that this is still to be done. Until then it may have only a title, also in an iteration, and it neither starts nor is done. The mark is taken away in the item itself, which keeps its number and its history, and an iteration then asks for what it asks of a new item. When the refinement makes several items of one, that one is discarded, with the numbers of the others.

**What is of the user is not decided by the assistant.** A criterion that only they can validate starts with the word `(client)`, which is what the method calls who asks for the work, and is ticked only with the day on which they validated it. What the user ticks in an editor needs no day, because it is their hand. An assistant could take that word out of a criterion and then tick it: xp does not refuse that, and only the history shows it. An item that waits for something outside the backlog is blocked, with the reason, and starts only when they say that the wait is over. The block is a field of its own and not a status, so that the item keeps the status that it had, and goes on from it when the wait is over. No tool of the server deletes a record or brings one back: only the command line does, because an assistant must not be able to take a record out of sight.

**xp judges the form, and not the content.** It refuses empty evidence, and cannot tell good evidence from bad. In the decisions and in the result it refuses a link to the code that does not name a whole commit, and a commit named with no link when it can tell the address of that commit on the web from the `origin`, because these it can see.

**What a person writes by hand is shown, and not refused.** They may leave in the files what xp would not write. xp says what contradicts what, as an open item in an iteration that is closed, and goes on (ADR-008). What it cannot see there, as a box that was ticked without the day of the validation, passes.

## Consequences

- A change of the method that touches a rule needs a version of xp, and machines with an older one do not follow it (ADR-021).
- An assistant that does not know a rule learns it from the refusal, and pays one call for it.
- A new rule holds for what is written from the release that brings it. What was written before is neither judged nor rewritten.
- The rules that need judgement, such as whether a story is well divided, are still only in the skill.

## Revisions

- **2026-12-14:** a deleted item is a status, set and undone only at the command line.
- **2026-12-17:** an item is done only with its result and its decisions, and a story with its criteria met; the bug; the block.
- **2026-12-23:** a decision of its own, taken out of ADR-004.
- **2026-12-27:** an item in no iteration needs only a title, and what else it needs is asked when it goes to one; an item that still needs refinement says so in a field, and does not start.
