# ADR-016 — The order of the work

**Date:** 2026-12-16

**Status:** Accepted — extends ADR-004, where it was written until 2026-12-23. Not all that is here is built ([what is](#consequences)). Last revised on 2026-12-29 ([revisions](#revisions)).

## Context

xp keeps the stories, spikes and bugs of a project in iterations, and what is not planned yet in a backlog, in no iteration (ADR-004). An AI assistant that arrives asks what to do next, and the user wants to see what comes first and what can be done at the same time. Several machines may work on the same backlog (ADR-011), so an item may be in progress on another one.

The question is: **what says which item comes first?**

## Alternatives considered

**A position for each item.** The user puts the items in the order that they want, and that is the order. It is exact, and leaves no tie. Rejected: it does not say why one comes before another.

**The reasons for the order, from which xp computes it.** Each item says how much it matters and what has to be done before it. **Chosen,** as the owner proposed, because the reasons say why one comes first.

## Decision

An item has a priority (insane, high, normal, low or lowest) and the items that it depends on, by their numbers, or by their names when they are of another project, such as `infra#42` (ADR-022). The iterations come by their numbers, and a priority, other than insane, orders only the items inside one. There xp puts first what is in progress, then what is ready, then what is blocked, which is to wait for something outside the records, such as a person or a service, and last what waits for another item. Inside each of these groups the order is by priority and then by number, and what waits comes after what it needs. The next item to take is one that is already in progress, in any iteration, or else the first that is ready.

**An insane item comes before everything.** Insane is what the user wants before everything else, and to wait for an iteration would deny that. So an insane item that can be taken, in any iteration, is always the next one, before the bugs that are not insane and over what is in progress. Among the insane items a bug comes first.

**Then come the bugs.** A defect is solved before the work goes on, so an open bug that can be taken, in any iteration, is the next one after them, also over what is in progress. Between two bugs, and between two insane items of one kind, the order is the same as between other items. What a bug or an insane item interrupts is named when it starts, and again when it ends, to be resumed.

**What cannot be taken is never the next,** a bug or not: an item that waits, one that is blocked, or one that was started on another machine. Nor is an item of another project, even when it is what holds back one of this: whoever works there takes it.

**What still needs refinement may be next.** The refinement (ADR-015) is work too, and has its place in the order like any other. xp then says that what comes is the refinement, with the user, and not the code.

**What is in no iteration is not next,** not even a bug, for nobody planned it, and it does not start before it is in one. It is shown after the iterations, by priority and then by number. An insane item is always in an iteration, since it comes before everything. Any other may be in either place: xp refuses none for its priority.

**What can go in parallel is seen.** An iteration shows which items have to go one after the other, because one needs the other, and which can go at the same time.

**xp proposes, and the user decides.** It points at what looks wrong in the priorities and in the dependencies, as an item that matters less than one that waits for it, a circle, or a dependency that is in a later iteration or in none. It changes nothing for that, and refuses nothing. A priority changes only with the yes of the user.

## Consequences

- On 2026-12-29 the order is built, and a dependency on an item of another project is not (ADR-022). Until it is, an item depends only on items of its own project, by their numbers, and a name such as `infra#42` is refused.
- To have one item of an iteration before another, one has to say why, with a priority or a dependency. Else the one with the lower number, which is the older, goes first.
- An item of a later iteration that is neither insane nor a bug comes after the ones that are ready in the iteration before.
- When much is insane, the iterations and the other priorities say little of what comes next.
- A bug left in the backlog is not offered, however bad it is, until somebody plans it.
- A dependency that nobody wrote down is not seen, and the item is offered as ready.
- The levels are few when almost everything is normal, and then the order is almost the one of creation.

## Revisions

- **2026-12-17:** the bugs come first, and a blocked item is never the next.
- **2026-12-23:** a decision of its own, taken out of ADR-004.
- **2026-12-25:** insane comes above high, for what the user wants before everything else, whatever its iteration, and lowest below low, for what can wait for all the rest of it.
- **2026-12-27:** what is in no iteration is never the next, and an insane item is always in one; what still needs refinement may be the next, and is named as that.
- **2026-12-29:** an item may depend on one of another project, which is never the next here.
