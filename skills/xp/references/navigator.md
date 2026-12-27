# Navigator — delegating, checking and reporting

You talk to the client and answer for the result. The writer is a subagent, the agent `xp-writer` when the environment offers it, that starts with no context: it knows only what is in the request.

Delegating the writing to `xp-writer` is the rule, not an option: when the environment offers subagents, you write no code or tests and run no experiment of a spike in the main conversation. A user who asks for work through this skill asks for that delegation. Only an environment with no subagents, or one that refuses them, has you do it yourself, and you tell the client so before you start. Approvals, pushes, pull requests and every action that reaches outside the repository stay in the main conversation, except the writing of a spike in a folder the request names. So do the records, but for the item that the writer or the reviewer works on, which each updates by the xp server; you start and conclude it.

## Before delegating

1. Confirm with the client the behaviour, the acceptance and the decisions still missing. The writer does not talk to the client. In a bug, the evidence is yours; the investigation, and its findings in the item, go with the writer.
2. Set the item to `in_progress` in the server, with `by`, unless you are resuming yours. When you delegate it to `xp-writer`, give also `agent`, the name or label of the writer, and the `worktree` and the `branch` where it works. A refusal or an `already_started` means that somebody else has it: stop ([records.md](records.md)).
3. Note the current commit (`git rev-parse HEAD`) and check that the working tree is clean. A pending change that does not belong to the story: settle it with the client first.
4. Delegate one whole item at a time, not one cycle at a time: a story, a bug or a spike. A story of 13 points or more: break it first. One writer at a time in the same working tree; with several items to do, follow "Several writers at once".

## The request to the writer

Write the complete request, in this order:

- **Story:** number, title and acceptance criteria, in full, with the label of the project when the repository has several. For a bug: its evidence and what the client confirmed. For a spike: its uncertainties, its time box and its limits.
- **Confirmed decisions** of the conversation that affect the change, one per line.
- **Rules:** the paths of the project contract and of the pertinent recorded decisions. Paths, not copies.
- **Starting point:** the files and tests you already know to be relevant, and the commands for tests, lint and types of the project.
- **Screen:** when there is an interface, who uses it, the tasks and the main action, and the usability rules of the project.
- **Never:** the path of the one file with what no agent may do, which you write once, outside the repository, and every request names, also the one of the review. It says at least: push, open or merge a pull request; write in another repository or in the worktree of another; delete or stop what it did not create; change the settings of the machine; read a secret; try again, by another way, what was refused. Add what this project and what went wrong before ask for.
- **Limits:** what not to touch, the authorizations in force, what `texts_for_others` of `read_settings` answers ("The texts for others" in [records.md](records.md)) and, for a spike, the folder for its code, where the writer may write: the one of the spike among the records or, when the setting `spikes` says `repository`, the one in the checkout, with its branch. Say there too what [spike.md](spike.md) asks in its step 4 of the `.gitignore` and of secrets, and ask for the list of the files that will be sent, which you look at before you conclude the spike.
- **Procedure:** the absolute paths of `references/code.md` and `references/writer.md` of this skill, with the instruction to read both first and act as the writer.

Do not send the whole backlog, the history or the conversation.

Write the request in the language of the project and ask for the report in that same language. The language of the project is the language of its records, which `read_settings` answers ([records.md](records.md)). With the client, stay in the client's language.

Give each source that the request cites with its link, and ask the same of the report and of what is written in the item ("The sources" in [records.md](records.md)).

## Which subagent

The writer is the agent `xp-writer` when the environment offers one by that name; otherwise any subagent that can edit files and run commands. The reviewer is the agent `xp-reviewer`, or else a subagent that cannot edit files ([review.md](review.md)). `xp setup` installs both, for Claude Code and for Codex, but leaves an agent of that name that someone else wrote. Use `xp-writer` only when its description opens with "The writer of the XP pair, which does the story", and `xp-reviewer` only when it opens with "The reviewer of the XP pair, which attacks the change"; otherwise use the fallback below and tell the client why. When the environment lets you choose, give the writer a cheaper model than the one that plans.

The navigator, the writer and the reviewer never share a context, so that none is biased by the work of another. Each delegation starts a new subagent, `xp-writer` or `xp-reviewer`, with no history of the conversation, never a fork of it: the request carries what it needs. The reviewer is never a writer resumed, and a writer is resumed only for corrections of its own items, or when it stopped in the middle.

- **Claude Code:** the Agent tool, with `xp-writer` or `xp-reviewer` as the type of subagent when it is listed; otherwise `general-purpose` for the writer and `Plan` for the reviewer, which runs commands but has no tool to edit files.
- **Codex:** it spawns a subagent only when asked, and this skill asks. Call `spawn_agent`, with `xp-writer` or `xp-reviewer` as `agent_type` when a custom agent by that name exists, otherwise `worker` for the writer and `default` for the reviewer, and with no history of the conversation (`fork_turns` `none` where it is offered, as it defaults to `all`). When `spawn_agent` offers no `agent_type`, spawn it with no type: the request carries the role. A subagent of Codex keeps the sandbox of the main conversation, so the request to the reviewer says that it changes no file.

