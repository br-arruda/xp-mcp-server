# ADR-016 — The order of the work

**Date:** 2026-12-16

**Status:** Accepted — extends ADR-004, where it was written until 2026-12-23. Last revised on 2026-12-23 ([revisions](#revisions)).

## Context

The backlog of a project has stories, spikes and bugs, in iterations. An assistant that arrives asks what to do next, and the person wants to see what comes first and what can be done at the same time. The records are files that several machines write, with no network between them at times (ADR-011), so whatever says the order is also joined.

The question is: **what says which item comes first?**

## Alternatives considered

**A position for each item.** The person puts the items in the order that they want, and that is the order. It is exact, and leaves no tie. Rejected: it does not say why one comes before another.

**The reasons for the order, from which xp computes it.** Each item says how much it matters and what has to be done before it. **Chosen,** as the owner proposed, because the reasons say why one comes first.

## Decision

An item has a priority (high, normal or low) and the numbers of the items that it depends on. From these xp says what is in progress, what is ready, what is blocked and what waits, and names the next one to take. The iterations come in their order. Inside each group of an iteration the order is by priority and then by number, and what waits comes after what it needs.

**A bug comes before all the rest.** A defect is solved before the work goes on, so an open bug is the next one, also over what is in progress. What it interrupts is named when it starts, and again when it ends, to be resumed.

**What cannot be taken is never the next:** an item that waits for another, one that is blocked, or one that another machine has.

**What can go in parallel is seen.** An iteration shows its tracks, the items that go one after the other, and so the ones that do not wait for each other.

**xp proposes, and the person decides.** It points at what looks wrong in the priorities and in the dependencies, as an item that matters less than one that waits for it, a circle, or a dependency in a later iteration. It changes nothing for that, and refuses nothing. A priority changes only with the yes of the person.

## Consequences

- To have one item of an iteration before another, one has to say why, with a priority or a dependency. Else the older goes first.
- An item of high priority in a later iteration waits for the ones that are ready in the iteration before.
- A dependency that nobody wrote down is not seen, and the item is offered as ready.
- Three levels are few when almost everything is normal, and then the order is almost the one of creation.

## Revisions

- **2026-12-17:** the bugs come first, and a blocked item is never the next.
- **2026-12-23:** a decision of its own, taken out of ADR-004.
