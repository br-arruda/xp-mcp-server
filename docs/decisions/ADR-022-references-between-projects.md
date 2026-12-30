# ADR-022 — References between projects

**Date:** 2026-12-29

**Status:** Accepted — extends ADR-004 and ADR-007.

## Context

xp keeps the work of each project, its stories, spikes and bugs, apart from the one of the others, with its own numbers (ADR-007). The work does not stay apart. A story of a shop waits for a queue that the project of the infrastructure has to create, and whoever is going to change a repository wants to know what other projects already have about it. Until now an item could only tell it in prose, as "see 42 of infra", which no program follows. The owner does not want a copy of an item in a second project, nor a record made only to point at another. They want a person or an AI assistant to find out, when they need it, what exists outside their project about what they are going to do.

The records are markdown files that a person opens in any editor and on the page of a git host (ADR-004), and many projects are in the same repository of records.

The question is: **how does an item refer to one of another project, so that it is found from both sides?**

## Alternatives considered

**An item in each project,** a second one that stands for the first. Each backlog is complete by itself. Rejected by the owner: the two have to be kept equal, and a number is spent on an item that is no work.

**A link written on both sides.** xp writes in the cited item a section with what cites it. It is the only way back that is seen in every editor and on the page of the host with no tool. Rejected: each citation writes in the file of another project, so a project is no longer the limit of what its agent writes, and two machines that cite the same item change the same lines.

**A wikilink,** `[[...]]`, as some editors of notes have. They follow it, and show what cites a file. Rejected: GitHub shows it as plain text, GitLab reads it only in its wikis, and the editors do not all resolve in the same way a file name that exists in two projects.

**A name alone,** `infra#42`. It never breaks, and is found by any search. Rejected as the whole answer: no editor and no host follows it.

**A name, a link that xp writes from it, and a way back that is computed.** **Chosen,** because the name is what a person says and what a search finds, the link is what an editor and a host follow, and nothing is written in the project of another.

## Decision

**The name is the truth.** An item of another project is `infra#42`: the label of its project and its number. In the fields only the name is written, also in `depends_on`, beside the plain numbers of the own project: `depends_on: [41, infra#42]`. An item that depends on one of another project waits for it as it waits for any other (ADR-016).

**In the text the name is also a link.** Where a text that is given to xp has the name of an item that exists, xp writes a relative link whose text is that name, `[infra#42](../../../infra/infra/stories/S042.md)`. It was tried in vim, in helix and with a language server of markdown, and each opened the file of the other project; [GitHub](https://docs.github.com/en/get-started/writing-on-github/getting-started-with-writing-and-formatting-on-github/basic-writing-and-formatting-syntax#relative-links) and [GitLab](https://docs.gitlab.com/user/markdown/) document that they follow such a link, and no page of theirs was tried. A name inside code, or inside a link that is already there, is left alone, and so is one whose label is of no project. xp does not go looking for names in what a person wrote by hand (ADR-004): there the name stays as it is, and still counts as a citation. The link does not break when the item is planned, because a file never moves (ADR-004). When an item gets another number, which happens only when two machines created the same one (ADR-011), xp writes the names and the links again as it already corrects the dependencies, also in the items of the other projects.

**The way back is computed, and never written.** `xp show` says what cites the item from outside its project, with the path of each file. xp finds it by reading the other projects in that moment, and there is no index. In an editor it is a search for `infra#42`, or what a language server answers from the title.

**The backlog says that there is more, and shows it when asked.** `xp backlog` stays as it is, and only says how many related items other projects have, and names the flag. With `-r` (`--related`) each comes below the item that cites it, with a column of the project. `--repository` keeps only the items that touch one repository, and with `-A`, which shows all the projects (ADR-007), it answers what there is about that repository. The search reaches the other projects with `-A`. The tool of the server that reads the backlog has the same parameters. What comes from another project is shown, and is never the next item to take.

### What is open to an agent outside its project

**It reads.** Every project of the same repository of records may be read by the others.

**It writes one thing: a new item in the backlog of another project,** pending, in no iteration, whose origin says who asked. That project plans it, or discards it. An agent never changes an item of another project, nor starts or concludes it, nor takes it to an iteration. Its own project is the one that its session was started for. The agent that conducts a project may start others in the worktrees of another repository, and all of them go on writing in that one project (ADR-006).

**A reserved project is not shown outside itself.** The user marks it in its settings. What it has does not appear in the backlog, in the lists or in the search of another project, nor with `-A`, and neither does its name. An item that is cited by a reserved project does not say so, not even as a number of citations that were left out. Another project cannot cite an item of it: the refusal is the same as for a project that does not exist. The reserved project itself reads and cites the others as any other does. It opens to whoever names it, with `-p`, the variable or the default of the folder, since that is how its own agents work, and in a repository that it has in its list its label is still among the ones to choose from, because to leave it out would make xp take another project for the only one. A new project that asks for its label is refused, which also tells that it exists. This keeps an agent from finding it by accident, and protects no secret: the files are in the same folder, and the owner accepted that. What has to be out of reach goes to a repository of records of its own (ADR-002).

## Consequences

- On 2026-12-29 all of this is decided and not built. It comes after the new places of the files (ADR-004), without which each link would break when an item is planned, and after the projects with no repository or with several (ADR-007).
- Nobody has to keep two items equal, and a citation costs no record.
- The way back costs the reading of every project, at each `xp show` and at each backlog that counts the related items.
- A project whose records are in another repository of records cannot cite or be cited: no relative link leads from one to the other on the page of a host.
- An item may wait for a project that its agent cannot change. All that the agent can do is to say it, or to ask there with a new item.
- Two items of different projects may wait for each other, and each project alone sees nothing wrong. xp points it out only where it reads both.
- An address such as `acme/shop#42`, which on GitHub is an issue, is not a citation: a name counts only when a label begins it.
- The names in the fields and the mark of a reserved project are new in the records, so they come with a model of their own number (ADR-021), after the one of the new places of the files (ADR-004). An xp that is older than the mark does not know that a project is reserved, and shows it with `-A`.

### Left open

The owner did not decide these. Each says what holds until they do.

- **Who keeps an agent in its project.** The skill and the contract say it, and xp does not refuse, since a call may name any project and the answer says which. The server could refuse a change outside the project that the session was started for, and leave it to the command line, which is how the deletion of a record is kept from an assistant (ADR-015).
- **What a reserved project hides.** It is all that is said above, its name included. It could show its name and hide only what it has, so that a citation of it is told as reserved.
- **A label that two projects have.** The short name is refused when it is written, and the citation has the whole path, `acme/shop/infra#42`. When a second project of the same label arrives from another machine, the short names that were already written are shown as something to correct, and xp does not choose.
- **The citations inside a project.** A number such as "see 66" is still only text (ADR-004). It could become a link in the same way.