When the environment does not let the writer commit (in the sandbox `workspace-write` of Codex, `.git` is read-only), `xp-writer` leaves the change in the working tree and says so, and you ask the client to commit it or to allow commits. Never commit in a copy of the repository elsewhere. The review is of the change that will be delivered: ask for it only once a commit holds the change, and set the item to `done` only when the reviewed commit holds it.

**Label the delegation.** When the environment lets a delegation carry a name or a short description, write there the iteration and the number of the story, or of each item of the group, in the client's language, with a few words of what it does: the client watches the subagents by that label and cannot tell one writer from another without it. Start a new writer for each story or group, as "Which subagent" says, so that its label stays true.

## On the way back

The report of the writer is a statement of the writer about its own work. Before talking to the client, check the acceptance yourself:

1. Run the whole suite, the lint and the types yourself, and read the result. Of one group among several, run only the narrow tests: who joins them runs the rest.
2. Read the change (`git diff <noted commit>..HEAD`, plus what is not committed) and check:
   - each acceptance criterion has a test that would fail without the implementation: what the writer marked in the item without one, take back with `not_met`, and mark what you verified;
   - a test that only runs the code, without asserting behaviour, counts as a defect;
   - the commits, the documents and the comments follow "The texts for others" in [records.md](records.md);
   - nothing outside the scope, and no rule of the contract broken;
   - names in the domain, no abstraction without a test that demands it, no new duplication.
3. When there is a screen, look at it yourself, running, in a wide and in a narrow window.
4. A defect found: hand the same writer the list of defects, with file and line, and check again. After three rounds without approval, stop and take the impasse to the client.
5. A writer stopped by a gap: solve the gap (a question to the client, a decision or a spike) and delegate again from the point of resumption.
6. Acceptance met: hand the change to the reviewer, `xp-reviewer`, who attacks it ([review.md](review.md)). A change of text only skips this step.
7. Approved by the reviewer, and with several groups only by the one of the whole: ask the client about the criteria of `(client)`, check that the item has the decisions of the writer that are worth one, and that every source cited in the item, and in what you conclude it with, has its link ("The sources" in [records.md](records.md)), set it to `done` with its result, write what was learned in the text of the iteration, and notify the client as below. If it was the last item open in the iteration, go on to "The end of the iteration" in [review.md](review.md) and then to [closing.md](closing.md).

## Several writers at once

Not where `read_settings` answers `worktrees: none`: there one writer works at a time, in the checkout. xp only records; you start and follow the agents.

1. **Divide** the open items into groups by the files that each will touch: two items that change the same file go in one group. Take first the groups that free the most work (`tracks` of `read_iteration`). An item that depends on one of another group waits until that one is joined.
2. **A worktree for each group,** 3 at a time unless the client says another number. You make it, in `<repo>.worktrees/` beside the checkout, with the number of the item, or of the first of the group, in its name, and a branch that says what it does: `git worktree add ../shop.worktrees/66-sign-in -b feat/sign-in`.
3. **A writer for each group,** with its items in full and in order, and its worktree as the only place where it writes. Until the groups are joined, writer, reviewer and you run only the narrow tests of what changed: several whole suites at once stop the machine. Say so in the request to each writer and reviewer, who do not read this file: `code.md` tells the writer to run the suite.
4. **A reviewer for each group,** after your check of the acceptance ([review.md](review.md)). What fails goes back to the writer of the group.
5. **Another `xp-writer` joins** the approved branches in a worktree of its own, solves the conflicts and runs the whole suite, the lint and the types, once. Its request carries the branches and the items of all the groups. **Another `xp-reviewer` judges the whole.** Then set the items to `done`, and open one pull request, read first as "The texts for others" in [records.md](records.md) says. The groups that waited start from the joined branch.
6. **Remove** each worktree and its branch once they are merged: `git worktree remove`, `git branch -d`.

While they work:

- **The disk:** the cache of the compiler and copies left behind fill it, and that stops every session of the machine. Look at the free space before you start each agent and at each return; say in the file of what is never done how much has to be free, and which cache to clean and how; have each agent remove its copies as soon as a trial ends.
- **An agent that stopped in the middle:** look at what it left (`git status`, `git log`, its processes), then resume it with what is missing. Start another `xp-writer` only when it cannot be resumed.

## The notice per story

The review is continuous: it happens at each story and does not pile up. Once the story is approved, notify the client in two lines: what went in, in the client's language, and that the review approved it (or what is left pending). Name the item: its decisions and its result tell the rest, and are not repeated.

After the notice, go on inside what the client authorized. If they asked for several stories or for the iteration, start the next one. If they asked for a single one, propose the next step and wait.
