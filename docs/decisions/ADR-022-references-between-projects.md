# ADR-022 — References between projects

**Date:** 2026-12-29

**Status:** Accepted — extends ADR-004 and ADR-007. Nothing of it is built yet ([what holds until then](#consequences)). Last revised on 2026-12-29 ([revisions](#revisions)).

## Context

xp keeps the work of each project, its stories, spikes and bugs, apart from the one of the others, with its own numbers (ADR-007). The work does not stay apart. A story of a shop waits for a queue that the project of the infrastructure has to create, and whoever is going to change a repository wants to know what other projects already have about it. Until now an item could only tell it in prose, as "see 42 of infra", which no program follows. The owner does not want a copy of an item in a second project, nor a record made only to point at another. They want a person or an AI assistant to find out, when they need it, what exists outside their project about what they are going to do.

The records are markdown files that a person opens in any editor and on the page of a git host (ADR-004), and many projects are in the same repository of records.

The question is: **how does an item refer to one of another project, so that it is found from both sides?**

## Alternatives considered

**An item in each project,** a second one that stands for the first. Each backlog is complete by itself. Rejected by the owner: the two have to be kept equal, and a number is spent on an item that is no work.

**A link written on both sides.** xp writes in the cited item a section with what cites it. It is the only way back that is seen in every editor and on the page of the host with no tool. Rejected: each citation writes in the file of another project, so a project is no longer the limit of what its assistant writes, and two machines that cite the same item change the same lines.

**A wikilink,** `[[...]]`, as some editors of notes have. They follow it, and show what cites a file. Rejected: GitHub shows it as plain text, GitLab reads it only in its wikis, and the editors do not all resolve in the same way a file name that exists in two projects.

**A name alone,** `infra#42`. It never breaks, and is found by any search. Rejected as the whole answer: no editor and no host follows it.

**A name, a link that xp writes from it, and a way back that is computed.** **Chosen,** because the name is what a person says and what a search finds, the link is what an editor and a host follow, and nothing is written in the project of another.

## Decision

**The name is the truth.** An item of another project is `infra#42`: the label of its project and its number. In the fields only the name is written, also in `depends_on`, beside the plain numbers of the own project: `depends_on: [41, infra#42]`. An item that depends on one of another project waits for it as it waits for any other (ADR-016).

**In the text the name is also a link.** Where a text that is given to xp has the name of an item that exists, xp writes a link whose text is that name: `[infra#42](../../../infra/infra/stories/S042.md)`. The path is relative, from the file that cites. In this one, the story is in `acme/shop/shop/stories/`, for the organization `acme`, the repository `shop` and its project `shop`: the three `../` go up to `acme/`, and from there the path goes down to the project `infra` of the repository `infra`. It was tried in vim, in helix and with a language server of markdown, the program that tells an editor where a link leads, and each opened the file of the other project; [GitHub](https://docs.github.com/en/get-started/writing-on-github/getting-started-with-writing-and-formatting-on-github/basic-writing-and-formatting-syntax#relative-links) and [GitLab](https://docs.gitlab.com/user/markdown/) document that they follow such a link, and no page of theirs was tried. A name inside code, or inside a link that is already there, is left alone.

**What is not the name of a project is not a citation.** What comes before the `#` has to be the label of a project of these records, or the whole path of its folder, which is used when two projects have the same label: `acme/shop/infra#42`, or `projects/tickets#42` for one created with no repository. So `acme/shop#42`, by which GitHub names an issue of a repository, stays as text, for `acme/shop` is the folder of a repository and not of a project. `projects/tickets#42` looks like it, and is still a citation, because xp accepts no organization called `projects` (ADR-007). Nor is a number alone one: inside a project, "see 66" stays plain text (ADR-004).

**A name that comes to mean two projects is corrected by a person.** Two machines, working apart, may create projects with the same label. xp then shows the citations already written with the short name as something to correct, and does not choose which project they mean.

**The link follows the item.** It does not break when the item is planned, because its file does not move (ADR-004). An item gets another number only when two machines created the same one (ADR-011). xp then corrects the fields and the links that it wrote, in this project and in the others, as it already corrects the dependencies.

**The way back is computed, and never written.** `xp show` says what cites the item from outside its project, with the path of each file. xp finds it by reading the other projects in that moment, and there is no index. In an editor it is a search for `infra#42`, or what a language server answers when it is asked, on the title of the item, what refers to it.

**The backlog says that there is more, and shows it when asked.** `xp backlog` stays as it is, and only says how many related items other projects have, and names the flag. With `-r` (`--related`) each comes below the item that cites it, with a column of the project. `--repository` keeps only the items that touch one repository, and with `-A`, which shows all the projects (ADR-007), it answers what there is about that repository. The search reaches the other projects with `-A`. The tool of the server that reads the backlog has the same parameters. What comes from another project is shown, and is never the next item to take.

### What an assistant may do outside its project

The project of an assistant is the one that its session is about (ADR-007). It may start others, its subagents, in the worktrees of another repository, and all of them go on writing in that one project.

**It reads.** Every project of the same repository of records may be read by the others.

**It writes one thing: a new item in the backlog of another project,** pending, in no iteration, whose origin says which project asked, or only "a reserved project" when it is one of those. That project plans it, or discards it. An assistant never changes an item of another project, nor starts or concludes it, nor takes it to an iteration.

**A reserved project is not shown outside itself.** The user marks it in its settings. The backlog, the lists and the search of another project have nothing of it, also with `-A`, and it cannot be cited from there. The reserved project itself reads and cites the others as any other does, and may leave a new item in them. This keeps an assistant from finding it by accident, and protects no secret: the files are in the same folder, and the owner accepted that. What has to be out of reach goes to a repository of records of its own (ADR-002).

**It is reached by its name,** with `-p`, by the variable or by the default of the folder, as any other (ADR-007), since that is how its own assistants work.

**Its name is seen in two places only.** One is among the projects to choose from in a repository of its list, because without it xp would take another for the only one. The other is the refusal of a new project with the same label. An item that it cites does not say so, not even that something was left out, and to cite it from outside is refused as if it did not exist.

## Consequences

- On 2026-12-29 all of this is decided and not built. Until it is, an item cites one of another project only in prose, its dependencies are of its own project, `-A` shows every project of the repository, and none is reserved. It comes after the new places of the files (ADR-004), without which each link would break when an item is planned, and after the projects with no repository or with several (ADR-007).
- Nobody has to keep two items equal, and a citation costs no record.
- The way back costs the reading of every project, at each `xp show` and at each backlog that counts the related items.
- A project whose records are in another repository of records cannot cite or be cited: no relative link leads from one to the other on the page of a host.
- An item may wait for a project that its assistant cannot change. All that the assistant can do is to say it, or to ask there with a new item.
- Two items of different projects may wait for each other, and each project alone sees nothing wrong. xp points it out only where it reads both.
- The [contract](../contract.md) gets new rules with the release that brings this, in the same change as the code: that an assistant writes in another project only a new pending item, with its origin; that a reserved project is shown to no other; and that what cites an item is never written in it.
- The names in the fields and the mark of a reserved project are new in the records, so they raise their model, the number that says what the records may hold (ADR-021). An xp that is older than the mark does not know that a project is reserved, and shows it with `-A`.

### Left open

The owner did not decide these. Each says what holds until they do, chosen as what guesses or shows least.

- **Who keeps an assistant in its project.** The skill and the contract say it, and xp does not refuse, since a call may name the project and the answer says which. The server could refuse a change outside the project of the session, and leave it to the command line, as it does with the deletion of a record (ADR-015).
- **A name that a person writes by hand, with no link.** It is only text, as "see 66" is: it does not count as a citation, and xp does not correct it. It could count, and be found from the other side, or be corrected too when a number changes.

## Revisions

- **2026-12-29:** the owner decided, on the day of the record, most of what it left open: how a reserved project is reached, where its name is seen and what it may leave in another project; what happens to a short name that comes to mean two projects; and that a number inside a project stays plain text.
