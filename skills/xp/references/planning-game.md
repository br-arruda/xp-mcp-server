# Planning game

Use it when the goal and the decisions the stories need are already clear. An idea still
without scope or acceptance goes through [refinement.md](refinement.md) first.

## 1. Context

Read, when they exist: the vision (the goals guide the stories), the architecture (the layers
guide the breakdown), the contract, and the open backlog (`read_backlog`), which you show in
short. Use the answers already given in the conversation; do not repeat confirmed decisions.
A gap that affects the stories is solved by the discovery it belongs to. An absence without
impact may stay `To be defined`.

## 2. Stories

Use the stories already asked for and ask only about the scope still undefined. Do not invent
stories. For each one, agree on:

- **Acceptance criteria** that can be verified. A vague story gets questions of clarity
  before any estimate.
- **Points:** 1 trivial, 2 simple, 3 medium, 5 complex, 8 very complex, 13 too large
  (propose breaking it), 21 the most the server takes.
  With no ground to estimate because the story depends on something nobody has done or
  checked (an integration, a platform limit, performance, feasibility), do not guess. Propose
  a spike, with its uncertainties and a time box ([spike.md](spike.md)), and estimate with
  its discovery. Such a story is not created yet; see step 5.
- **Breakdown by layer:** one explicit task for each layer the story touches, leaving none
  out. For "sign in": frontend (form with validation and error), backend (the endpoint that
  returns a token), integration (the frontend handles a refusal) and database (the schema of
  the user).
- **Test strategy:** unit always; integration when there is a boundary; end to end when it is
  a journey. A journey generates a child story `[E2E] <story>`, with the whole flow as its
  acceptance, its own estimate and the theme `Tests`.

## 3. Themes

Group by **cohesion of purpose**, not by quantity (Infra, Auth, Core, UI, Integration, Tests).
Propose, and let the user rename, merge or reject. When everything is in the same domain, say
so and force no theme.

## 4. Order

Order by business value. The user decides; your part is to question ("does it make sense to
split this?", "does this have to come before that?"). Put each spike before the stories that
depend on its discovery.

## 5. Record and go on

Show the final plan and confirm it. Only then write it, in the agreed order of execution:
an item enters at the end of its iteration.

1. `create_iteration`, with a label and a title that says its purpose.
2. `create_story` and `create_spike` for each item, with a label never used in the project.
   The acceptance criteria, the points, the theme, the breakdown by layer (`layers`) and the
   test strategy (`test_strategy`) go in the document of the story.
3. A story that waits for a spike is not created now, because its acceptance and its points
   depend on the discovery. Create the spike; when it is concluded, create the story and put
   it where it belongs in the order with `change_item_iteration`.
4. The context of the iteration (its goal, the decisions it is linked to, the stories that
   wait for a spike, what was left out and why) goes in the text of the iteration; see
   [records.md](records.md).

Then say what was planned and what is still open. In the first iteration, point out
decisions without a record and configuration the next task needs. With enough context, the
work goes on in [code.md](code.md).
