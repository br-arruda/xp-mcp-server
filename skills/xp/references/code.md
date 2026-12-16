# Code — technical execution with TDD

Read the task and the relevant decisions before choosing tests, structure or technologies.
For an implementation, confirm the behaviour, the acceptance and the decisions it needs; for
a spike, its uncertainties and limits. Do not demand complete documentation that does not
affect the change. If an architecture decision or a refinement is missing, solve it before
writing code or tests that assume that choice.

## Who writes

The writing is delegated, so that commands, test output and attempts do not fill the
conversation with the client. The pair is the navigator and the writer.

- **You talk to the user: you are the navigator.** Do not write code or tests. Prepare the
  request, delegate the whole story to a writer subagent, check the result and report, as
  [navigator.md](navigator.md) says. The sections below describe the work you delegate and
  then check.
- **You received the request from a navigator: you are the writer.** Do the sections below
  yourself, as [writer.md](writer.md) says. Do not delegate.
- **The environment offers no subagents, or refuses them:** do both roles in the main
  conversation and give the same notice per story of [navigator.md](navigator.md).

A mechanical adjustment dictated by the user that asks for no new test (a text, a
configuration value) may be done directly by the navigator. The records and the files of
[records.md](records.md) are also written in the main conversation, with no writer.

Neither of the two is a passive assistant: point out design problems and name the smells
("Long Method", "Feature Envy"). The navigator tells the user what will be delegated and why;
the writer reports the design decisions it took. A requirement doubt never becomes an
assumption: the navigator asks the user; the writer stops and hands back the gap.

## Design

- The right design is the simplest one that makes the tests pass. No abstraction without a
  test that demands it.
- Names in the domain of the business (`cancelOrder()`, not `updateStatusToFalse()`). A
  comment that explains what the code does is a sign of a bad name.
- Duplication of knowledge: remove it before going on.
- Code that is hard to understand asks for simplification, not for an owner. Read the context
  before changing another area.

## TDD cycle (one behaviour per cycle)

Implementation code comes only after a failing test. If the user asks for it without a test,
propose the test first. Agree on behaviour and scope before changing; use the confirmations
already given. Report the result of each phase and go on inside the existing authorization.
Ask for a new decision only on a requirement doubt, a change of scope or an action that needs
approval; the phases are not repeated approvals.

1. **Red:** state the behaviour in one sentence and the level of the test
   ([test-levels.md](test-levels.md)). Reuse an existing test that covers the behaviour or
   write the smallest one needed. Run it: it **has to fail for the right reason**. If it
   passes, find out whether the behaviour already exists or coverage is missing before
   changing the implementation. If the test cannot be written because nobody knows how the
   tool, the API or the system behaves, stop and propose a spike ([spike.md](spike.md))
   instead of trial and error in production code.
2. **Green:** the minimum code to pass. Run the suite; if another test broke, stop and
   analyse.
3. **Refactor:** only on green, in small steps, undoing the step that breaks something. Judge
   whether there is a smell to solve; when there is none, say so and go on.
4. **Done** is tests, lint, types and the minimum coverage of the project. An ignored warning
   is not green. A static analysis finding classified as a false positive, with the
   justification recorded where the project records suppressions, counts as solved; do not
   refactor only to silence the warning.
5. **Commit** is one cycle. The message states the intent ("a user cannot sign up with a
   duplicated email"), not the action ("fix validation"). If it does not fit in one sentence,
   the cycle was too large. When the project has a commit convention, follow it, also in how a
   commit names its story; the description still states the intent.

A cycle that is too large: propose breaking it before starting. A slow test is a sign of
coupling: point it out. Run the tests at each change and the whole suite before integrating.
A broken build or test is the next task, before any feature.

Infrastructure has its own shape of the cycle: [infra.md](infra.md).

## Bug cycle

1. **Understand:** classify it (a bug, unexpected behaviour, an investigation); ask only what
   is needed, one question at a time (when it started, whether it reproduces, the error
   message, where). Read the code and state hypotheses in order of probability: "the problem
   is in X because Y".
2. **Reproduce:** preferably with an automated test; use the behaviour already confirmed and
   ask only if the reproduction does not clearly match the report.
3. **Fix with TDD:** reuse the test that captures the bug or add the missing coverage, apply
   the minimum fix and run the whole suite. Explain gaps of coverage when they exist. Bad
   design that caused the bug: point it out; refactoring beyond the authorized scope has to
   be agreed.
4. **Prevent:** state the cause and whether the bug revealed a rule the whole project should
   follow. If so, suggest recording a decision or a rule ([decisions.md](decisions.md),
   [contract.md](contract.md)).

## An item of the backlog

Take the item that `next` of `read_backlog` names, or the one the user names. Present its number,
title, acceptance criteria and points, set it to `in_progress` when it is pending, and run one
TDD cycle per behaviour. When it is finished and its review approved it ([review.md](review.md)),
set it to `done` and show the progress of the iteration. If it was the last one open, deliver the
report of the iteration and go on to [closing.md](closing.md). New scope in the middle of the way
becomes a new story; come back to the focus. Changing the status and writing the records belongs to the navigator; the
cycles, to the writer.

## A new idea in the middle of the work

Rewrite it as "As a [user], I want [action] so that [benefit]", agree on the acceptance
criteria and check that it is aligned with the vision (point out a contradiction; the user
decides). Estimate 1, 2, 3, 5, 8 or 13 and judge the impact (code affected, risk, schema, API,
contract):

- **1 or 2 and low impact:** create the story and run a TDD cycle now.
- **3 to 8 or moderate impact:** create the story in the iteration, with the priority the user
  agrees to, and treat it as an item of the backlog.
- **13 or high impact:** break it into smaller stories before anything else.
