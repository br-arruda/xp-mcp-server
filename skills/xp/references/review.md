# Review of the iteration

The continuous review happens at each story: the navigator checks what the writer hands back
and only then sets the story to done ([navigator.md](navigator.md)). This does not replace
it. It is the larger review, of the whole, and the moment the user receives the delivery
report.

## When

- The last open item of an iteration is finished, before [closing.md](closing.md).
- Before a push, a pull request or a merge.
- The user asked for it.
- The review per story raised a sign (list in [navigator.md](navigator.md)).

## What to review

Range: from the last review recorded in the file of the iteration up to `HEAD`. Without a
record, from the point the branch left the default branch; without a branch of its own, from
the commit before the first story of the iteration.

1. **Integration:** the stories work together; one does not undo or work around another.
2. **Journey:** each journey touched has an end-to-end test, and it passes. The whole suite,
   the lint and the types run again over the set.
3. **Design across stories:** duplication that only shows when the changes are added up, an
   abstraction created by one story and ignored by another, different names for the same
   concept.
4. **Contract:** every active rule of the project contract, checked against the whole change.
5. **Leftovers:** dead code, forgotten debugging, a pending note in the code, a file that
   should not be versioned.
6. **Records:** a decision taken on the way without a record, a new rule without a line in
   the contract, documentation the change left wrong.

## Who reviews

Delegate the reading to a reviewer subagent, with a clean context and no permission to write.
The request carries: the repository, the range of commits, the stories and spikes of the
range with their acceptance criteria, the paths of the contract and of the pertinent
decisions, the commands for tests, lint and types, the list above, and the absolute path of
`references/reviewer.md` of this skill, with the instruction to read it first. Write the
request in the language of the project and ask for the report in it. Label the delegation
with the iteration and the range of stories reviewed, as [navigator.md](navigator.md) says for
the writer. Without subagents, do the review in the main conversation.

Delegating the review is part of this procedure, like delegating the writing.

## After the verdict

1. Check the verdict before passing it on: run the suite and open the excerpts cited in the
   defects that fail the review.
2. **Failed:** each defect becomes a fix delegated through [code.md](code.md), with the
   defect in the request. Once fixed, review again only what changed.
3. **Approved:** record the point reviewed in the file of the iteration (`Reviewed up to
   <short hash> on YYYY-MM-DD`), deliver the report below and go on to the next step: closing
   the iteration, recording decisions or opening the pull request.

## Delivery report

At most 15 lines, with no command output and no narrative of the process:

1. What changed in the behaviour, in the user's language, per story.
2. How to check it, in one step (a command, an address or an action).
3. Decisions that depend on the user, each written as a proposal.
4. Risks and what was not verified.
5. Up to three excerpts of the code worth reading (`file:line`), only when there is a reason.

Separate what you checked yourself from what the writer or the reviewer only stated.
