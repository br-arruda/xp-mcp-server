# Refinement

Turns an idea, a problem, a vague request or an item with `needs_refinement` into something ready to plan. You do the thinking; the user gets what you found and a path to accept or oppose. It does not break into tasks, prioritize or write code. The item stays `pending`: its refinement is not a start. A small change asks for the same steps in a few lines.

## 1. Investigate, with no question

Find the problem and its benefit, for whom and why now; what is in and out of the scope; the acceptance, in concrete scenarios in the language of the business; the constraints and the dependencies. Look in:

- the code that it touches, the vision, the contract and the decisions;
- other items on the subject: `search_items` with `status: all`;
- the documentation of what is used;
- a spike ([spike.md](spike.md)), when only an experiment answers ("Signs of a spike" in [SKILL.md](../SKILL.md)). Create it in the open iteration, set its time box, tell the user and run it; with no iteration open, tell the user that it needs one. Ask before a spike that costs money or acts on something shared with others.

## 2. Write it in the item

Do it before you ask, so that the decision does not depend on the conversation. An idea that is no item yet becomes one now, in no iteration, with `needs_refinement` and the words of the user in `origin`. An item that waits for a spike gets it in `depends_on`, and keeps `needs_refinement`. With `change_text`, add the section `## Investigation`, named in the language of the records: what you found, with its sources, what was left unchecked, and each open decision as below. Write no acceptance yet.

## 3. Bring the open decisions

Bring them together, those that change others first. Each has its alternatives, what each costs, and the one you recommend, with the reason. So does what only the user knows, as a preference, a priority or an acceptable cost: suggest the answer. Never ask a question with no alternatives. Where only one path stands, state it with its reason. Point out what contradicts the vision. A decision that does not affect the first stories may be **postponed explicitly**.

Show also, in short, the scope and the acceptance that they lead to.

## 4. After the yes of the user

It is ready when the acceptance can be verified and each decision is solved or postponed. Only then:

- **The item** keeps its number. With `change_item`, write what was agreed (`acceptance_criteria`; of a spike, `uncertainties` and `time_box`; of a bug, `evidence`), the choices in `decisions`, and set `needs_refinement` to false. In an iteration it may then start, so agree on its points too ("Stories" in [planning-game.md](planning-game.md)).
- **An item that becomes several** is broken as "Breaking an iteration or an item" there says.

A technical decision is recorded ([decisions.md](decisions.md)). Then comes the planning game, if there is something to plan.
