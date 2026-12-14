# Refinement

Turns an idea, a problem or a vague request into a proposal ready for the planning game. It
does not estimate, break into tasks, prioritize or write code. A small change asks for a
refinement of a few lines; do not turn this into a ceremony.

When the idea still admits more than one path, align the direction with the user first, in
rounds of numbered proposals with alternatives, and refine from what was decided there.

## Questions (only what is missing, one at a time)

1. **Problem and benefit:** what it solves, for whom, and why now.
2. **Scope:** what is in and what is out.
3. **Acceptance:** concrete scenarios in the language of the business ("given..., when...,
   then..." if it helps).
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

A decision that does not affect the first stories may be **postponed explicitly**; say that
it was postponed.

## Ready for planning

- Problem and benefit are clear.
- Scope and out of scope are agreed.
- Acceptance is verifiable, in the language of the business.
- Each open decision is solved, explicitly postponed, or answered by a spike.

Show the proposal in short. A technical decision taken here is recorded
([decisions.md](decisions.md)). Then go on to the planning game
([planning-game.md](planning-game.md)), which is where the stories enter the server: nothing
edits an item after it is created yet, so do not create stories during the refinement. A spike
the refinement needs is the exception: record it and run it as [spike.md](spike.md) says.
