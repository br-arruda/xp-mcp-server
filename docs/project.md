# xp-mcp-server

This document holds the vision and the architecture of the project. The rules every agent follows are in [`contract.md`](contract.md), and the decisions are in [`decisions/`](decisions/).

**Not all that is here is built.** This document tells what was decided until 2026-12-30 as it will be. The default project is built (ADR-007). To come, in this order, are the records of each organization in a repository of their own, with the folders of the projects and of the items and the iterations by type (ADR-002, ADR-004), the projects with no repository and then with several (ADR-007), and last the references between projects (ADR-022). Until then an item is in the folder of its iteration, or in `backlog/`, and a project is inside one repository, with its records in `<organization>/<repository>/<project>/` of the one repository that has the records of all the organizations. The settings of a project may still say that the code of its spikes is in the repository of the code (ADR-002).

# Vocabulary

- **Repository:** a git repository of code, identified by its `origin`. A project may touch none, one or several.
- **Records:** the projects, iterations, stories, spikes and bugs, one markdown file each, in a git repository of their own for each organization, outside the checkout.
- **Organization:** whose the work is, as the `origin` of a repository names it, such as `acme` in `acme/shop`. Its records have their own remote, and nothing in them refers to the ones of another. `-o` or the variable `XP_ORGANIZATION` says it too, and outside a checkout there is a default one of the machine.
- **Host:** a machine where xp runs. Several may have the same records, through a **remote**.
- **Project:** an initiative with a life cycle, with its own records and a list of the repositories that it touches: none, one or several. A repository may be in several projects, at the same time or in sequence.
- **Default project:** the one that a folder is about, as `xp use` said it on that machine for the clone or the worktree that is there.
- **Reserved project:** one that the others do not see.
- **Iteration:** the set of deliverable stories, and the spikes that clear their way, that comes out of a planning game.
- **Story:** one deliverable behaviour, with acceptance criteria and points.
- **Spike:** a time-boxed experiment that answers stated uncertainties and ends with findings. It is an item next to the stories, and not a kind of story.
- **Bug:** a defect, with its **evidence** (what was seen, where, and what was expected), which ends with its **root cause**, apart from the symptom. It is an item too, and in an iteration comes before the others that are not insane.
- **Decisions and result:** what an item has in two sections of its own when it is done: what was decided on the way, with the reason, and what came out.
- **Item:** a story, a spike or a bug, in an iteration or in the backlog.
- **Backlog:** the items of a project that are in no iteration yet. The command and the tool of that name show also what is open in the iterations.
- **Number:** what names an item in the whole project, whatever its iteration or with none, such as 66 for `stories/S066.md`, 74 for `spikes/K074/` or 112 for `bugs/B112.md`. xp gives it. Iterations have their own numbers, and a project has a **label**, unique in its organization.
- **Full name:** what names an item from another project of the same organization, the label and the number, such as `infra#42`. An item that has it in a field or in its text **cites** the other.
- **Ready** and **waiting:** what a pending item is, by whether all it depends on is done.
- **Blocked:** an open item, pending or in progress, that waits for something outside the records, with the reason.

# Vision

## Problem

Assistants that follow the XP methodology through skills written for files keep every record in markdown files inside the repository. The backlog and the history grow without bound, the assistant loads the whole file to change one status, and the backlog is touched by two out of every three commits.

Measurements from projects that use the methodology:

- In one of them, the backlog is 224 KB and was changed in 249 of the 369 commits on the main branch.
- In another, the backlog is 83 KB and was changed in 1,332 of the 5,179 commits, and the history of closed iterations adds up to 1.7 MB in 133 files.

## Solution

An MCP server and a command line keep the records of the work in progress (iterations, stories, spikes and bugs, with status, dates, priority, dependencies and their prose) as markdown files in a git repository of their own for each organization, read and updated one item at a time. Each change is a commit. The person may write the same files with any editor. With a remote, the records follow the person to other machines, and work goes on with no network. What governs the code (decisions, contracts and the project document) stays in files inside the repository of the code.

## Users

AI assistants running the skill that ships with the server. The people who use the methodology: today the author; later, anyone who wants to try it.

## Goals

