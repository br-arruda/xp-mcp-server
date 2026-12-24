# Records — what lives where, and how to use the server

The xp MCP server keeps the work in progress as markdown files in a git repository of its own, outside the checkout: `<organization>/<repository>/<project>/it06/` holds `iteration.md`, a story as `S066.md`, a bug as `B112.md` and a spike as `K074/README.md`. Fields on top, prose below. You read and change one record at a time through its tools; each change is a commit. Nothing about the progress of the work goes into the repository of the code.

## Vocabulary

- **Repository:** the git repository of the code. The server finds it by its `origin`; one without an `origin` cannot use the server yet: tell the user.
- **Project:** an initiative inside a repository, named by a label. Most repositories have one, and then you never name it.
- **Iteration:** the stories, and the spikes that clear their way, that came out of a planning game.
- **Story:** one deliverable behaviour, with acceptance criteria and points.
- **Spike:** a time-boxed experiment that answers stated uncertainties and ends with findings.
- **Bug:** a defect, with its evidence and, at the end, its root cause.
- **Number:** names an item (a story, a spike or a bug) in the whole project, whatever its iteration. The server gives it at creation. Iterations have numbers of their own.

## A new project

When `read_backlog` answers that there is no project, another machine may have the records, and a project created here would start a second backlog beside them. With a `remote` configured, the server has looked there, or says why it could not: do what its refusal says. When the refusal names a `config.toml`, a `remote` is missing in it: look, with no question, for stories or a backlog named in the history of the code, merges included, and in its documents. Then ask the user, in one question that says what you found, whether they already use xp for this project elsewhere and, if so, what the address of the repository of the records is and whether you may write it in that file. Never guess an address, and list their private repositories only if they agree.

