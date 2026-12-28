# Review — one method, at every story

There is one review, and it happens at each story, before the story is set to done; with several writers at once, at each group of items, and then over the joined groups. It has two parts, read by two different readers:

- **The acceptance,** by the navigator: does the change do what was asked? ([navigator.md](navigator.md), "On the way back".)
- **The attack,** by a reviewer with a clean context: what did nobody think of? Whoever wrote the request checks what it imagined and shares the blind spots of the request; the reviewer did not write it.

But for groups that were joined, the behaviour is not attacked again at the end of the iteration, where a defect costs a second pass over everything. What the end keeps is one reading of the set, for what no single story shows ("The end of the iteration", below).

## When

- At each story or fix that changes behaviour, after the navigator's check of the acceptance and before the item is set to done.
- A change of text only (documentation, a message, a comment) skips the reviewer: the navigator reads it. Only an ADR and a pull request have a reading of their own, whatever they change: "The texts for others" in [records.md](records.md).
- When the user asks for a review: the same method, over the range the user names. Without a range, from the point the branch left the default branch.

## What the reviewer attacks

The change of the story, crossed with what already exists:

1. **Each new operation against each rule in force.** The rules are the active rules of the project contract, the recorded decisions, the refusals the product states, and the acceptance criteria of the stories already done in the iteration. For each thing the change lets someone do, look for a sequence of allowed steps that leaves a rule broken. The defects that pass a check of the acceptance live here, between two stories.
2. **Each acceptance criterion** has a test that would fail without the implementation, and each journey touched has an end-to-end test that passes.
3. **Design:** duplication that shows once this change is added to the earlier ones, an abstraction an earlier story created and this one ignored, another name for the same concept.
4. **Leftovers:** dead code, forgotten debugging, a pending note in the code, a file that should not be versioned.
5. **Records:** a decision taken on the way without a record, a new rule without a line in the contract, a sentence of the documentation the change made false.

## What counts as a defect

A finding is a defect only when it brings both:

- **what it breaks, quoted:** the acceptance criterion, the rule of the contract, the recorded decision or the sentence of the documentation;
- **how it was shown:** met in a real run, with the steps and what came out; or, for a sentence that became false, the line that makes it so.

Anything else is a note: an input nobody gives, something that would be better, a rule the project never stated. A note never fails a story. Show the client the notes that are worth a story, and drop the rest.

## Who reviews

Delegate the attack to the reviewer subagent, the agent `xp-reviewer` when the environment offers it, otherwise one that cannot edit files, as "Which subagent" in [navigator.md](navigator.md) says for Claude Code and for Codex, with a clean context. The request carries: the repository; the commit noted before the story and `HEAD`; the story with its number and its acceptance criteria; the stories already done in the iteration, one line each with what they guarantee; the paths of the contract and of the pertinent decisions; the commands for tests, lint and types; the file of what is never done ([navigator.md](navigator.md)); and the absolute path of `references/reviewer.md` of this skill, with the instruction to read it first. The range is of commits: a change the writer left in the working tree is reviewed only after the client commits it or allows the commit, and the item is done only when the reviewed commit holds it ([navigator.md](navigator.md)). Write the request in the language of the project and ask for the report in it, each source with its link. Label the delegation with the iteration and the story, as [navigator.md](navigator.md) says for the writer.

Without subagents to run `xp-reviewer`, do the attack yourself, after the acceptance, and tell the client that one reader did both.

Delegating the review to `xp-reviewer` is the rule, like delegating the writing to `xp-writer`.

## After the verdict

1. Check each defect before it counts: repeat the run, or open the line. The report is only a statement.
2. **Failed:** the defects that stand go to the same writer (`xp-writer`), each with what it breaks and how to reproduce it. Then the reviewer reads again only what changed.
3. **Failed a second time:** stop, and take it to the client: what the problem is, the reasoning of the reviewer, your own reading of it, and the alternatives (one more correction, accepting it as a note or as a debt, changing the acceptance, discarding the story). Do not start a third round on your own.
4. **Approved,** and with several groups only once the whole is: add the point reviewed to the text of the iteration (`Reviewed up to <short hash> on YYYY-MM-DD`), set the item to `done` and notify the client ([navigator.md](navigator.md)).

## The joined groups

When the groups of several writers are joined ([navigator.md](navigator.md)), another `xp-reviewer` judges the whole, with the range of all of them. It attacks what no group could see: each new operation of a group against what another changed or guarantees, and how the conflicts were solved. Its verdict counts as the one of a story, and the same request asks for the reading of the set below, which is then not delegated again.

## The end of the iteration

When only blocked items are left, take each to the client, with its reason and since when, and ask: is it concluded, discarded with a reason, moved to another iteration or to the backlog (one in progress goes back to `pending` first) or kept waiting? One kept waiting keeps the iteration open, but only its closing waits: the reading of the set, the report and the pull request below go ahead.

When the last item is done, or only those are left, run the whole suite, the lint and the types once more over the set. Then have the set read once, for what only shows with the stories side by side:

- the same thing written in more than one place by different stories (a lookup, a way of reading the arguments, the opening of a table);
- an abstraction one story created and another went around, and two names for one concept;
- a description of a tool, a line of help, a decision or a sentence of the documentation that a later story left behind;
- leftovers no story owns.

It is a reading, not a second attack, and gives no verdict. Delegate it to `xp-reviewer` as in "Who reviews", with the range of the whole iteration, the stories one line each, and this list in place of "What the reviewer attacks". Label it with the iteration and "reading of the set".

Check each finding as you check a defect. One that stands becomes a correction, delegated to a writer (`xp-writer`) and checked by you, or a note; none of them fails the delivery or reopens a story. A defect of behaviour met on the way is a bug like any other and goes through the review of a story. Without subagents, do the reading yourself and say so to the client.

Then deliver the report below and go on to [closing.md](closing.md) and to the pull request. Write its description as "The texts for others" in [records.md](records.md) says, which also has it read before you open it, from `read_iteration` with `item_sections: decisions,result`: what came out and what was decided. Before the merge, tell the client the command that shows it: `xp list items --only decisions,result --iteration <number>`.

## Delivery report

At most 15 lines, with no command output and no narrative of the process:

1. What changed, in one line per story with its number, in the user's language: what the items have is not repeated.
2. How to check it, in one step (a command, an address or an action).
3. Decisions that still depend on the user, each written as a proposal.
4. Risks and what was not verified.
5. Up to three excerpts of the code worth reading (`file:line`), only when there is a reason.

Separate what you checked yourself from what the writer or the reviewer only stated.
