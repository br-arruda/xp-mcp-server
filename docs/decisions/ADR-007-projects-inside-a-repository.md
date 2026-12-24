# ADR-007 — Projects inside a repository

**Date:** 2026-12-13

**Status:** Accepted — extends ADR-004 and ADR-006. Last revised on 2026-12-23 ([revisions](#revisions)).

## Context

xp finds the records of the work by the repository of the code (ADR-006), and at first took the repository and the project for the same thing. They are not. A repository may hold several products, whose backlogs would mix, and in any repository one initiative ends and another begins. The owner defined a project as an initiative with a life cycle, and asked for the ones of a repository to be kept apart. Several assistants may be at work in the same repository at once, each in its own project.

The question is: **what tells the projects of one repository apart?**

## Alternatives considered

**A mark in each record,** with all the projects of the repository together. There is one backlog, and only what is shown would be separate. Rejected by the owner, who wanted them physically apart.

**The place where one works,** a subfolder or a worktree. Nobody has to say anything. Rejected: the session may enter the worktree after the server has started, which then does not see it (ADR-006), and two projects may share one worktree. It may still come as a shortcut.

**A current project, kept by xp and changed by a command.** One says it once. Rejected: two assistants in two projects of the same repository would change each other's. A list of the projects in a small file of the repository of the code had a like fault: every project would write in it.

**A name, said when it is needed.** Each project has a folder of its own among the records, and its name goes in the command. **Chosen,** because it depends neither on where one is nor on what another did before.

## Decision

A project is a folder with its own label, its own numbers and its own settings, `<organization>/<repository>/<project>/`. The projects that exist are the folders that are there, so there is no list to keep.

**The label is asked only when there is a doubt.** With one project in the repository, it is that one. With more than one, a command that names none is refused, and the refusal lists them. xp never picks one by itself, because writing in the wrong backlog is worse than asking.

**A project sees only its own records.** No command shows two at once. Its settings, as where its decisions live and the language of its records, are its own too, though two projects may point to the same folder of decisions.

## Consequences

- With a second project in the repository, every command and every call about the records of one of them needs the label.
- A label is the name of a folder and a word of the command line, so it cannot be a name that Windows refuses, nor a word of the commands (ADR-009).
- The projects of one repository of records share its lock, its history and its remote. One that needs its own gets a folder apart in the file of the machine (ADR-002).
- Closing a project, and reading one from another with an authorization, were decided with this and are not built. Until then a finished project still counts as one more.

## Revisions

- **2026-12-16:** a project is a folder with a `project.md`; before, it was a file of a database.
- **2026-12-22:** a label is a name that Windows can have.
- **2026-12-23:** the text is led by the question that it answers.