- **The records exist:** create no project. A `remote` gets every project of its folder of records, which is two levels above the one that the refusal names, so look there before you write. With no other project in it, or with the user's yes to sending those too, which you name, write `remote = "<address>"` above the tables of that file, or in the entry of this project when it has one. Otherwise, or when there is already a `remote` above the tables, give this project a new folder and a remote of its own, in its entry, as [Configuration](https://github.com/br-arruda/xp-mcp-server#configuration) shows, with the label that it has elsewhere, which you ask the user. Keep the rest of the file, and write nothing in it without the user's yes. Then call `read_backlog` again, which brings the records. When they have no remote yet, or do not come, follow [Two machines](https://github.com/br-arruda/xp-mcp-server#two-machines) of the README.
- **There are none:** ask the user for a short label for the initiative and call `create_project`. On a new machine it first answers which programs it found: ask the user whether they are right, and give them in `programs` only with their yes.

When there is more than one project, the refusal lists them: ask which, and pass `project` in every call from then on. Never pick one yourself.

After creating a project, before any other decision, follow "Whether the project uses ADRs, and how" in [decisions.md](decisions.md): the repository may already have the answer.

**`setup_notices`** in an answer says that the repository of the records was just created. Tell the user that `xp setup` prepares it to keep secrets out and the markdown in order, and ask whether they want it. With their yes, run `xp setup`, which also prints what its hooks do and download: show that, and run `xp setup --only hooks --accept-hooks` only after a yes to it, or `xp setup --only hooks --decline-hooks` after a no. Never accept for them.

**`model_notices`** in an answer, or a refusal that says that the records are of a later model, means that another machine raised them with a later `xp`, and this one only reads them. Tell the user which `xp` to install, and change nothing until then.

**Files at the root of the records that are not the ones that the user accepted** refuse every write: one is new, changed or gone, by another host or by hand, and the hooks would run with it on this machine. Run `xp setup --only hooks`, which leaves the skill as it is, show the user what it says that changed, and ask. Run `xp setup --only hooks --accept-hooks` only with their yes to that, or `xp setup --only hooks --decline-hooks` with their no, which leaves `xp` writing with no hooks.

**A refusal of the hooks** names the file, the line and the rule. Take the secret out of what you were writing, tell the user, and never work around it, as by splitting or encoding it. Only when the user says that it is no secret, write `gitleaks:allow` in that line.

## Reading

- `read_backlog` says what to do: `next`, the number of the item to take, and for each open iteration its items under `in_progress`, `ready`, `blocked` and `waiting`, in the order in which they are to be done, the bugs first. `needs` has what an item waits for. With no `next`, nothing can be taken now: say why. `waiting_validations` counts the criteria that only the user can validate; `criteria: client` lists them, and `all` every criterion not met.
- `read_item` brings the fields and the needed sections of one item, with its `version`. Read only the item you will work on.
- `read_iteration` brings one iteration with all its items, done and discarded included, and `tracks`, what goes in sequence and what can go in parallel. `proposals` is what to think about in the priorities and the dependencies: nothing is wrong, and a change needs the yes of the user. There are none until every file of the project can be read whole.
- `read_iterations` lists every iteration, open and closed, with how many items each has in each status.
- `read_text` brings all the text of an item or an iteration (`type: iteration`), the sections again included. Read it only for the other prose, such as notes or a review, or to replace the text.
- `read_settings` answers where the artifacts live and the language of the records; see below.

Anyone may change a record at any time: read it again before relying on it.

**`program_notices`** in an answer, or a refusal that names a program that is gone, has either the command that confirms the path, to run only with the user's yes, or the two versions of the server, to tell the user before restarting the assistant.

**`problems`** in an answer names a file, a line and what to correct: somebody edited it by hand. Tell the user. These files you correct with your own file tools, when what was meant is clear or the user says it; until then a file that cannot be read whole waits, and the others work as usual. An open item in a closed iteration can also be corrected with the tools, as its problem says. `xp check` lists them all.

## Versions

A tool that changes an item, a text or the settings takes the `version` of your last read, and answers the next one. When the record changed since, nothing is written and the refusal carries it as it is now. Merge your change into that content and call again with its version; your old content with the new version erases the other change. When the two contradict each other, ask the user.

## Writing

- **Creating.** `create_iteration`, then `create_story`, `create_spike` and `create_bug`. Each acceptance criterion is an item of a list, and gets a box. One that only the user can validate starts with `(client)`. `tags` is a list of words to find the item by, as labels on GitHub; `theme` is one value.
- **Order.** It comes from the status, `priority` (`high`, `normal`, `low`) and `depends_on`, the numbers of what has to be done before, in any iteration. Propose a priority with its reason; set or change one only with the user's yes.
- **A spike needs an iteration:** the one being planned, or the open one it serves. With none, as for one of the vision or of a refinement, use or create one titled `Exploration`, which is never closed.
- **A spike has a folder,** where its `path` is. Its report is the text of the spike. Its code goes where the setting `spikes` says, with your own file tools. With `local`, the default, beside that file: the next write commits and sends it, so its `.gitignore` comes first ([spike.md](spike.md)). With `repository`, in a folder of the spike inside the path of the setting (`spikes/K074/`), in a branch: give `code`, such as `spike/probe@1a2b3c4`, when you conclude the spike or with `change_item` while it is open.
- **Where the code of a spike is:** `code` of `read_item`. Tell the user the branch and the commit too, never the folder alone.
- **Editing.** `change_item`, with only what changes. A section, `depends_on` and `tags` are replaced whole. An empty value, or 0 points, takes a field away. Correct an item this way instead of discarding it.
- **Moving.** `change_item_iteration` takes a pending item to another open iteration.
- **Starting.** `change_item_status` to `in_progress`, with `by` saying who you are. The server adds the machine. Tell the user what a `warning` says.
- **Resuming.** When the user asked for an item in progress, or the conversation shows that it is yours, go on without changing the status. Otherwise the refusal says who has it: tell the user, and take another item. Use `take_over` only with their yes to taking over that item.
- **Deciding.** As soon as you decide, before you go on, write it with `change_item`, in `decisions`; never leave it for `done`. Worth it is what the user chose or has to know, an alternative that was refused, or what would surprise who comes later, not what the criteria or the code already say. One that governs the code is also recorded there ([decisions.md](decisions.md)).
- **Marking a criterion.** `change_item` with `met`, its place from 1, as soon as you verified it: one by one, never all at the end. `not_met` undoes it. Mark one of `(client)` only when the user, whom you ask, says that they validated it, with the day in `validated_on`. Take out one that will not be met, with the reason in `decisions`.
- **Finishing.** `done`, with the `result`, when every criterion is marked. A spike and a bug have `findings` too.
- **Giving up.** `discarded`, with `reason`. Stopping: back to `pending`.
- **Blocking.** An item that waits for something outside the backlog (a person, a machine, a service), in progress too: `change_item` with `blocked`, the reason. What waits for another item has `depends_on`. An empty `blocked` takes it away, with the user's yes; so does the end of the item.
- **Renaming an iteration.** `change_iteration` with the new `title`, while it is open.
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

## Records on more than one machine

With a remote, the server sends each write and brings what is new by itself; without network, it waits. An answer tells you what matters, and you tell the user:

- **`already_started`:** another machine started the item before yours, or concluded it. Your start was lost: **stop the work on it**, say who has it, and let the user decide.
- **`remote.waiting`:** commits that wait here, and why. The work goes on; nothing is lost.
- **`remote.renumbered`:** another machine had created the same number, so your record has a new one. Use it from now on. `depends_on` follows by itself; a number in prose, in a commit or in a branch does not. Nor does the folder of the code of a spike in the repository of the code: give it in `code`, as `spike/probe@1a2b3c4:spikes/K074`.
- **A conflict:** the notice says to run `xp sync`. Call `sync_records`: it opens a merge and answers `conflicts`, the files, each with both versions between `<<<<<<< this host` and `>>>>>>> another host`. Show the user what each side says and ask which stays, unless one plainly holds the other. Leave in the file only what was chosen, with no marks, and call `sync_records` again: it concludes the merge, or says what is left. No record is written meanwhile.
- **A remote that was rewritten:** the notice has the choices, as git commands. They are the user's.

## What the server refuses

Besides what is above:

- A change of an item that is done or discarded.
- Moving an item in progress; anything created in, or moved to, a closed iteration.
- A write over a file with a problem or a change by hand that cannot be committed, or while a git merge is open in the records.

Never recreate a refused record, nor edit its file, to get past a rule.

**A deleted item** cannot be read or changed by any tool. When the server says that a number is of one, tell the user, who recovers it with `xp recover`. Do not create it again, and do not use the command line to delete or recover unless the user asks for that item in so many words.

## What stays in files of the code

You write these yourself, because someone with only the clone needs them. `read_settings` answers where each one lives, in `storage`:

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
