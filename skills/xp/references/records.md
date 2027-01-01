# Records — what lives where, and how to use the server

The xp MCP server keeps the work in progress as markdown files in a git repository of its own for each organization, outside the checkout: `projects/<project>/` holds a story as `stories/S066.md`, a bug as `bugs/B112.md`, a spike as `spikes/K074/README.md` and an iteration as `iterations/06.md`. Fields on top, the title as the first heading, prose below; the iteration of an item is its field `iteration`, which an item of the backlog does not have. You read and change one record at a time through its tools; each change is a commit. Nothing about the progress of the work goes into the repository of the code.

## Vocabulary

- **Repository:** the git repository of the code. The server finds it by its `origin`. One with no remote is enough for a project, its documents and its worktrees: it tells neither the organization nor the project, so name the organization in `create_project`, as in **Organization** below, and the default of the folder keeps both from then on. After it gets an `origin`, the user runs `xp use <project>` there once, and restarts the assistant.
- **Organization:** whose the work is, as `acme` in the `origin` of `acme/shop`. Its records are apart from the ones of any other, with their own remote. A call may name it in `organization`; without it, the server takes the one of the variable `XP_ORGANIZATION`, of the default of the folder where it started, of the `origin`, of `default-organization` in the `config.toml`, or the only one that the machine has, and otherwise refuses: ask the user, never pick one.
- **Project:** an initiative, named by a label, unique in its organization. It has the repository that its settings name for its documents and the ones that its items name in `repositories`. Most repositories have one project, and then you never name it.
- **Iteration:** the stories, and the spikes that clear their way, that came out of a planning game.
- **Backlog:** the items in no iteration, not planned yet. Each needs only a title, and does not start there.
- **Story:** one deliverable behaviour, with acceptance criteria and points.
- **Spike:** a time-boxed experiment that answers stated uncertainties and ends with findings.
- **Bug:** a defect, with its evidence and, at the end, its root cause.
- **Number:** names an item (a story, a spike or a bug) in the whole project, whatever its iteration. The server gives it at creation. Iterations have numbers of their own.

## A new project

When `read_backlog` answers that there is no project, another machine may have the records: creating one here would start a second backlog. If the refusal says that what is on the remote is not here yet, tell the user why, and create none until it is. Otherwise:

