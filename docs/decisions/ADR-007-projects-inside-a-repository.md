# ADR-007 — A project and the repositories of code

**Date:** 2026-12-13

**Status:** Accepted — extends ADR-004 and ADR-006. Last revised on 2026-12-29 ([revisions](#revisions)).

## Context

xp keeps the records of the work, its iterations, stories, spikes and bugs, apart from the code (ADR-001). At first it took the repository of code and the project for the same thing. They are not. A repository may hold several products, whose backlogs would mix, and in any repository one initiative ends and another begins. So the owner defined a project as an initiative with a life cycle, and a repository came to have as many as it needs. The rest showed in use. The support tickets of a team are a project with no code, and an empty repository had to be created only for xp to accept it. An initiative that changes an application and the infrastructure under it touches two repositories, and xp knew one. And with two projects in a repository each command had to name one, however many times the same person or AI assistant had said it before.

Several assistants may be at work at once, in the same folder or in several worktrees, each in its own project. To write in the wrong backlog is worse than to be asked.

The question is: **what ties a project to the repositories of code, so that a command knows which project it is about?**

## Alternatives considered

**A repository is a project.** The folder where one is tells everything, and nobody names anything. It was the first model. Rejected: the backlogs of two products in one repository would mix.

**One backlog for each repository, with a mark in each record.** Only what is shown would be separate. Rejected by the owner, who wanted the projects physically apart. It also leaves without a place the work that has no repository.

**A project lives inside one repository,** and its name is said in each command when the repository has more than one. It was the model until 2026-12-29. A command depends neither on where one is nor on what another did before. It lost because a project with no code needs a repository made up for it, one that touches two has to choose, and the name is repeated for ever.

**A project stands by itself, and says which repositories it touches:** none, one or several. The command gets the project from whoever chose it, once for each folder or for each session. **Chosen,** because it is the only one in which all three cases are the same case, and the folder still tells the project when there is only one.

## Decision

**A project is a folder among the records,** with its own label, its own numbers, its own settings and a list of the repositories of code that it touches, which may be empty. The projects that exist are the folders that are there, so there is no list of them to keep. A project that is created in a checkout has that repository in its list. One with no repository is created only when that is said, so that nobody makes one by being in the wrong folder.

**The folder of a project is an address, and says nothing of it.** It is `<organization>/<repository>/<project>/` when the project was created from a repository, and `projects/<project>/` when it has none. It never changes, also when the list of repositories does, because the links to its items go through it (ADR-022). `projects` cannot then be the name of an organization: xp refuses an `origin` that has it.

**The list of repositories is in the `project.md`,** each with its host, as `git.example.com/acme/shop`, in the place of the field that had the only one, which becomes a list of one. It is there because xp looks in it for the projects of the folder where one is, and would otherwise have to read every item. It is changed with the other settings. The first one is where the documents of the project live (ADR-002).

**An item says which repositories it touches,** and xp fills it, so that nobody has to remember. When an item starts from inside a repository, that one is kept with the worktree and the branch, beside the ones that it already had. Before that it is what can be inferred: the only repository of the project, or the one from where the item was created. When neither is known the item has none, until it starts or somebody says it. The interactive creation offers the ones of the project, as it offers the tags. A repository that an item has and its project does not is accepted and told, and the list of the project is not changed for it: a new line there would make the project answer for one more folder, where another project may be the only one today.

### Which project a command is about

**It is said once, and nearest to who says it wins.** The order is the project named in the command, with `-p` or `--project`; the one in the variable `XP_PROJECT`; the default of the folder; and the only project of the repository. The first three may name any project of the records, wherever one is, because somebody chose it. The last is not a choice of anybody, so it holds only inside a checkout, and only when a single project has that repository in its list, in any position. In every other case the command is refused, and the refusal lists the projects. xp never picks one by itself. A default or a variable that names a project that does not exist is refused too, with what to run, and xp does not go on to the next in the order.

**The default is of a folder.** `xp use shop` keeps it on the machine, in `~/.local/state/xp/`, one file for each folder, and writes nothing in the repository of the code. `xp use` alone says which project it is and why. In a checkout the folder is its top, so that each worktree has a default of its own and all that is below follows it. Outside one there is no top to look for, and it is that folder alone, and not the ones below.

**This is not the current project that was rejected before.** That one was a single value for the repository, changed by a command, and two assistants in two projects would change each other's. A default for each folder does not cross from one worktree to another, and two assistants in the same folder are told apart by the variable, which each process has for itself. It is a choice of whoever prepares the folder or starts the session, and not a state that a command leaves behind.

**The server follows the same order.** It reads the variable and the folder when it starts (ADR-006), and a call may still name the project. The answer of each write says in which project it was, so that a wrong one is seen at once.

**A command writes in one project.** `-A` shows all the projects, in the backlog, in the lists and in the search, with a column of the project, and a command that writes refuses it. What an agent may do outside its own project is in ADR-022.

## Consequences

- One who works in a single repository with a single project notices nothing.
- To give a project a second repository makes it one more of the projects of that repository. If another was the only one there, its commands now need a default, a variable or a name.
- An assistant that does not hand its variables to the server, or that starts it in another folder than the one of the session, gets the default of where the server started. The project that each answer names is what shows it.
- A folder that is removed leaves its default behind, in a file that nothing reads, and a new folder at the same path finds it.
- A label is the name of a folder and a word of the command line, so it cannot be a name that Windows refuses, nor a word that the commands already use, such as `show`, which would then mean two things (ADR-009).
- The settings of a project, such as the language of its records, are its own, though two projects may point to the same folder of decisions.
- The records are in a git repository of their own, which may hold projects of many repositories of code, and of none. All of them share its history, its remote and its lock, beside which each project has one of its own (ADR-008). A project that needs its own gets another folder for its records, named in the configuration file of the machine (ADR-002).
- The lists of repositories, in a project and in an item, are new fields of the records, so they come with a model of their own number (ADR-021), after the one of the new places of the files (ADR-004). The default project needs none, and comes first. On 2026-12-29 none of this is built, and it is built in that order: the default project, the new places of the files, the projects with no repository, and then the ones with several.
- To close a project was decided and is not built. Until then a finished project still counts as one more.

### Left open

The owner did not decide these. Each says what holds until they do, chosen as what guesses least or is easiest to change later.

- **The name of the folder of the projects with no repository.** It is `projects/`. A name such as `no-repository/` would say more, and would be false on the day the project gets a repository, since the folder never changes. Either one takes a name away from the organizations.
- **In what a label is unique.** A new project is refused when another one in the same repository of records has its label, whatever their repositories, so that `infra#42` says one thing. Until 2026-12-29 it was unique only inside a repository of code. Two that already exist, or that two machines create apart, keep their labels, and are named by the whole path, `acme/shop/infra`.
- **The default outside a checkout.** It is of that folder alone. It could hold also for the folders below, as inside a checkout.
- **The only project outside a checkout.** It is never taken by itself, also when the records have a single project with no repository.
- **A repository that an item brings.** It does not enter the list of the project by itself, and xp says that it is not there.

## Revisions

- **2026-12-16:** a project is a folder with a `project.md`; before, it was a file of a database.
- **2026-12-22:** a label is a name that Windows can have.
- **2026-12-23:** the text is led by the question that it answers.
- **2026-12-25:** each project has a lock of its own, beside the one that all share.
- **2026-12-29:** another title and another question. A project stands by itself and has no repository, one or several; before, it was inside one. A command gets its project also from a default of the folder or from a variable, and one may show all the projects. That a project may be read from another, which was decided at first and not built, went to ADR-022.
