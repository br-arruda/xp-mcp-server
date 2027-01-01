---
name: xp-wave
description: Runs a wave of work with several fronts in parallel, each with its writer and its reviewer, then joined and reviewed again before the pull request. Use only when the person calls it by name, alone or with the model and the effort of the writers and of the reviewers; never start it by yourself, as it starts many agents and costs much.
disable-model-invocation: true
---

# Running a wave of work

The person asks for as much as can be done at once. You are the navigator: plan the fronts, start and follow their agents, and take the work to a pull request. How a writer is briefed, the worktrees, the joining and the care with the disk are in "Several writers at once" of [navigator.md](../xp/references/navigator.md), and what a review asks in [review.md](../xp/references/review.md). Read both first: here is only what a wave adds or changes.

## The models

What follows the call is up to four words, in this order: the model of the writers, their effort, the model of the reviewers, their effort. What the person gave holds as it is.

With fewer than four, choose what is missing among the models that you have, so that the two are of different families: for the review the most capable one, at a high effort, and for the writing the best of the other family, at a medium effort, or a low one when the fronts are only text. When you have a single family, or cannot choose the model or the effort, use what there is. Say which you chose, before you start.

## The fronts

1. Gather the items talked about in this conversation, and from `read_backlog` the ones that can start now and touch what those change, also of the backlog. The call is the yes of the person to take these to the open iteration. What was talked about and has no item gets one first.
2. Group them by the files that each will touch, looking at the code and not only at the titles, and make as many fronts as do not conflict. This takes the place of the 3 at a time of navigator.md; only what the machine or the assistant can hold at once makes a front wait.
3. Tell the person the plan in one line for each front, with its items and what it touches, and start without waiting for an answer.

## The work

1. Each front has a writer of its own, in a worktree of its own, who works only locally. The agents are the ones that "Which subagent" of navigator.md says, with the models above.
2. When a front is ready, a new reviewer, who saw nothing of the writing, says whether it needs more work; here a front of only text has one too. If it does, the same writer corrects, and the review is repeated only over what changed.
3. With all the fronts approved, another writer joins them in one branch, and a new final reviewer says whether the whole is good for the push and the pull request.
4. When it is, push the branch and open the pull request: the call asked for both. The merge is only with the yes of the person, given for this pull request.

## What goes to the person

Only a decision of the product, as a question with its alternatives, what each costs and the one that you recommend first. The fronts that do not depend on it go on meanwhile. Decide the rest yourself, and tell it in the answer.

## The answer

At the end, a few lines: the pull request with its link, what each front delivered, with the numbers of its items, what the reviewers found and was corrected, what you decided, and what was left out, with the reason. Then ask for the yes to the merge.
