# Project contract

> Active rules every agent must follow.

## Business

- **Never guess the project. It is the one that the command or the call names, then the one of the variable `XP_PROJECT`, then the default of the folder, which `xp use` sets, or the creation of a project there, by the command line or by the server, and then the only one that has the repository, by its settings or by its items that are not deleted. With none of these, refuse and list them; and when the variable or the default names a project that is not there, refuse and say what to run, never falling back to another. The default keeps the organization with the project, comes before the `origin` to say the organization, and a command that names another organization passes over it. Refuse to create a project in a checkout of another organization. The default of a clone is of its folder and of the repository, organization and name, that its `origin` names; the one of a worktree is of its folder and of the second in which git made it. Refuse a default, and say what to run, when the checkout in the folder is not the one it is of, is of the other kind, or when its file does not say which. A command that writes is of one project, but the one that renames a project, which also writes in the ones that cite it; the exchange is of the whole organization.** _Source: owner's decisions 2026-12-29, 2026-12-30 and 2026-12-31; ADR-006-finding-the-repository, ADR-007-projects-inside-a-repository, ADR-011-exchange-between-hosts_
- **Only the pilot project is modified by the migration; the other projects used as reference are read-only.** _Source: owner's decision 2026-12-13_
- **Every tool that changes what an item says, or its status, requires the version the caller read, and with a stale one changes nothing and answers the current item; a command that edits or changes the status follows the same rule, reading the version itself. Moving to another iteration or to the backlog, deleting and recovering take no version, nor does adding to the end of a text, which is refused when it would change a section of the item.** _Source: owner's decisions 2026-12-14 and 2026-12-27; ADR-004-records-as-files-in-git_
- **Never start an item that another has in progress without `take_over`, and give it only with the yes of the person.** _Source: ADR-011-exchange-between-hosts_
- **Never mark as met an acceptance criterion that only the person can validate, one that starts with `(client)`, without their word that they validated it and the day on which they did.** _Source: ADR-015-the-rules-of-the-method_

## Infra

- **Never create a version tag by hand: the release job creates it on `master` from the commits since the last one, and publishes the release.** _Source: owner's decision 2026-12-15; ADR-010-releases_

## Integrations

- **Call a program only through `internal/program`, by the full path that the person confirmed, and never change that path without their yes; in the `config.toml` of the host, write nothing but the tables `[programs]` and `[hooks]`. There are two exceptions. One is `tmux info`, which `lipgloss`, the library of the forms and of the style, runs with the `tmux` of the `PATH` as the program starts, when its output is a terminal inside tmux and `COLORTERM` does not say `truecolor`: the library has no way to turn it off, and it only asks how many colors the terminal has. The other is the file at the path that the server itself was started by, with its links kept, when the `PATH` finds this same binary by the name it was called by, and otherwise the binary the server really is, so that a shim does not hide a new release: the server runs it with `--version` once the file changes, to say that the assistant must restart; it is xp itself, and only its version is asked.** _Source: ADR-014-the-programs-that-xp-calls, ADR-002-storage-configuration; refinement 118 for the path that started the server; story 157 for the binary behind a shim_
- **xp uses the network only through `git`, and only to reach the remote that the `config.toml` of the host gives; it talks to no other service. The one exception is `pre-commit`, which `xp setup` calls to download the hooks, only with the yes of the person on that machine.** _Source: ADR-003-single-local-program-in-go, ADR-011-exchange-between-hosts, ADR-012-checking-what-enters-the-records_
- **Never accept the hooks of the records for the person: no tool of the server runs `xp setup`, and an assistant gives `--accept-hooks` only with their yes.** _Source: ADR-012-checking-what-enters-the-records_
- **Never run a hook with a file that the person did not accept on that host: what comes from another host, or was changed by hand, runs nothing until they see it.** _Source: owner's decision 2026-12-17; ADR-012-checking-what-enters-the-records_
- **A write never fails because of the network: what could not be sent waits, and the answer says so.** _Source: ADR-011-exchange-between-hosts_
- **Never use the network while holding the lock of the records.** _Source: ADR-008-writing-the-records, ADR-011-exchange-between-hosts_
- **Never choose in silence between what two hosts changed differently: it is a conflict, for a person to solve in the files. The exceptions are the tags of an item, which keep what either host added and neither took out, the dates that xp writes, and where the work stands: a conclusion stays over a start, and a start over a return to pending.** _Source: ADR-011-exchange-between-hosts_
- **Never join with, nor force a push over, a remote whose history was rewritten; refuse, and say what the person can choose.** _Source: ADR-011-exchange-between-hosts_

## Architecture

