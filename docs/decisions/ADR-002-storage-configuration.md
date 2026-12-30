# ADR-002 — Where the records are, and where each artifact lives

**Date:** 2026-12-13

**Status:** Accepted — extends ADR-001. Not all that is here is built ([what is](#consequences)). Last revised on 2026-12-29 ([revisions](#revisions)).

## Context

xp keeps the records of the work apart from the code (ADR-001), and the decisions, the contract (the rules that every agent follows) and the document of the project (its vision and its architecture) beside it. Neither place is the same for everybody. Projects differ: some repositories accept folders for decisions and for spikes, which are experiments made to learn, and some accept no file of a methodology at all. Machines differ too: one person keeps the records of work and of home in different folders, or sends only some of them to a remote. So xp, and the AI assistant that asks it, have to find somewhere the answer to where each thing is.

The question is: **where is it written where each thing lives?**

## Alternatives considered

**In the instructions of the assistant, in the repository of the code.** The assistant reads them anyway, and there would be no file more. Rejected: it writes in the repository of the code, which is what some projects do not allow.

**In one file of each machine.** The user has a single place to look at, and nothing is written in any repository. Rejected: what is true of a project would have to be copied to every machine that works on it, and kept equal by hand.

**Among the records.** They already go to every machine. Rejected as the only place: where the records are, and what their remote is, cannot be written inside them, for it is what one needs to find them.

**Each answer where it is true.** What is of the machine in a file of the machine, and what is of the project among its records. **Chosen,** because no answer is then copied, and none is in a place where it can be false.

## Decision

There are two configurations, told apart by whom the answer belongs to.

**Of the machine:** `~/.config/xp/config.toml`, which the user writes. It says where the records are and what their remote is, for all the projects or for one, and which editor xp opens. Without it, the records are in `~/.local/share/xp` and go nowhere. xp writes in this file only what the user answered to it: the programs that they confirmed (ADR-014) and whether they accepted the hooks, the checks of what enters the records (ADR-012). The places are the same on every system, Windows too, so that one explanation serves all. It is in TOML because it is short, written by hand and takes comments.

**Of the project:** the `project.md` among the records, so every machine has the same. It says where each artifact lives (the document of the project, the decisions, the contract, the code of the spikes): in a folder of the repository of the code, or `local`, beside the records. A repository that accepts nothing has all of them `local`, with no rule apart for that case. It is read and changed through xp, which keeps and answers these places, and leaves what is in them to who writes it. The same file has the list of the repositories of code of the project (ADR-007), since that is true on every machine.

**With no repository of code, or with several.** A project with none has every artifact `local`, for there is nowhere else, and xp refuses `repository` for it. In a project with several, a place in the repository is in the first of the list, and the documents that are there are the ones of the project. They are not copied to the others, for two copies of a rule end up different.

**The code of a repository follows the documents of that repository.** This comes from the test of ADR-001: someone with only that clone has to find there what they must not break. So an assistant that changes the code of a second repository follows the contract, the decisions and the instructions that are in it, and not the ones that its project has in the first. xp says where they are when a project of the records has that repository as its first; when none does, it says so, and the assistant looks for the instructions in the repository, as in its `AGENTS.md`. The contract of the project still says how the project works, as which rules of the business hold. When the two say opposite things about the same change, the assistant asks the user.

**What is wrong is said, and never guessed.** A file with a mistake is refused, with what is wrong in it. xp does not fall back to the usual place, for it would write the records where the user does not look for them.

## Consequences

- On 2026-12-29 the two configurations are built, and what is said here of a project with no repository of code, or with several, is not. Until it is, a project is inside one repository, its artifacts are there or `local`, and in a folder outside a checkout a command about a project is refused (ADR-007).
- A new machine needs its own file when its records are not in the usual place, or have a remote.
- Changing a place moves no file: what is in the old one is no longer seen until the user moves it. xp says so when it is a place of the project, and not when it is the folder of the records in the file of the machine.
- The variable `XDG_CONFIG_HOME` moves the folder where the file of the machine is looked for. Codex does not hand it to the server of xp, the process that an AI assistant starts to call it (ADR-003), so where that variable is set the server and the command line may read different files.
- An assistant that works in two repositories reads two contracts.
- When the first repository leaves the list, the places are read in the next one, so xp says it, and moves nothing.
- Of the artifacts kept `local`, xp commits only the code of the spikes, together with the records. The others are for the user to commit.

### Left open

The owner decided that a project may have several repositories, and not where its documents are then. That they are in the first of the list, and that the code of each repository follows its own documents, is what holds until they do, chosen because it changes nothing for a project with one. The other ways are a place for each artifact that names its repository, and one contract, of the project, that holds in all of them.

## Revisions

- **2026-12-15:** the server answers and changes the configuration of the project.
- **2026-12-16:** the file of the machine says where the records are and their remote, and the settings of a project are among its records.
- **2026-12-17 and 2026-12-21:** the answer about the hooks, and the editor, in the file of the machine.
- **2026-12-23:** the text is led by the question that it answers; what was said of the issues of GitHub went to ADR-004.
- **2026-12-29:** where the documents are when a project has no repository of code, or several, and which ones an assistant follows in each.
