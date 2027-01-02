# ADR-002 — Where the records are, and where each artifact lives

**Date:** 2026-12-13

**Status:** Accepted — extends ADR-001. Last revised on 2027-01-02 ([revisions](#revisions)).

## Context

xp keeps the records of the work apart from the code (ADR-001), and the decisions, the contract (the rules that every agent follows) and the document of the project (its vision and its architecture) beside it. Neither place is the same for everybody. Projects differ: some repositories accept a folder for decisions, and some accept no file of a methodology at all. Machines differ too: one person keeps the records of work and of home in different folders, or sends only some of them to a remote. So xp, and the AI assistant that asks it, have to find somewhere the answer to where each thing is.

The question is: **where is it written where each thing lives?**

## Alternatives considered

**In the instructions of the assistant, in the repository of the code.** The assistant reads them anyway, and there would be no file more. Rejected: it writes in the repository of the code, which is what some projects do not allow.

**In one file of each machine.** The user has a single place to look at, and nothing is written in any repository. Rejected: what is true of a project would have to be copied to every machine that works on it, and kept equal by hand.

**Among the records.** They already go to every machine. Rejected as the only place: where the records are, and what their remote is, cannot be written inside them, for it is what one needs to find them.

**Each answer where it is true.** What is of the machine in a file of the machine, and what is of the project among its records. **Chosen,** because no answer is then copied, and none is in a place where it can be false.

## Decision

There are two configurations, told apart by whom the answer belongs to.

**Of the machine:** `~/.config/xp/config.toml`, which the user writes. It says in which folder the records are, what the remote of each organization is, which organization is the default one, which editor xp opens, and whether a project may be created outside any git repository without a question (ADR-007). Without it, the records are in `~/.local/share/xp` and go nowhere. A machine that has the records of a single organization needs no default one there, for xp takes the only one (ADR-006). xp writes in this file only what the user answered to it: the programs that they confirmed (ADR-014) and whether they accepted the hooks, the checks of what enters the records (ADR-012). The places are the same on every system, Windows too, so that one explanation serves all. It is in TOML because it is short, written by hand and takes comments.

**The records are apart by organization.** The organization is the one that the `origin` of a repository of code names, the address of its remote, such as `acme` in `git.example.com/acme/shop`, or the one that a person names (ADR-006). Each organization is a repository of records of its own, with its own remote, cloned in `~/.local/share/xp/<organization>/`, and its projects are inside it (ADR-004). The owner decided it because what is theirs never speaks with what is of a company, nor what is of one company with what is of another. On a machine of a company the two repositories of records live side by side, and each goes only to its own remote. The file of the machine names a remote for each organization, and never for a single project. How a command finds its organization is told in ADR-006.

**Of the project:** the `project.md` among the records, so every machine has the same. It says where each artifact lives (the document of the project, the decisions, the contract): in a folder of the repository of the code, or `local`, beside the records. A repository that accepts nothing has all of them `local`, with no rule apart for that case. It is read and changed through xp, which keeps and answers these places, and leaves what is in them to who writes it. What is written in a `local` one, xp commits and sends with the records, after the same checks (ADR-012): the person and the assistant run no git there. It does so only in the places that the settings give, and any other file that is there stays as it is.

**With no repository of code, or with several.** A project created outside any git repository has its documents `local` from the start, for there is nowhere else, and so has one that the person asks to keep wholly among the records (ADR-007). One created in a git repository with no `origin` keeps them in that repository, which has no name to write in the settings: they are read in any checkout with no name, and in one with a name only when that project is its default (ADR-007). When the documents of a project, which are the document of the project, the decisions and the contract, live in a repository with an `origin`, the settings name it, with its host, as `git.example.com/acme/shop`. xp infers it from where they are, asks the person to confirm, and keeps the answer. It is the only repository that the settings name: the others are told by the items (ADR-007). The documents are not copied to the other repositories, for two copies of a rule end up different.

**The code of a spike, an experiment made to learn, has no place to choose.** It is always kept in the records, beside its report, whatever repositories the project has, for the two are of one experiment (ADR-001). So no setting says where it lives.

**What is wrong is said, and never guessed.** A file with a mistake is refused, with what is wrong in it. xp does not fall back to the usual place, for it would write the records where the user does not look for them.

## Consequences

- A new machine needs its own file when its records are not in the usual place, or have a remote.
- Changing a place moves no file, nor a clone of the records: what is in the old one is no longer seen until the user moves it. xp says so when it is a place of the project, and not when it is the folder of the records in the file of the machine.
- The variable `XDG_CONFIG_HOME` moves the folder where the file of the machine is looked for. Codex does not hand it to the server of xp, the process that an AI assistant starts to call it (ADR-003), so where that variable is set the server and the command line may read different files.
- An assistant that works in two repositories reads two contracts.
- xp commits the code of the spikes together with the records. The artifacts kept `local` are for the user to commit.
- The code of a second repository follows the rules of that repository, and the ones of the project hold for how the work is recorded. xp does nothing to make an assistant follow them: it trusts what that repository shows to anyone who works there, its `README.md`, its `AGENTS.md` or `CLAUDE.md`, and its contract when it uses xp. A repository that does not use xp, as a public one or one of a company, has no more than that to give, so a notice of xp would not be whole either. It comes from the test of ADR-001: someone with only that clone has to find there what they must not break.

## Revisions

- **2026-12-15:** the server answers and changes the configuration of the project.
- **2026-12-16:** the file of the machine says where the records are and their remote, and the settings of a project are among its records.
- **2026-12-17 and 2026-12-21:** the answer about the hooks, and the editor, in the file of the machine.
- **2026-12-23:** the text is led by the question that it answers; what was said of the issues of GitHub went to ADR-004.
- **2026-12-29:** where the documents are when a project has no repository of code, or several, and which ones an assistant follows in each. The settings name the repository of the documents.
- **2026-12-30:** each organization is a repository of records of its own, with its remote, and the file of the machine names the default one, which a machine with a single organization does not need. xp never moves a clone of the records. The code of a spike is always in the records. The settings of a project name no repository but the one of its documents.
- **2027-01-02:** a project created outside any git repository, or that the person asks to keep wholly among the records, has its documents there, and one created in a git repository with no `origin` has them in that repository; the file of the machine says whether the first may be created without a question; xp commits and sends the documents that live among the records.
