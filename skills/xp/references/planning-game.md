# Planning game

Use it when the goal and the decisions the stories need are already clear. An idea still without scope or acceptance goes through [refinement.md](refinement.md) first.

## 1. Context

Read, when they exist: the vision (the goals guide the stories), the architecture (the layers guide the breakdown), the contract, and `read_backlog` with `unplanned: all`: what is open in the iterations, and under `unplanned` what is in none. Show it in short. Use the answers already given in the conversation; do not repeat confirmed decisions. A gap that affects the stories is solved by the discovery it belongs to. An absence without impact may stay `To be defined`.

## 2. Iterations

Propose one or more iterations, as many as the user wants to plan, from what is not planned and what they ask for now. For each, in few lines: its purpose, its items, and why they go together. Say what stays in the backlog. An item with `needs_refinement` is refined before ([refinement.md](refinement.md)), or goes as it is and is refined there. An open iteration may take items too.

Move nothing before the yes of the user.

## 3. Stories

Use the stories already asked for and ask only about the scope still undefined. Do not invent stories. For each one, agree on:

- **Acceptance criteria** that can be verified; `(client)` starts one that only the client can. A vague story gets questions before any estimate.
- **Points:** 1 trivial, 2 simple, 3 medium, 5 complex, 8 very complex, 13 too large (propose breaking it), 21 the most the server takes. With no ground to estimate because the story depends on something nobody has done or checked (an integration, a platform limit, performance, feasibility), do not guess. Propose a spike, with its uncertainties and a time box ([spike.md](spike.md)), and estimate with its findings. Such a story is not created yet; see section 6.
- **Breakdown by layer:** one explicit task for each layer the story touches, leaving none out. For "sign in": frontend (form with validation and error), backend (the endpoint that returns a token), integration (the frontend handles a refusal) and database (the schema of the user).
- **Test strategy:** unit always; integration when there is a boundary; end to end when it is a journey. A journey generates a child story `[E2E] <story>`, with the whole flow as its acceptance, its own estimate and the tag `tests`.

## 4. Tags

Group by **cohesion of purpose**, not by quantity with a tag for each group (`infra`, `auth`, `core`, `ui`, `integration`, `tests`). Use the tags that the items already have. Propose, and let the user rename, merge or reject. When everything is in the same domain, say so and force no tag.

## 5. Priority and dependencies

The server computes the order from two things, which you set **with the user**:

- **Priority:** `insane`, `high`, `normal`, `low` or `lowest`, by business value. Propose one for each item with its reason, and confirm it. Most items are `normal`. `insane` comes before everything, bugs and earlier iterations too, and is always in an iteration; `lowest` comes after `low`. Both are only what the user says: never propose one. Never set or change one with no yes.
- **Dependencies:** what has to be done before. Propose only what is true of the work ("the sign-out needs the session that the sign-in creates"), not a preference of order: that is a priority. A story depends on the spike whose findings it uses.

`read_iteration` answers `proposals`, the doubts about what is already open. Show each to the client with your proposal, and change only with their yes.

Question as you go ("does it make sense to split this?", "can these two go in parallel?").

## 6. Record and go on

Show the final plan, with the priority and the dependencies of each item, and confirm it. Only then write it.

1. `create_iteration` for each one, with a title that says its purpose.
2. The items of the backlog: write in each what was agreed, with `change_item`, and then take all those of an iteration to it in one call of `change_item_iteration`.
3. `create_spike` and `create_story` for each new item, first those that others depend on, so that their numbers are known for `depends_on`. The breakdown by layer and the test strategy go in the text of the story, with `change_text`.
4. A story whose acceptance or points wait for a spike is not created now. Create the spike; when it is concluded, create the story.
5. Call `read_iteration` and show `tracks`: what goes in sequence, and what can go in parallel ("Several writers at once" in [navigator.md](navigator.md)). Show `proposals` again, as in section 5.
6. The context of the iteration (its goal, the decisions it is linked to, the stories that wait for a spike, what was left out and why) goes in the text of the iteration; see [records.md](records.md).

Then say what was planned and what is still open. In the first iteration, point out decisions without a record and configuration the next task needs. With enough context, the work goes on in [code.md](code.md).

## Breaking an iteration or an item

First judge the scope: it may not need to be broken. Then propose, in few lines, the parts, what each delivers by itself, what depends on what, and what could leave. Write only after the yes of the user.

- **An item keeps its history.** Create the parts, each with the number it came from in `origin`, put them in the `depends_on` of what waited for the original, and discard the original with the numbers of the parts as the `reason`. One already started is not discarded: it keeps the first part, with `change_item`.
- **An iteration** is divided with `create_iteration` and one `change_item_iteration` for each destination; what leaves goes to `backlog`. What is in progress stays. Then see "Keeping an iteration true" in [records.md](records.md).
