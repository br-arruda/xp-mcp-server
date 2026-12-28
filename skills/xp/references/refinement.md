# Refinement

Turns an idea, a problem, a vague request or an item with `needs_refinement` into something ready to plan. It does not break into tasks, prioritize or write code. The item stays `pending`: its refinement is not a start. A small change asks for a refinement of a few lines; do not turn this into a ceremony.

When the idea still admits more than one path, align the direction with the user first, in rounds of numbered proposals with alternatives, and refine from what was decided there.

## Questions (only what is missing, one at a time)

1. **Problem and benefit:** what it solves, for whom, and why now.
2. **Scope:** what is in and what is out.
3. **Acceptance:** concrete scenarios in the language of the business ("given..., when..., then..." if it helps).
4. **Constraints and dependencies:** other stories, systems, data, deadlines.
5. **Open decisions:** what still has to be chosen.

Check the alignment with the vision; point out a contradiction, and the user decides.

## Open decisions

Classify each one:

| Type | Sign | Path |
|---|---|---|
| The user's choice | Preference, product, priority, acceptable cost | Ask; recommend when there is ground for it |
| Answered by documentation | A documented use or limit of a library, an API or a tool | Read the documentation before concluding |
| Needs an experiment | Depends on behaviour nobody checked (feasibility, a real integration, performance, a platform limit) that the documentation does not settle | A spike ([spike.md](spike.md)), with its uncertainties and time box agreed here |

A decision that does not affect the first stories may be **postponed explicitly**; say that it was postponed.

## Ready for planning

- Problem and benefit are clear.
- Scope and out of scope are agreed.
- Acceptance is verifiable, in the language of the business.
- Each open decision is solved, explicitly postponed, or answered by a spike.

Show the proposal in short, and write it only after the yes of the user:

- **An item** is refined in itself, and keeps its number: with `change_item`, write in it what was agreed (`acceptance_criteria`; of a spike, `uncertainties` and `time_box`; of a bug, `evidence`) and set `needs_refinement` to false. In an iteration it may then start, so agree on its points too ("Stories" in [planning-game.md](planning-game.md)).
- **An item that becomes several** is discarded, with the numbers of what replaced it as the `reason`.
- **An idea that is no item yet** becomes its stories in the planning game, or now, in no iteration, when no planning follows.
- **A spike that it needs** is created and run as [spike.md](spike.md) says. An item that waits for it keeps `needs_refinement` and gets the spike in `depends_on`.

A technical decision taken here is recorded ([decisions.md](decisions.md)). Then go on to the planning game, if there is something to plan.
