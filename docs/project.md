# xp-mcp-server

This document holds the vision and the architecture of the project. The rules every agent follows
are in [`contract.md`](contract.md), and the decisions are in [`decisions/`](decisions/).

# Vocabulary

- **Repository:** the git repository, identified by its `origin`.
- **Project:** an initiative with a life cycle, recorded inside a repository. A repository may
  have several, at the same time or in sequence.
- **Iteration:** the set of deliverable stories, and the spikes that clear their way, that comes
  out of a planning game. The skill also keeps one, labelled `discovery`, for the spikes that
  come before any planning.
- **Story:** one deliverable behaviour, with acceptance criteria and points.
- **Spike:** a time-boxed experiment that answers stated uncertainties and ends with a discovery.
  It is an item of an iteration, next to the stories, and not a kind of story.
- **Label:** the visible identifier of a record. The label of a story or a spike is unique in the
  project, so it names one item whatever its iteration; iterations have their own labels.

# Vision

## Problem

Assistants that follow the XP methodology through skills written for files keep every record in
markdown files inside the repository. The backlog and the history grow without bound, the
assistant loads the whole file to change one status, and the backlog is touched by two out of
every three commits.

Measurements from projects that use the methodology:

- In one of them, the backlog is 224 KB and was changed in 249 of the 369 commits on the main
  branch.
- In another, the backlog is 83 KB and was changed in 1,332 of the 5,179 commits, and the history
  of closed iterations adds up to 1.7 MB in 133 files.

## Solution

An MCP server with one local database per project keeps the structure of the work in progress
(iterations, stories, spikes, reviews and technical debts, with status, dates, order and links),
read and updated one
item at a time. The long text of each item lives in an ordinary file outside the repository, which
the database points to. What governs the code (decisions, contracts and the project document)
stays in files inside the repository. Spike code lives in the repository when it accepts it, and
in the same local path as the texts when it does not.

## Users

AI assistants running the skill that ships with the server. The people who use the methodology:
today the author and a friend; later, anyone who wants to try it.

## Goals

- [ ] The repository holds only what governs the code, in small files.
- [ ] Read and update one backlog item without loading the whole file.
- [ ] One real project of the author migrated as a pilot, with no text lost.

## Constraints

- The databases live on each machine, outside the checkout.
- Every text and all code in the records can be opened in the user's own editor.
- Only one repository of the author takes part as the pilot; the other reference projects are
  for comparison and are not modified.
- Others: to be defined.

## Out of scope

- Syncing the database between machines.
- A web interface for the records.
- Serving the methodology's procedures from the server.

# Architecture

## System type

A single local program with no network service and two modes: an MCP server over standard input
and output, started by the assistant, and a command line. A skill ships with it and tells the
assistant how to use the server.

## Layers

### MCP server
- **Technology:** Go, with the official MCP SDK.
- **Runs on:** a process started by the assistant on the user's machine.
- **Responsibility:** expose the core operations as typed tools, except deleting and recovering
  a record, and listing the projects of the repository or the items across iterations, which
  only the command line offers.
- **Talks to:** the assistant, over standard input and output; the core.

### Command line
- **Technology:** Go, in the same binary.
- **Runs on:** the user's terminal.
- **Responsibility:** give the person at the terminal what the tools give the assistant, over the
  same records and under the same rules (list, show, create, edit, reorder, change status and
  close), in text made for reading, JSON or YAML; delete and recover a record, which the MCP
  server does not; change the project settings and authorize one project to read another; say
  which build it is and install the skill it carries. The binary is named `xp`, and one of its
  subcommands starts the MCP server.
- **Talks to:** the core.

### Skill
- **Technology:** markdown, in `skills/`, carried inside the binary and installed in the
  assistant by `xp install skill`.
- **Runs on:** the context of the assistant, when it works in a repository that has the server.
- **Responsibility:** carry the procedures of the methodology (vision, architecture, refinement,
  planning game, the TDD cycle, review, decisions, contract and closing) and say where each
  record lives and how to use the server. It stands by itself, depending on no other skill, and
  follows the server one iteration at a time.
- **Talks to:** the assistant, which then calls the tools of the MCP server.

### Core
- **Technology:** Go.
- **Runs on:** inside the binary.
- **Responsibility:** identify the repository once, at start, from the working directory and the
  git `origin`; choose the project by its label, or the only open one; enforce the methodology's
  invariants; validate the document of each record type; and resolve the paths of the storage
  configuration, relative to the repository root when they are inside the repository.
- **Talks to:** the database and the text files.

### Database
- **Technology:** SQLite, one file per project, with a cgo-free driver.
- **Runs on:** `~/.local/share/xp/<organization>/<repository>/<project>/xp.db`, written with WAL, a
  busy timeout and immediate transactions.
- **Responsibility:** keep the structure of the work in progress (project, iterations, stories,
  spikes, reviews, technical debts and links) in fixed columns plus one JSON document per record.
- **Talks to:** the core.

### Delivery
- **Technology:** GitHub Actions, the Sonar scan action, GoReleaser and `svu`.
- **Runs on:** GitHub's runners, on every pull request and on every push to `master`.
- **Responsibility:** run the checks a person runs and the Sonar analysis; from `master`, when
  the commits bring a `feat` or a `fix`, compute the version, tag it and publish the release
  with its archives, checksums and notes (ADR-010).
- **Talks to:** GitHub and the Sonar server. The program itself still opens no connection.

### Files
- **Technology:** markdown and code, in ordinary files.
- **Runs on:** the project's local folder and folders of the repository, as the storage
  configuration says.
- **Responsibility:** keep the long text of each item, the spikes and what governs the code (the
  project document, decisions and contracts).
- **Talks to:** the core creates and reads item texts whole, without interpreting them, and never
  touches the files of the repository; the skills and the user read and write those directly.

## External integrations

| Service | Purpose | How it connects |
|---------|---------|-----------------|
| Git | Identify the repository from its `origin` | Runs `git` in the working directory, once at start |
| GitHub Issues | Optional projection of the backlog, one issue per iteration | The server does not connect: it hands over the issue body, and the skill publishes it |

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
    db[("Project SQLite")]
    texts["Item texts"]
    repo["Repository: project document, decisions, contracts, spikes"]

    assistant -- "standard input and output" --> mcp
    user -- "terminal" --> cli
    mcp --> core
    cli --> core
    core --> db
    core --> texts
    assistant -- "reads and writes" --> repo
    user -- "editor" --> texts
    user -- "editor" --> repo
```

## Recorded decisions

| Decision | Subject |
|---|---|
| [ADR-001](decisions/ADR-001-record-split.md) | Split of the records between repository, database and local files |
| [ADR-002](decisions/ADR-002-storage-configuration.md) | Storage configuration per project |
| [ADR-003](decisions/ADR-003-single-local-program-in-go.md) | Single local program in Go |
| [ADR-004](decisions/ADR-004-sqlite-per-project-with-json-document.md) | SQLite per project, with fixed columns and a JSON document |
| [ADR-005](decisions/ADR-005-record-language-setting.md) | Record language as a project setting |
| [ADR-006](decisions/ADR-006-finding-the-repository.md) | Finding the repository, and staying out of its files |
| [ADR-007](decisions/ADR-007-projects-inside-a-repository.md) | Projects inside a repository |
| [ADR-008](decisions/ADR-008-opening-the-project-database.md) | Opening the project database |
| [ADR-009](decisions/ADR-009-grammar-of-the-command-line.md) | The grammar of the command line |
| [ADR-010](decisions/ADR-010-checks-releases-and-installation.md) | Checks, releases and installation |