1. With no question, look for stories or a backlog named in the history of the code, merges included, and its documents.
2. If you found some, or the refusal names a `config.toml`, ask the user, all at once, with what you found: do they use xp for this project elsewhere, in which repository and under which label? The remote is of the whole organization: every project of it on each machine, now and later, is sent there. May you configure that? Never guess an address; list their private repositories only if they agree.
3. If the records exist, create no project. With no remote yet, the user creates an empty private repository: go back to 2 with its address. With their yes, add to the `config.toml` that the refusal names, or else the one in `$XDG_CONFIG_HOME/xp/`, by default `~/.config/xp/`, the table `[organizations.acme]`, with the name of the organization in the place of `acme`, and in it `remote = "<address>"`. If the organization already has one, for its other projects, tell the user and change nothing.
4. Call `read_backlog` again. A project that does not show may have another label there. If nothing came, the other machine sends them by [Two machines](https://github.com/br-arruda/xp-mcp-server#two-machines): first tell the user that all the projects of the organization go.
5. If there are no records elsewhere, ask for a short label and call `create_project`, which also makes it the default of the folder where the server started. A machine where `git` was not confirmed first answers which programs it found: give them in `programs` once the user confirms them.

**Records of before.** When a refusal says that the records are of before the model by organization, or that `remote` in the `config.toml` is of then, tell the user, create nothing and change nothing without their yes. The steps, with the commands, are in [Records of before](https://github.com/br-arruda/xp-mcp-server#records-of-before), and keep the history:

1. On every machine, with the xp of before, `xp sync` until nothing waits.
2. On one machine, `scripts/passage.nu` and then `scripts/check-passage.nu`, from the repository of xp. Stop at any difference. A folder that a table `[projects."…"]` of the `config.toml` names is passed apart, and its projects go to the ones of their organization before the commit, with the rules of its root `.gitignore`; ask the user first whether all who read the remote of the organization may see them.
3. Move the old folder of the records away, and put the passed folder of the organization in its place, with the `.git` of a clone of the remote made with `--no-checkout`. After `git add --all`, `scripts/check-passage.nu staged` names each file that git ignored before and would now send: commit, all at once, only when it names none.
4. In the `config.toml`, the `remote` at the top becomes `default-organization` and `remote` in the table `[organizations.<organization>]`, and the tables `[projects."…"]` leave it, on every machine.
5. `xp sync -o <organization>`, `xp setup --only hooks -o <organization>`, and `xp use <project>` again in each folder that had a default.
6. On every other machine, the old folder is moved away before the `config.toml` names the organization.

A call that names no `project` is of the one of the variable `XP_PROJECT`, then of the default of the folder where the server started, that `xp use <project>` or `create_project` set, and then of the only one that has the repository; once one of these gives a project, the session keeps it. With more than one and none of these, the refusal lists them: ask which, never pick one, and pass `project` from then on; with their yes, `xp use <project>` keeps the answer for the next sessions in that folder. When the variable or the default names a project that is not there, or the default was not set for the checkout that is there now, tell the user and ask too. `project` in the answer of a write says where it wrote: when it is not the project of your work, stop and tell the user.

After creating a project, before any other decision, follow "Whether the project uses ADRs, and how" in [decisions.md](decisions.md): the repository may already have the answer.

**`setup_notices`** in an answer says that the repository of the records was just created. Tell the user that `xp setup` prepares it to keep secrets out and the markdown in order, and ask whether they want it. With their yes, run `xp setup`, which also prints the programs that nobody confirmed on this machine, with the command to run only with the yes of the user to those paths, and what its hooks do and download: show that, and run `xp setup --only hooks --accept-hooks` only after a yes to it, or `xp setup --only hooks --decline-hooks` after a no. Never accept for them.

**`model_notices`** in an answer, or a refusal that says the same, means that the records are of a model that this `xp` does not write: a later one, which another machine wrote and this `xp` only reads, or an earlier one, which it refuses to read too. Tell the user what it says to do, which is to install another `xp` or to run a script, and change nothing until then.

**`reading_notices`** in an answer says that another `xp` was writing, and which process it is, so the answer is what was last committed. Go on with it, and read again before you change what it says. A write that is refused because another holds the lock is tried again later. Tell the user which process it is when it lasts; the lock goes away by itself, and there is no file to remove.

**Files at the root of the records that are not the ones that the user accepted** refuse every write: one is new, changed or gone, by another host or by hand, and the hooks would run with it on this machine. Run `xp setup --only hooks`, which leaves the skill as it is, show the user what it says that changed, and ask. Run `xp setup --only hooks --accept-hooks` only with their yes to that, or `xp setup --only hooks --decline-hooks` with their no, which leaves `xp` writing with no hooks.

**A refusal of the hooks** names the file, the line and the rule. Take the secret out of what you were writing, tell the user, and never work around it, as by splitting or encoding it. Only when the user says that it is no secret, write `gitleaks:allow` in that line.

## Reading

- `read_backlog` says what to do: `next`, the number of the item to take, and for each open iteration its items under `in_progress`, `ready`, `blocked` and `waiting`, in the order in which they are to be done. `needs` has what an item waits for. `next_is_refinement` says that what comes of `next` is its refinement ([refinement.md](refinement.md)). With no `next`, nothing can be taken now: say why. `unplanned` has the items of the backlog, never in `next`; `unplanned_cut` says that there are more, which `unplanned: all` brings. `waiting_validations` counts the criteria that only the user can validate; `criteria: client` lists them, and `all` every criterion not met.
- `search_items` finds the open items that have all the words given, or, with `status: all`, the closed ones too, each with the line where a word was found. To find an item, use it before `read_backlog`. When `cut` says that there were more, narrow the search as it says.
- `read_item` brings the fields and the needed sections of one item, with its `version`. Read only the item you will work on.
- `read_iteration` brings one iteration with all its items, done and discarded included, and `tracks`, what goes in sequence and what can go in parallel. `proposals` is what to think about in the priorities and the dependencies: nothing is wrong, and a change needs the yes of the user. There are none until every file of the project can be read whole.
- `read_iterations` lists every iteration, open and closed, with how many items each has in each status.
- `read_text` brings all the text of an item or an iteration (`type: iteration`), the sections again included. Read it only for the other prose, such as notes or a review, or to replace the text.
- `read_settings` answers where the artifacts live and the language of the records, see below, and `worktrees`: `used`, the default, or `none`, which you set with `change_settings` when the user says that the project uses none ([navigator.md](navigator.md)). `texts_for_others` says whether a commit or a pull request may cite an item ("The texts for others", below).

Anyone may change a record at any time: read it again before relying on it.

**`program_notices`** in an answer, or a refusal that names a program that is gone, has either the command that confirms the path, to run only with the user's yes, or the two versions of the server, to tell the user before restarting the assistant. When it, or the first answer of a new machine, says that a program was found through an entry of the `PATH` that is not a whole path, tell the user the entry and the folder that it means before you ask for their yes: a folder may have brought a program that is not the one they use.

**`problems`** in an answer names a file, a line and what to correct: somebody edited it by hand. Tell the user. These files you correct with your own file tools, when what was meant is clear or the user says it; until then a file that cannot be read whole waits, and the others work as usual. An open item in a closed iteration can also be corrected with the tools, as its problem says. `xp check` lists them all.

## Versions

A tool that changes what an item says, a text or the settings takes the `version` of your last read, and answers the next one. When the record changed since, nothing is written and the refusal carries it as it is now. Merge your change into that content and call again with its version; your old content with the new version erases the other change. When the two contradict each other, ask the user.

## Writing

- **Creating.** `create_iteration`, then `create_story`, `create_spike` and `create_bug`. Each acceptance criterion is an item of a list, and gets a box. One that only the user can validate starts with `(client)`. `tags` is a list of words to find the item by, as labels on GitHub, and to group the ones of one purpose.
- **Where an item goes.** One that the user wants done now goes to an open iteration or, with none, to a new one. Any other goes by its priority:
  - `insane`: always to an open iteration, because only it jumps the queue. With none open, create one.
  - `high` and `normal`: you decide by the context, an open iteration when the item serves its purpose or cannot wait for the next planning, otherwise the backlog, with no `iteration`. A bug goes to the iteration being worked on.
  - `low` and `lowest`: to the backlog, where not even a bug is the next to take: tell the user.
  - Of several open iterations, take the one in progress, or else the first by number. With none, any other waits in the backlog until there is one.
- **Order.** It comes from the status, `priority` (`insane`, `high`, `normal`, `low`, `lowest`) and `depends_on`, the numbers of what has to be done before, in any iteration. An `insane` item that can be taken is always the next, whatever its iteration, and then come the bugs; the other priorities order only inside the iteration. Propose a priority with its reason; set or change one only with the user's yes.
- **Needing refinement.** `needs_refinement` marks an item, in the backlog or in an iteration, that is not ready: you investigate it, and then the user decides. A title is enough, and it does not start. Never write `[Refine]` in a title.
- **A spike has a folder,** where its `path` is. Its report is the text of the spike. Its code goes where the setting `spikes` says, with your own file tools. With `local`, the default, beside that file: the next write commits and sends it, so its `.gitignore` comes first ([spike.md](spike.md)). With `repository`, in a folder of the spike inside the path of the setting (`spikes/K074/`), in a branch: give `code`, such as `spike/probe@1a2b3c4`, when you conclude the spike or with `change_item` while it is open.
- **Where the code of a spike is:** `code` of `read_item`. Tell the user the branch and the commit too, never the folder alone.
- **Editing.** `change_item`, with only what changes. A section, `depends_on` and `tags` are replaced whole. An empty value, or 0 points, takes a field away. Correct an item this way instead of discarding it.
- **Moving,** only with the yes of the user, which naming the item to be done already is. `change_item_iteration` takes the `numbers` of pending items, one or many, to another open iteration, or to `backlog`. An iteration takes only an item with what its creation there asks. All go in one commit, or none does. It takes no `version`; read an item again before you change it.
- **Starting.** `change_item_status` to `in_progress`, with `by` saying who you are. The server adds the machine. When you delegate it to `xp-writer`, give also `agent`, its name or label, `worktree` (a name or a path relative to the main checkout, never an absolute one) and `branch`: they are shown while the item is in progress. The server also adds to the item the repository where the work starts, when it is the one where the server started; for a worktree of another, give `repository`, with its host, as `git.example.com/acme/shop`. Tell the user what a `warning` says.
- **Resuming.** When the user asked for an item in progress, or the conversation shows that it is yours, go on without changing the status. Otherwise the refusal says who has it: tell the user, and take another item. Use `take_over` only with their yes to taking over that item.
- **Deciding.** As soon as you decide, before you go on, write it with `change_item`, in `decisions`; never leave it for `done`. Worth it is what the user chose or has to know, an alternative that was refused, or what would surprise who comes later, not what the criteria or the code already say. One that governs the code is also recorded there ([decisions.md](decisions.md)).
- **Marking a criterion.** `change_item` with `met`, its place from 1, as soon as you verified it: one by one, never all at the end. `not_met` undoes it. Mark one of `(client)` only when the user, whom you ask, says that they validated it, with the day in `validated_on`. Take out one that will not be met, with the reason in `decisions`.
- **Finishing.** `done`, with the `result`, when every criterion is marked. A spike and a bug have `findings` too.
- **Giving up.** `discarded`, with `reason`. Stopping: back to `pending`.
- **Blocking.** An item that waits for something outside the records (a person, a machine, a service), in progress too: `change_item` with `blocked`, the reason. What waits for another item has `depends_on`. An empty `blocked` takes it away, with the user's yes; so does the end of the item.
- **Keeping an iteration true.** Each time its items change (one is created, moved, discarded or has another scope), compare its title and the goal in its text with what is in it now. When they no longer fit, correct them, with `change_iteration` and `change_text`, and say so in one line.
- **Closing.** `close_iteration`, when nothing in it is open; [closing.md](closing.md) says what comes first.

## The texts

What is not a field or a needed section is prose in the same file: context, breakdown; for an iteration, its goal, the lessons, the technical debts, the point the last review reached and its closing. Use headings of level 2; the server gives them no meaning.

- **Replacing.** `change_text`, with the whole text that `read_text` answered, changed, and its `version`. The sections the item needs stay, each under its heading.
- **Adding to the end.** `change_text` with `append: true` and no version, for what only accumulates: a lesson, `Reviewed up to <short hash> on YYYY-MM-DD`. Start it with a heading of level 2 of its own: what would change a section of the item is refused, and goes with `change_item`.
- A done or discarded item and a closed iteration still take text, outside the sections of the item.
- Write through the tools, not in the files, except for code of a spike, problems and conflicts.

## The sources

What an item states from a source that its reader can open carries the link to it, anchored on the words that state it, wherever the link helps to check what is written: in the evidence and the root cause of a bug, the findings of a spike, the decisions and the result of any item. What has no such source needs no link.

- **The nearest thing to what is stated:** the job or the step of a run of the CI, not only the run; the lines of a file at a commit, not the file; the comment, not the pull request; the section of a page, not the page.
- **A permalink:** by the full commit, of 40 characters, never by a branch; a run and a job by their numbers.
- **Never a number alone:** the number of a run, of a pull request or of a commit is written with its link. `Reviewed up to` in the text of an iteration is a mark, not a source.

```markdown
Before: The test of the lock failed on Windows in the run 4242, after the commit 1a2b3c4 shortened the wait.
After: The test of the lock
[failed on Windows in the run 4242](https://github.com/acme/shop/actions/runs/4242/job/9191#step:5:118), after
[the commit 1a2b3c4](https://github.com/acme/shop/commit/1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b)
[shortened the wait](https://github.com/acme/shop/blob/1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b/lock.go#L40-L52).
```

## The texts for others

A commit, the name of a branch, the title and the description of a pull request, an ADR, a document and a comment in the code are read by people who saw neither the conversation nor, unless it is public, the backlog.

- **It stands alone.** A technical reader with no context understands it at the first reading: what was missing or wrong, what changes and why. A term that only this project uses is explained in a few words where it first appears. What the text rests on is told in it, with a permalink ("The sources", above) when that reader can open the source.
- **Items of the backlog.** `texts_for_others` of `read_settings` says what to do. With `name no item`, write no number, file or link of a story, a spike, a bug or an iteration: say what it was about. With `cite an item by its link`, the words that say what the item is about carry the permalink of its file in the repository of the records; never the number alone.
- **Instructions win.** Where those of the project or of the user ask to name the work item, do as they say. The text still stands alone.
- **A pull request tells who uses the program what changes for them,** or that nothing does, in a part of its own, which can become the notes of the release. Unless the project says otherwise, it answers three questions, each in one paragraph that starts with the question in bold, in this order, and has nothing else. Each of the last two has at most two sentences and 45 words. Use plain text and code inside a line, with no heading, block of code, table, link in brackets or HTML. How it works inside, what is refused, what stays as it was and the smaller changes go in another part, for who reviews.
  1. **What do I have to do?** All that who updates must do, first before updating, such as a copy to make or another machine to update first, and then afterwards, with what happens if they do not, in as many words as it takes. Say so when there is nothing to do before.
  2. **What works in another way?** What they did until now that stops working or gives another result, or "Nothing".
  3. **Why update?** Only the one to three changes that a person would update for.
- **A pull request is read before it is opened, and an ADR before it is given as done,** and again only when most of the text is rewritten. Hand the file of the ADR, or one outside the repository with the title and the description, to a new `xp-reviewer` ("Which subagent" in [navigator.md](navigator.md)). The request asks for "The reading by a newcomer" and carries only the paths of that file and of `references/reviewer.md` of this skill, which has that section. Where the reviewer had to guess, correct the text with what you know or the user confirms. Without subagents, read it yourself and say so to the user.

The answer comes from two settings, which you change with `change_settings` only as the user says: `visibility`, `private` until they say that who reads the code can open the records, `public`; and `citations`, `when_public` by default, `always` or `never`.

## Records on more than one machine

With a remote, the server sends each write and brings what is new by itself; without network, it waits. An answer tells you what matters, and you tell the user:

- **`already_started`:** another machine started the item before yours, or concluded it. Your start was lost: **stop the work on it**, say who has it, and let the user decide.
- **`remote.waiting`:** commits that wait here, and why. The work goes on; nothing is lost.
- **`remote.renumbered`:** another machine had created the same number, so your record has a new one. Use it from now on. `depends_on` follows by itself; a number in prose, in a commit or in a branch does not. Nor does the folder of the code of a spike in the repository of the code: give it in `code`, as `spike/probe@1a2b3c4:spikes/K074`.
- **A conflict:** the notice says to run `xp sync`. Call `sync_records`: it opens a merge and answers `conflicts`, the files, each with both versions between `<<<<<<< this host` and `>>>>>>> another host`. Show the user what each side says and ask which stays, unless one plainly holds the other. Leave in the file only what was chosen, with no marks, and call `sync_records` again: it concludes the merge, or says what is left. No record is written meanwhile.
- **A second backlog:** the notice says that records of this repository under another host arrived after a project was created here. Ask the user whether they are one repository, and go on as the notice says; it comes only once.
- **A remote that was rewritten:** the notice has the choices, as git commands. They are the user's.

## What the server refuses

Besides what is above:

- A change of an item that is done or discarded.
- Moving an item in progress; anything created in, or moved to, a closed iteration.
- A write over a file with a problem or a change by hand that cannot be committed, or while a git merge is open in the records.

Never recreate a refused record, nor edit its file, to get past a rule.

**A deleted item** cannot be read or changed by any tool. When the server says that a number is of one, tell the user, who recovers it with `xp recover`. Do not create it again, and do not use the command line to delete or recover unless the user asks for that item in so many words.

## What stays in files of the code

You write these yourself, because someone with only the clone needs them. `read_documents` lists the project document, the decisions and the contract, and reads one by its `name` or, a decision, by its number. It answers the `folder` and the `branch` that it read: when you work in another checkout, read the file there. `read_settings` answers where each one lives, in `storage`:

| Artifact | What it is | Default |
|---|---|---|
| `project_document` | Vision and architecture | `docs/project.md` |
| `decisions` | The folder of the decisions, `ADR-NNN-short-title.md` each | `docs/decisions/` |
| `contracts` | The folder of the project contract, `contract.md` | `docs/` |
| `spikes` | The code of a new spike | `local`: beside its report, in the folder of the spike |

Use the place the server answers, never the default by heart. With the storage `repository`, `resolved` is relative to the root of the checkout you are working in; with `local`, it is an absolute path among the records, whose files the server does not commit, except the code of a spike. The frontend conventions live beside the project document, as `frontend.md`, and the design documents beside the folder of the decisions, in `design/`. A path the project's instructions set is a reason to change the setting, with the user's agreement, not to ignore it.

When a repository accepts no methodology file, set `project_document`, `decisions` and `contracts` to `local` with `change_settings`, one call each. Ask once when it is not evident. A change moves no file: move what exists yourself, and say so.

## The language of the records

`read_settings` answers `language`, for titles, criteria, texts, decisions, the project document, the contract, and the requests and reports of the subagents (`xp-writer` and `xp-reviewer`):

- `repository`, the default: the one the project's instructions or contract set; without that, the predominant one in the READMEs and the documentation, then in the comments; English when unclear.
- `user`: the language the user writes to you in.
- `fixed`: the one named in `language`.

Change it, with `change_settings`, only when the user asks; do not translate what exists. With the user, always speak the user's language, and leave the program's own words as they are.

## For the person at the terminal

The same binary is a command line over the same records: `xp backlog`, `xp show 7`, `xp show iteration 2`, `xp edit 7` for the whole file, `xp edit iteration 2` for the folder, `xp sync`, and what only the person has, `xp delete` and `xp recover`. Any editor opens the files too. `xp --help` lists the commands. After an upgrade, the command that the first lines of `SKILL.md` give replaces this skill with the one of the new version. A development build answers as `xp-dev`.
