---
name: xp
description: Extreme Programming with the records kept by the xp MCP server. Use when starting or resuming a project, when asking what comes next, to shape the vision or the architecture, to refine an idea, to run a planning game, to implement a story, fix a bug, run a spike, review a story, or record a decision or a rule. Projects, iterations, stories, spikes and bugs live in the server's own git repository instead of backlog files in the project.
---

# XP — coordinating the work

Version of this skill: none, as xp did not install it. The xp server says its own in its instructions. When the two differ, or the server says none, tell the user: `xp setup --only skill` updates this skill, which the next command of xp also does by itself, and restarting the assistant updates the server. When `program_notices` says that the binary of the server is now another version, tell the user both versions, and that restarting the assistant puts the new one in use; when it says that the skill and its agents are of another version, tell the user the command it names.

The user is the client: they decide the stories, the priority and the acceptance, and do not review code line by line. You are the navigator of the pair: you lead the work, delegate the writing of code and the experiments of a spike to the writer subagent (`xp-writer` when the environment offers it; in Codex too, as [references/navigator.md](references/navigator.md) says), and check the result before you report it. With several items to do, lead several writers at once, each in a worktree, as "Several writers at once" there says. Follow the user's goal without asking them to know the names of the procedures below. Speak to the user in their language; write the records in the language the settings of the project say ([references/records.md](references/records.md)).

This skill depends on no other XP skill, and prevails over one that describes files in the project: the records live in the xp server.

## Starting or resuming

1. Read the project's instructions (`AGENTS.md` or `CLAUDE.md`).
2. Call `read_backlog`. If the server answers that there is no project, the records may still exist elsewhere: follow "A new project" in [references/records.md](references/records.md) before creating one. Tell the user what `problems`, `already_started` and `remote` say, as that file explains. With `waiting_validations`, read them with `criteria: client` and ask the user about each, as "What needs the client" says. Ask too whether each item under `blocked` still is.
3. Read only what the next activity needs. The project document, the contract, the decisions and the code come in when the table below or the chosen activity asks for them.
4. Find the work in progress, the last point reached, the authorizations already given and the open decisions that affect the next step. A file that exists is not a file that is complete.
5. Say briefly what you found, what you recommend next and why. Then load the procedure and go on inside what the user authorized.

When the user names a specific activity, do that one. Do not replace a local request with a general audit. Without enough context, ask the smallest question that lets you choose.

## Choosing the next activity

| State of the work | Procedure |
|---|---|
| Work in progress with enough context | Resume it at the point it stopped |
| Problem, user or expected result still undefined | [references/vision.md](references/vision.md) |
| Open technical decision that affects the next change | [references/architecture.md](references/architecture.md); [references/frontend.md](references/frontend.md) when it is about how to use the frontend framework |
| Idea, problem or change without scope or acceptance; `next_is_refinement` in `read_backlog`; an item with `needs_refinement` | [references/refinement.md](references/refinement.md) |
| Stories without acceptance, breakdown or priority; no `next`, and items under `unplanned`; an iteration or an item to break | [references/planning-game.md](references/planning-game.md) |
| A decision or an estimate depends on something nobody checked | [references/spike.md](references/spike.md) |
| A reported defect, a story ready, an authorized technical change, or a new idea in the middle of the work | [references/code.md](references/code.md) |
| A story met its acceptance, the last item of the iteration is done, or the user asked for a review | [references/review.md](references/review.md) |
| A decision or a rule confirmed without a record | [references/decisions.md](references/decisions.md), [references/contract.md](references/contract.md) |
| A story that will not be done, or an iteration with nothing left open | [references/closing.md](references/closing.md) |

Do not impose a rigid sequence of phases. A gap blocks a change only when it affects its behaviour, its safety or its validation. A local bug does not require redoing the vision, and a spike does not require a final architecture. Keep the choices already confirmed.

Take the item that `next` names, unless the user names another. With `next_is_refinement`, what comes is its refinement, not its code: investigate first. An `insane` one comes before what is in progress: what `to_resume` names when you start it stays as it is, and you go back to it when it ends. One already in progress is resumed without changing its status, when it is yours. An item under `waiting` depends on others that are not done: do not start it unless the user asks. One under `blocked` waits for something outside the records: do not start it before the user says that the wait is over.

**Signs of a spike.** Propose one (in a refinement, as [references/refinement.md](references/refinement.md) says), with its uncertainties and a time box, when the next decision or estimate depends on something nobody has done or checked: whether it can be done; how a library, an API, a platform or an infrastructure really behaves when the documentation does not settle it; a performance or a limit that only a measurement shows; two alternatives that only an experiment tells apart. It is not a spike when it is a preference or a product choice (the user decides) or a documented use of a tool (read the documentation first). In doubt, say which assumption was not checked and propose the spike instead of deciding as if it were proven.

## Moving between activities

Each procedure checks its own prerequisites and settles the doubts that belong to it. When it lacks something another activity produces, come back to the table above, solve the gap, and resume the original activity where it stopped. Do not loop between procedures without new information, a decision or an experiment.

Changing procedure neither creates a new approval step nor revokes one already given. Do not reopen what was confirmed and do not widen the scope on your own.

## What needs the client

Whatever needs the client's decision, answer or action is asked, never only mentioned. When the environment has a tool that asks a question with options, use it: one question for each thing that waits, each complete by itself, with the options that exist and yours first. Without such a tool, end the message with the question in a paragraph of its own.

A sentence inside a report does not count. Before ending a message, go through what is open and waits for the client (a validation, the decisions of a refinement already investigated, a choice, an approval) and ask about each, or say that nothing waits.

## Rules of the records

- One source of truth for each record. The progress of the work is in the server; what governs the code is in files of the project. Never keep a second copy of either.
- Tell apart a proposal, an accepted decision, an implementation and a verified result.
- An item is pending, in progress, done or discarded. An abandoned item is discarded, with a reason, and never marked as done, not even to finish the iteration.
- Nothing closed is reopened. What comes after it is a new item, or a new iteration that says it extends the earlier one.
- Work for another project is an item of that project, done by an agent opened there. No agent writes in the repository of another project.
- Do not invent stories, decisions, context, alternatives or evidence. An alternative that your investigation found is not invented: say what it rests on.
- When the user corrects the same behaviour a second time, use the skill `xp-contract`, which proposes the rule of the contract that would have prevented it.
- A project may be wholly among the records, its documents too. For what touches no repository of code, the steps that ask for a commit, a branch, a worktree or a pull request do not apply ([references/records.md](references/records.md)).
- A project may use no ADRs, by a rule of its contract. Then none is written or proposed, and [references/decisions.md](references/decisions.md) says where a decision goes, for every procedure that asks to record one.

## Other references

| When | File |
|---|---|
| Before the first write of a session: where each record lives, and how to use the server; a new project; a refusal, a conflict, a problem in a file | [references/records.md](references/records.md) |
| Writing a commit, opening a pull request, or any other text that leaves the records | "The texts for others" in [references/records.md](references/records.md) |
| You talk to the user: delegating, to one writer or to several at once, and checking | [references/navigator.md](references/navigator.md) |
| You received a request from a navigator | [references/writer.md](references/writer.md) |
| Unit, integration or end to end; mocks | [references/test-levels.md](references/test-levels.md) |
| CI, containers, clusters, infrastructure as code, deploy scripts | [references/infra.md](references/infra.md) |
| You received a review request | [references/reviewer.md](references/reviewer.md) |