- [ ] The repository holds only what governs the code, in small files.
- [ ] Read and update one backlog item without loading the whole file.
- [ ] One real project of the author migrated as a pilot, with no text lost.

## Constraints

- The records live on each machine, outside the checkout, and every command works with no network.
- Every record can be read and corrected in the user's own editor.
- The records of an organization are exchanged only with the remote the user gives for it, which may be private while the code is public.
- Only one repository of the author takes part as the pilot; the other reference projects are for comparison and are not modified.
- Others: to be defined.

## Out of scope

- A web interface for the records.
- Serving the methodology's procedures from the server.

# Architecture

## System type

A single local program with no network service and two modes: an MCP server over standard input and output, started by the assistant, and a command line. It runs the `git` of the machine. A skill ships with it and tells the assistant how to use the server.

## Layers

### MCP server

- **Technology:** Go, with the official MCP SDK.
- **Runs on:** a process started by the assistant on the user's machine.
- **Responsibility:** expose the core operations as typed tools, except deleting and recovering a record, listing the projects of the repository or the items across iterations, showing every project at once, setting the default project of a folder, checking with one command the records or the form of the decisions, and writing a whole file or a folder, which only the command line offers.
- **Talks to:** the assistant, over standard input and output; the core.

### Command line

- **Technology:** Go, in the same binary.
- **Runs on:** the user's terminal.
- **Responsibility:** give the person at the terminal what the tools give the assistant, over the same records and under the same rules (list, search, show, check, create, edit, move, change status, close and sync), in text made for reading, JSON or YAML, and the lists in CSV or TSV; delete and recover a record, which the MCP server does not; change the project settings; set the default project of a folder; say which build it is and install the skill it carries. The binary is named `xp`, and one of its subcommands starts the MCP server.
- **Talks to:** the core.

### Skill

- **Technology:** markdown, in `skills/`, carried inside the binary and installed in the assistant by `xp setup`.
- **Runs on:** the context of the assistant, when it works in a repository that has the server.
- **Responsibility:** carry the procedures of the methodology (vision, architecture, refinement, planning game, the TDD cycle, review, decisions, contract and closing) and say where each record lives and how to use the server. It stands by itself, depending on no other skill, and follows the server one iteration at a time.
- **Talks to:** the assistant, which then calls the tools of the MCP server.

### Core

- **Technology:** Go.
- **Runs on:** inside the binary.
- **Responsibility:** identify the repository, if there is one, at start, from the working directory and the git `origin`; choose the organization by the flag, the variable `XP_ORGANIZATION`, the `origin` or, outside a checkout, the default of the machine; choose the project by the name in the command, the variable `XP_PROJECT`, the default of the folder, or the only one of the repository, and keep a session of the server in the one that it first had, unless every call names its own; find what other projects have about an item; enforce the methodology's invariants; compute the order and what is next; search the items by words; read the documents that govern the code, and write none; say what a person has to correct in which file; and resolve the places of the artifacts, relative to the root of the repository that the settings of the project name when they are inside it.
- **Talks to:** the records, through the store; the files that govern the code, which it only reads; the `config.toml` of the host, where it writes only what the person confirms.

### Store of the records

- **Technology:** markdown with YAML front matter, in a git repository for each organization, through the `git` program.
- **Runs on:** `~/.local/share/xp/`, or the folder that `~/.config/xp/config.toml` says, with one repository for each organization, `<organization>/`, and in it one folder for each project, `projects/<project>/`. There the items are in `stories/`, `bugs/` and `spikes/`, and the iterations in `iterations/`, one file each. The default project of each folder is apart, in `~/.local/state/xp/defaults/`, and is of the machine alone.
- **Responsibility:** write each change as one commit under a lock; commit apart what a person changed by hand; send the records of an organization to its remote and join what other hosts wrote, item by item, with conflicts left for the person.
- **Talks to:** the core; the remote, over the network, after the write.

### Delivery

- **Technology:** GitHub Actions, the Sonar scan action, GoReleaser and `svu`.
- **Runs on:** GitHub's runners, on every pull request and on every push to `master`.
- **Responsibility:** run the checks a person runs and the Sonar analysis; from `master`, when the commits bring a `feat` or a `fix`, compute the version, tag it and publish the release with its archives, checksums and notes (ADR-010).
- **Talks to:** GitHub and SonarQube Cloud.

