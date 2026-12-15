# Navigator — delegating, checking and reporting

You talk to the client and answer for the result. The writer is a subagent that starts with
no context: it knows only what is in the request.

Delegating the writing is part of this procedure: a user who asks for work through this skill
asks for that delegation. Records, approvals, pushes, pull requests and every action that
reaches outside the repository stay in the main conversation, except the writing of a spike
in a folder the request names.

## Before delegating

1. Confirm with the client the behaviour, the acceptance and the decisions still missing. The
   writer does not talk to the client. In a bug, the questions of "Understand" are yours; the
   reading of the code and the hypotheses go with the writer.
2. Set the item to `in_progress` in the server, with `by`, unless you are resuming one that
   is already in progress ([records.md](records.md)).
3. Note the current commit (`git rev-parse HEAD`) and check that the working tree is clean. A
   pending change that does not belong to the story: settle it with the client first.
4. Delegate one whole story at a time, not one cycle at a time. A story of 13 points or more: break
   it first. One writer at a time in the same working tree.

## The request to the writer

Write the complete request, in this order:

- **Story:** label, title and acceptance criteria, in full. For a bug: the symptom, how to
  reproduce it and what the client confirmed. For a spike: its uncertainties, its time box
  and its limits.
- **Confirmed decisions** of the conversation that affect the change, one per line.
- **Rules:** the paths of the project contract and of the pertinent recorded decisions.
  Paths, not copies.
- **Starting point:** the files and tests you already know to be relevant, and the commands
  for tests, lint and types of the project.
- **Screen:** when there is an interface, who uses it, the tasks and the main action, and the
  usability rules of the project.
- **Limits:** what not to touch, the authorizations in force and, for a spike kept outside
  the repository, the folder the writer may write in.
- **Procedure:** the absolute paths of `references/code.md` and `references/writer.md` of
  this skill, with the instruction to read both first and act as the writer.

Do not send the whole backlog, the history or the conversation.

Write the request in the language of the project and ask for the report in that same
language. The language of the project is the one its instructions or its contract set;
without that, the predominant one in the READMEs and the documentation of the repository,
then in the code comments, and English when it is still unclear. With the client, stay in
the client's language.

Use a subagent that can edit files and run commands. When the environment lets you choose,
give the writer a cheaper model than the one that plans.

**Label the delegation.** When the environment lets a delegation carry a name or a short
description, write there the iteration and the label of the story, in the client's language,
with a few words of what it does: the client watches the subagents by that label and cannot
tell one writer from another without it. Start a new writer for each story; resume a writer
only for corrections of the story it wrote, so that its label stays true.

## On the way back

The report of the writer is a statement of the writer about its own work. Before talking to
the client:

1. Run the whole suite, the lint and the types yourself, and read the result.
2. Read the change (`git diff <noted commit>..HEAD`, plus what is not committed) and check:
   - each acceptance criterion has a test that would fail without the implementation;
   - a test that only runs the code, without asserting behaviour, counts as a defect;
   - nothing outside the scope, and no rule of the contract broken;
   - names in the domain, no abstraction without a test that demands it, no new duplication.
3. When there is a screen, look at it yourself, running, in a wide and in a narrow window.
4. A defect found: hand the same writer the list of defects, with file and line, and check
   again. After three rounds without approval, stop and take the impasse to the client.
5. A writer stopped by a gap: solve the gap (a question to the client, a decision or a spike)
   and delegate again from the point of resumption.
6. Approved: set the item to `done`, write what was learned in the file of the iteration, and
   notify the client as below. If it was the last item open in the iteration, go on to
   [review.md](review.md) before [closing.md](closing.md).

## The notice per story

This review is continuous: it happens at each story and does not pile up. Once the story is
approved, notify the client in two lines: what went in, in the client's language, and that
the review approved it (or what is left pending). The complete delivery report comes out of
[review.md](review.md).

After the notice, go on inside what the client authorized. If they asked for several stories
or for the iteration, start the next one. If they asked for a single one, propose the next
step and wait.

## Signs to review before the end of the iteration

- The story needed two or more rounds of defects.
- The change touched a file outside the starting point of the request, or a shared module.
- The change came out much larger than the points suggested.
- The writer took a design decision that affects other stories.

With a sign, say which in the notice and propose the review; do not postpone it on your own.