- **Take the type and the number of a record from its path alone, and never write them in the file; take the iteration of an item from its field alone, and never from the path.** _Source: owner's decision 2026-12-30; ADR-004-records-as-files-in-git_
- **xp reads the fields and the sections an item needs; it keeps every other heading and text of a record as it is, and gives it no meaning.** _Source: ADR-004-records-as-files-in-git_
- **Never write records of a later model than the one this xp knows: refuse every write, by the command line and by the server, and every join of what waits here with them, and keep reading them with a warning. Raise the model only in the commit of the write that first uses what came with it, never at the install, and keep the later one in a join; no write of xp raises one that changes how every record is written, for xp has no code that reads the form of before, and refuses every read and every write of records of such an earlier model, saying what passes them.** _Source: owner's decisions 2026-12-20 (refinement 118) and 2026-12-30; ADR-021-machines-with-different-versions_
- **Remove at once a command, a flag or a tool of the server that goes away, with no version in between and no warning. A field of the records changes only with a new model, and never loses what a person wrote.** _Source: owner's decision 2026-12-23; ADR-020-what-goes-away_
- **The version of the model of the records is apart from the numbering of the releases: a change of how the releases are numbered changes no model, and the model names a release only as the one that raised it.** _Source: owner's decision 2026-12-20 (refinement 118); ADR-021-machines-with-different-versions_
- **Every write of the records is one commit, under the lock, with only the paths it changed.** _Source: ADR-008-writing-the-records_
- **Nothing done by hand is overwritten with no commit: right before a write, ask git about the very paths it touches, and refuse when one has a change that was not committed.** _Source: ADR-008-writing-the-records_
- **A file that cannot be read whole hides no other: show what could be read, and say the file, the line and what to correct.** _Source: ADR-004-records-as-files-in-git_
- **What contradicts in files that can be read is shown as a problem too, but refuses no write and holds back no commit: the write may be what corrects it.** _Source: ADR-008-writing-the-records_
- **The server never writes files of the repository of the code, but for the first `README.md` in the folder of work of a project created outside a checkout, never over one that is there. It reads there only the project document, the decisions and the contract, saying from which folder and branch; for a destination inside it, it returns a path relative to its root.** _Source: owner's decision 2026-12-30; ADR-006-finding-the-repository, ADR-007-projects-inside-a-repository_

## Convention

- **Write everything in this repository in English: code, names, messages, tool descriptions, comments, documentation, records and commit messages.** _Source: owner's decision 2026-12-13; ADR-005-record-language-setting_
- **Do not write a comment that explains what the code does or how it does it; comment only the reason, and only when it cannot be easily derived from the code.** _Source: owner's decision 2026-12-13_
- **Bring an open decision to the person only after investigating it, with its alternatives, what each costs and one recommended; never ask a question with no alternatives.** _Source: owner's decision 2026-12-29_
- **Write every commit message and every pull request title as a Conventional Commit, `<type>[(scope)]: <description>`, with one of the types `build`, `chore`, `ci`, `docs`, `feat`, `fix`, `perf`, `refactor`, `revert`, `style`, `test` or `spike`. The scope is optional, and the description states the intent of the change. A merge commit keeps the message git or GitHub gives it, and a `fixup!`, `squash!` or `amend!` commit is squashed before the push.** _Source: owner's decision 2026-12-14: merges are made without squash, so every commit of a branch lands on `master` as it is_
- **Write every script of the project, and every task of `mise.toml`, in nushell.** _Source: owner's decision 2026-12-21; ADR-019-the-language-of-the-scripts_
- **In markdown, write a paragraph, and the text of an item of a list, in one line, with no line break inside it but one that is meant to be shown.** _Source: story 213_
- **Write an ADR around one question, in the form that ADR-013 gives, and leave how the chosen way works to the code and its tests; only a subject that took much investigation, trial and fine adjustment has a document in `docs/design/`.** _Source: owner's decision 2026-12-23; ADR-013-recording-decisions_
- **An ADR tells what is decided and why, and its revisions say in one dated line each what the decision became. The story of what there was before, the way to pass from it, what is built so far and what is still to decide are of the backlog, never of an ADR.** _Source: owner's decision 2026-12-30_

## Quality

- **A change reaches `master` only through a pull request whose jobs `check`, `SonarQube`, `Windows` and `macOS` passed in GitHub Actions, and by a merge commit.** _Source: owner's decision 2026-12-15, 2026-12-21 for `Windows` and `macOS`; ADR-017-what-a-change-passes_

- **Try xp only by a test of Go, whose home the tests make up, and never by a script that calls the installed `xp` nor by the server of the session. The one exception is `xp-dev`, in the home of trial that `mise run install-dev` makes inside the clone.** _Source: owner's decision 2026-12-26, 2026-12-27_

## Security

- **Never cite the name, a link or a path of a private project in anything that goes to git or GitHub (files, tests, sample data, commit messages, PRs); use neutral terms and numbers only.** _Source: owner's decision 2026-12-13; this repository is public_

- **Never write a token, or the address of a server of the owner's own, in a versioned file.** _Source: owner's decision 2026-12-14: the repository is public and the servers are their own_

- **Never show a credential: take it out of the address of any remote, of the code or of the records, and of what git says about it, in every message and answer.** _Source: ADR-006-finding-the-repository, ADR-011-exchange-between-hosts_

- **In a workflow, pin every action by the full commit of a released version, give each job only the permission it needs, and hand a secret to the one step that uses it. Never run the code of a pull request with secrets or with permission to write.** _Source: ADR-010-releases, ADR-017-what-a-change-passes: the workflows sign in to Sonar and write releases, in a public repository_

- **`xp setup` replaces only a real skill folder that holds its own mark; anything else at the destination or at the link, of the skill or of a small skill beside it, is refused, and neither the skills nor their agents are written. The records are a part apart, still set up.** _Source: owner's decision 2026-12-15: it must never conflict with a skill the person already has; ADR-018-the-skill-comes-with-the-program_

- **No tool of the MCP server deletes or recovers a record, nor answers the content of a deleted one; only the command line does.** _Source: owner's decision 2026-12-14: an assistant must not be able to take a record out of sight; ADR-015-the-rules-of-the-method_

- **Never open another process to read its memory; only what the system publishes about it, such as its name, is read.** _Source: owner's decision 2026-12-22; ADR-008-writing-the-records_

- **In the browser of the person, use only the tab that they gave: never list, read or open another.** _Source: owner's decision 2026-12-29_

## Revoked