### Files of the code

- **Technology:** markdown, in ordinary files.
- **Runs on:** folders of the repository that the settings of the project name, or of the project among the records, as they say; always the second when it has no repository.
- **Responsibility:** keep what governs the code: the project document, decisions and contracts.
- **Talks to:** the core and `xp check decisions`, which only read them; the skills and the user, who read and write them directly.

## External integrations

| Service | Purpose | How it connects |
|---------|---------|-----------------|
| Git | Identify the repository from its `origin`, when there is one; keep the records | Runs `git` in the working directory, once at start, and in the repository of the records |
| Remote of the records of each organization, optional | Carry the records between hosts | `git`, with the configuration and the credentials of the person, after each write and when a read is due |
| GitHub Issues | Optional projection of the backlog, one issue per iteration; not built | The server does not connect: a skill publishes it |

## Diagram

```mermaid
flowchart LR
    assistant["Assistant with the skill"]
    user["User"]
    subgraph program["Local program"]
        mcp["MCP server"]
        cli["Command line"]
        core["Core"]
    end
    records[("Records: markdown files in a git repository for each organization")]
    remote[("Remote of each organization")]
    repo["Repository of the code: project document, decisions, contracts"]

    assistant -- "standard input and output" --> mcp
    user -- "terminal" --> cli
    mcp --> core
    cli --> core
    core --> records
    core -- "reads" --> repo
    records <-- "git, when there is network" --> remote
    assistant -- "reads and writes" --> repo
    user -- "editor" --> records
    user -- "editor" --> repo
```

## Recorded decisions

| Decision | Subject |
|---|---|
| [ADR-001](decisions/ADR-001-record-split.md) | Split between the repository of the code and the repository of the records |
| [ADR-002](decisions/ADR-002-storage-configuration.md) | Where the records are, and where each artifact lives |
| [ADR-003](decisions/ADR-003-single-local-program-in-go.md) | Single local program in Go |
| [ADR-004](decisions/ADR-004-records-as-files-in-git.md) | The records are markdown files in a git repository, in a folder for each type of record |
| [ADR-005](decisions/ADR-005-record-language-setting.md) | Record language as a project setting |
| [ADR-006](decisions/ADR-006-finding-the-repository.md) | Finding the repository, if any, and writing nothing in it |
| [ADR-007](decisions/ADR-007-projects-inside-a-repository.md) | A project and the repositories of code: none, one or several, and the project of a command |
| [ADR-008](decisions/ADR-008-writing-the-records.md) | Writing the records on one host |
| [ADR-009](decisions/ADR-009-grammar-of-the-command-line.md) | The grammar of the command line |
| [ADR-010](decisions/ADR-010-releases.md) | Releases |
| [ADR-011](decisions/ADR-011-exchange-between-hosts.md) | The exchange of the records between hosts |
| [ADR-012](decisions/ADR-012-checking-what-enters-the-records.md) | Checking what enters the records |
| [ADR-013](decisions/ADR-013-recording-decisions.md) | How the decisions of this project are recorded |
| [ADR-014](decisions/ADR-014-the-programs-that-xp-calls.md) | The programs that xp calls |
| [ADR-015](decisions/ADR-015-the-rules-of-the-method.md) | The rules of the method are kept by xp |
| [ADR-016](decisions/ADR-016-the-order-of-the-work.md) | The order of the work |
| [ADR-017](decisions/ADR-017-what-a-change-passes.md) | What a change passes before it reaches master |
| [ADR-018](decisions/ADR-018-the-skill-comes-with-the-program.md) | The skill comes with the program |
| [ADR-019](decisions/ADR-019-the-language-of-the-scripts.md) | The language of the scripts of the project |
| [ADR-020](decisions/ADR-020-what-goes-away.md) | What goes away from xp |
| [ADR-021](decisions/ADR-021-machines-with-different-versions.md) | Machines with different versions of xp |
| [ADR-022](decisions/ADR-022-references-between-projects.md) | References between projects, and what an agent may do outside its own |
