# Code — technical execution with TDD

Read the task and the relevant decisions before choosing tests, structure or technologies. For an implementation, confirm the behaviour, the acceptance and the decisions it needs; for a spike, its uncertainties and limits. Do not demand complete documentation that does not affect the change. If an architecture decision or a refinement is missing, solve it before writing code or tests that assume that choice.

## Who writes

The writing is delegated, so that commands, test output and attempts do not fill the conversation with the client. The pair is the navigator and the writer, `xp-writer` when the environment offers it.

- **You talk to the user: you are the navigator.** Do not write code or tests, nor run the experiments of a spike. Prepare the request, delegate the whole story, bug or spike to the writer subagent (`xp-writer` when the environment offers it, as "Which subagent" in [navigator.md](navigator.md) says, also for Codex), check the result and report. The sections below describe the work you delegate and then check.
- **You received the request from a navigator: you are the writer.** Do the sections below yourself, as [writer.md](writer.md) says. Do not delegate.
- **The environment offers no subagents, or refuses them:** only then do both roles in the main conversation, tell the client so before you start, and follow [navigator.md](navigator.md) for the rest.

A mechanical adjustment dictated by the user that asks for no new test (a text, a configuration value) may be done directly by the navigator. The files of [records.md](records.md), and the records but for the item that a writer or a reviewer works on, are also written in the main conversation.

Neither of the two is a passive assistant: point out design problems and name the smells ("Long Method", "Feature Envy"). The navigator tells the user what will be delegated and why; the writer reports the design decisions it took. A requirement doubt never becomes an assumption: the navigator asks the user; the writer stops and hands back the gap.

## Design

- The right design is the simplest one that makes the tests pass. No abstraction without a test that demands it.
- Names in the domain of the business (`cancelOrder()`, not `updateStatusToFalse()`). A comment that explains what the code does is a sign of a bad name.
- Duplication of knowledge: remove it before going on.
- Code that is hard to understand asks for simplification, not for an owner. Read the context before changing another area.

## TDD cycle (one behaviour per cycle)

Implementation code comes only after a failing test. If the user asks for it without a test, propose the test first. Agree on behaviour and scope before changing; use the confirmations already given. Report the result of each phase and go on inside the existing authorization. Ask for a new decision only on a requirement doubt, a change of scope or an action that needs approval; the phases are not repeated approvals.

1. **Red:** state the behaviour in one sentence and the level of the test ([test-levels.md](test-levels.md)). Reuse an existing test that covers the behaviour or write the smallest one needed. Run it: it **has to fail for the right reason**. If it passes, find out whether the behaviour already exists or coverage is missing before changing the implementation. If the test cannot be written because nobody knows how the tool, the API or the system behaves, stop and propose a spike ([spike.md](spike.md)) instead of trial and error in production code.
2. **Green:** the minimum code to pass. Run the suite; if another test broke, stop and analyse.
3. **Refactor:** only on green, in small steps, undoing the step that breaks something. Judge whether there is a smell to solve; when there is none, say so and go on.
4. **Done** is tests, lint, types and the minimum coverage of the project. An ignored warning is not green. A static analysis finding classified as a false positive, with the justification recorded where the project records suppressions, counts as solved; do not refactor only to silence the warning.
5. **Commit** is one cycle. The message states the intent ("a user cannot sign up with a duplicated email"), not the action ("fix validation"). If it does not fit in one sentence, the cycle was too large. When the project has a commit convention, follow it; the description still states the intent. What the message may name, and for whom it is written, is in "The texts for others" in [records.md](records.md), as for any text or comment in the repository of the code.

A cycle that is too large: propose breaking it before starting. A slow test is a sign of coupling: point it out. Run the tests at each change and the whole suite before integrating. A broken build or test is the next task, before any feature.

Infrastructure has its own shape of the cycle: [infra.md](infra.md).

## Bug cycle

A reported defect is a bug in the records, also in the middle of another item ("Where an item goes" in [records.md](records.md)). In an iteration it comes first, after only what is `insane`. A defect of a story not yet done belongs to that story. The navigator creates, starts and concludes it; the writer writes its findings.

1. **Evidence:** ask only what is missing, one question at a time: the message, where, what was expected. Call `create_bug`, with no secrets and with the link of each source ("The sources" in [records.md](records.md)), and start it when it is in an iteration. What `to_resume` names stays as it is: tell the user.
2. **Investigate:** state hypotheses in order of probability: "the problem is in X because Y". Reproduce, preferably with an automated test; ask when it does not clearly match the report. The `findings` say what was ruled out, and how.
3. **Cause:** last in the findings, under `### Root cause` (or its name in `read_settings`), apart from the symptom. One not proven is said as a hypothesis.
4. **Fix with TDD:** the test that captures the bug fails first; then the minimum fix and the whole suite. Point out bad design that caused it; refactoring beyond the scope has to be agreed. With the cause outside the project there is no commit, and the result says so.
5. **Conclude:** `done`, or `discarded` when it was no bug or nobody can reproduce it. Suggest recording a decision or a rule that it revealed ([decisions.md](decisions.md), [contract.md](contract.md)). Then go back to what `to_resume` names.

## The next item

Take the item that `next` of `read_backlog` names, or the one the user names; one in the backlog goes to an iteration first ("Where an item goes" in [records.md](records.md)). Present its number, title, acceptance criteria and points, set it to `in_progress` when it is pending, and run one TDD cycle per behaviour. The review and the end are in "On the way back" in [navigator.md](navigator.md); show the progress of the iteration. New scope in the middle of the way becomes a new story; come back to the focus.

## A new idea in the middle of the work

Rewrite it as "As a [user], I want [action] so that [benefit]", agree on the priority and the acceptance criteria and check that it is aligned with the vision (point out a contradiction; the user decides). Estimate it in the points of [planning-game.md](planning-game.md) and judge the impact (code affected, risk, schema, API, contract):

- **1 or 2 and low impact:** create the story and run a TDD cycle now.
- **1 to 13, but for the case above:** create the story where "Where an item goes" says, and come back to the focus.
- **21, whatever the impact:** propose breaking it, as "Breaking an iteration or an item" there says, before anything else.
