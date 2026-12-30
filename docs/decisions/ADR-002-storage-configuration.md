# ADR-002 — Where the records are, and where each artifact lives

**Date:** 2026-12-13

**Status:** Accepted — extends ADR-001. Not all that is here is built ([what is](#consequences)). Last revised on 2026-12-30 ([revisions](#revisions)).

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

**Of the machine:** `~/.config/xp/config.toml`, which the user writes. It says in which folder the records are, what the remote of each organization is, which organization is the default one, which editor xp opens, and in which folder it makes the ones of the projects that are created outside a checkout (ADR-007), `~/work` unless the file says another. Without it, the records are in `~/.local/share/xp` and go nowhere. xp writes in this file only what the user answered to it: the programs that they confirmed (ADR-014) and whether they accepted the hooks, the checks of what enters the records (ADR-012). The places are the same on every system, Windows too, so that one explanation serves all. It is in TOML because it is short, written by hand and takes comments.

**The records are apart by organization.** The organization is the one that the `origin` of a repository of code names, the address of its remote, such as `acme` in `git.example.com/acme/shop`. Each organization is a repository of records of its own, with its own remote, cloned in `~/.local/share/xp/<organization>/`, and its projects are inside it (ADR-004). The owner decided it because what is theirs never speaks with what is of a company, nor what is of one company with what is of another. On a machine of a company the two repositories of records live side by side, and each goes only to its own remote. Before, there was one repository for all, and the file could give a single project a folder and a remote of its own. Now it names a remote for an organization, and no longer for a project.

**xp takes the organization from the `origin` of the checkout,** the folder of a repository of code on the machine, so nobody has to say it. It may also be said, as the project may (ADR-007), and the order is the same: the flag `-o` (`--organization`), then the variable `XP_ORGANIZATION`, then the `origin` of the checkout. Outside a checkout, with neither of the first two, it is the default organization that the file of the machine names. To write the organization before the label, as in `-p acme/shop`, was the other way, and the owner refused it.

**Of the project:** the `project.md` among the records, so every machine has the same. It says where each artifact lives (the document of the project, the decisions, the contract): in a folder of the repository of the code, or `local`, beside the records. A repository that accepts nothing has all of them `local`, with no rule apart for that case. It is read and changed through xp, which keeps and answers these places, and leaves what is in them to who writes it. The same file has the list of the repositories of code of the project (ADR-007), since that is true on every machine.

**With no repository of code, or with several.** A project with none has every artifact `local`, for there is nowhere else, and xp refuses `repository` for it. In a project with several, the settings name the repository where its documents live: the document of the project, the decisions and the contract. xp infers it from where they are today, asks the person to confirm, and keeps the answer. It never takes the first of the list, whose order nobody chose for that and which may change with nobody thinking of the documents. They are not copied to the other repositories, for two copies of a rule end up different.

**The code of a spike has no place to choose.** It is always kept in the records, beside its report, whatever repositories the project has, for the two are of one experiment (ADR-001). So the setting that said where it lives goes away.

**What is wrong is said, and never guessed.** A file with a mistake is refused, with what is wrong in it. xp does not fall back to the usual place, for it would write the records where the user does not look for them.

### Left open

The owner did not decide these, and each waits for them.

- **No organization at all.** What xp does outside a checkout, when neither the flag nor the variable says one and the file of the machine names no default, was not said.
- **Two organizations whose folder would be the same or one inside the other.** The folder has the name and not the host, so `acme` on two hosts would be one. And an `origin` may have a group inside a group, as `git.example.com/acme/team/shop`, which xp takes today for the organization `acme/team`: its folder would be inside the one of `acme`, which is a repository of its own.
- **A repository that changes organization,** or an organization that changes its name. The `origin` then leads to other records than the ones where the project is.
- **A folder for one organization.** The file may still name another folder in the place of `~/.local/share/xp`, for all of them. Whether it may name one for a single organization was not said.
- **The code of the spikes that is already in a repository of code.** Whether the branch and the commit that the record of such a spike keeps stay as they are, and whether a spike may still be concluded with them, was not said.

## Consequences

- On 2026-12-30 the two configurations are built. The records apart by organization, the code of a spike always in the records, and what is said here of a project with no repository of code, or with several, are not. Until they are, all the records are in one repository, `~/.local/share/xp` or the folder that the file says, with one remote, and the file may give a project a folder and a remote of its own. The settings say where the code of the spikes lives. A project is inside one repository of code, its artifacts are there or `local`, the settings name no repository for the documents, and in a folder outside a checkout a command about a project is refused (ADR-007).
- A new machine needs its own file when its records are not in the usual place, or have a remote.
- Changing a place moves no file: what is in the old one is no longer seen until the user moves it. xp says so when it is a place of the project, and not when it is the folder of the records in the file of the machine.
- The variable `XDG_CONFIG_HOME` moves the folder where the file of the machine is looked for. Codex does not hand it to the server of xp, the process that an AI assistant starts to call it (ADR-003), so where that variable is set the server and the command line may read different files.
- An assistant that works in two repositories reads two contracts.
- When the repository that has the documents leaves the list of the project, xp says it, and moves nothing. The settings go on naming it until the person names another.
- xp commits the code of the spikes together with the records. The artifacts kept `local` are for the user to commit.
- The code of a second repository follows the rules of that repository, and the ones of the project hold for how the work is recorded. xp does nothing to make an assistant follow them: it trusts what that repository shows to anyone who works there, its `README.md`, its `AGENTS.md` or `CLAUDE.md`, and its contract when it uses xp. A repository that does not use xp, as a public one or one of a company, has no more than that to give, so a notice of xp would not be whole either. It comes from the test of ADR-001: someone with only that clone has to find there what they must not break.

## Revisions

- **2026-12-15:** the server answers and changes the configuration of the project.
- **2026-12-16:** the file of the machine says where the records are and their remote, and the settings of a project are among its records.
- **2026-12-17 and 2026-12-21:** the answer about the hooks, and the editor, in the file of the machine.
- **2026-12-23:** the text is led by the question that it answers; what was said of the issues of GitHub went to ADR-004.
- **2026-12-29:** where the documents are when a project has no repository of code, or several, and which ones an assistant follows in each. On the same day the owner decided that the settings name the repository of the documents, which before was the first of the list, and that xp does nothing to make an assistant follow the rules of a second repository.
- **2026-12-30:** each organization is a repository of records of its own, with its remote, and the file of the machine names a remote for an organization and no longer for a project. The code of a spike is always in the records, so the setting that said where it lives goes away. A command gets its organization from a flag, a variable or the `origin`, and outside a checkout from the default in the file of the machine.
