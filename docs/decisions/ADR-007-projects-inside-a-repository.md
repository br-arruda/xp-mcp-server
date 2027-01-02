# ADR-007 — A project and the repositories of code

**Date:** 2026-12-13

**Status:** Accepted — extends ADR-004 and ADR-006. Last revised on 2027-01-02 ([revisions](#revisions)).

## Context

xp keeps the records of the work, its iterations, stories, spikes and bugs, apart from the code (ADR-001). A repository of code and a project are not the same thing. A repository may hold several products, whose backlogs would mix, and in any repository one initiative ends and another begins. So the owner defined a project as an initiative with a life cycle, and a repository has as many as it needs. The support tickets of a team are a project with no code. An initiative that changes an application and the infrastructure under it touches two repositories. And with two projects in a repository, a person or an AI assistant should not have to name one in every command.

Several assistants may be at work at once, in the same folder or in several worktrees, each in its own project. An assistant reaches xp through its server, which it starts once for each session. To write in the wrong backlog is worse than to be asked.

The question is: **what ties a project to the repositories of code, so that a command knows which project it is about?**

## Alternatives considered

**A repository is a project.** The folder where one is tells everything, and nobody names anything. Rejected: the backlogs of two products in one repository would mix.

**One backlog for each repository, with a mark in each record.** Only what is shown would be separate. Rejected by the owner, who wanted the projects physically apart. It also leaves without a place the work that has no repository.

**A project lives inside one repository,** and its name is said in each command when the repository has more than one. A command depends neither on where one is nor on what another did before. Rejected: a project with no code needs a repository made up for it, one that touches two has to choose, and the name is repeated for ever.

**The place where one works says the project,** a subfolder or a worktree. Nobody has to say anything. Rejected as the whole answer: the server of xp starts once, in the folder of the session, and does not see that the assistant went into another worktree afterwards (ADR-006), and two projects may share one worktree. But the place can give a default, which the variable of the session or the name in a call goes over. The server reads it once, so for a session that changes worktree the project stays the one of where it started. That is right when an assistant works for one project in many worktrees, and in the other cases the call names the project, and the answer of each write says which one it was.

**A current project, one for the repository, kept by xp and changed by a command.** One says it once. Rejected: two assistants in two projects of the same repository would change each other's. That reason does not hold for a value kept for each folder, with a variable for each session over it.

**A project stands by itself, and touches repositories:** none, one or several. The command gets the project from whoever chose it, once for each folder or for each session. **Chosen,** because it is the only one in which all three cases are the same case, and the folder still tells the project when there is only one.

## Decision

**A project is a folder among the records,** with its own label, its own numbers and its own settings. The projects that exist are the folders that are there, so there is no list of them to keep.

**The label of a project is unique in its organization,** and only there. The records of each organization are a repository apart (ADR-002), and xp refuses a new project with a label that another one there has, whatever the repository of code. A project is named from any folder, and cited from any other project of its organization (ADR-022), so a label that two of them have would not say which. Two machines, working apart, may still create two projects with one label: their exchange then stops as a conflict, for the user to rename one (ADR-011).

**The folder of a project is `projects/<project>/`,** in the records of its organization, whether it has repositories or not (ADR-004). How xp knows the organization is told in ADR-006. Nothing in the path says the repositories, so the folder does not move when the project comes to touch another. It moves only when the project is renamed.

**A project is renamed by `xp edit project --label <new>`,** a flag of a command that exists, and not a new verb (ADR-009). xp moves the folder of the project, writes again the links and the dependencies that cite it, and tells which defaults of folders named the old label.

**The repositories of a project are computed, and never written as a list.** They are the one that its settings name for its documents, when it has one (ADR-002), and the ones that its items say that they touch, each with its host, as `git.example.com/acme/shop`. The items count when they are open, done or discarded, and not when they are deleted. xp computes them when it is asked. A list in the settings was the other way, and the owner refused it: somebody has to put a repository in it before, and it goes out of date. A list that is only optional would be a second source for the same thing.

**Where a project is created says only where its documents live.** In a checkout with an `origin`, they live in that repository, which the settings then name. In a git repository with no `origin`, they live there too, with no name in the settings. Outside any git repository, they live among the records. In each, the folder has the project as its default from then on. The repositories that the work touches are another matter: the items name them, each when its work starts.

**A git repository is enough to create a project, with or without a remote.** In a checkout with no `origin` the project is created with no repository in its settings, in the organization that the rest of the order of ADR-006 gives, and becomes the default of that folder. The documents of a project whose settings name no repository are the ones of the checkout, when that one has no name either, whatever its default: two projects there share the same files, and each is read by its name. In a checkout that has a name the default is what ties the two, and the documents are only of the project that is the default there, for the files may be of another project, whose settings name that repository. To write the repository in the settings once the checkout gets an `origin` was the other way, and it would be one more step that somebody forgets, for what the default already says. So when the `origin` comes, or in a clone on another machine, `xp use` is all that there is to run. To ask for a remote first was refused by the owner: the work of a project, and its documents, may begin before its repository has an address, or never have one.

**A project may be wholly among the records, once the person says so.** Support tickets, or a study, need no code, so to ask for a repository made up for them would be to ask for one more thing to keep. Such a project has its documents among the records too (ADR-002), and the folder where it was created, in which xp writes nothing, only has it as its default. Its items may still name the repositories that they touch. Outside any git repository there is no other place for the documents, but a command given in the wrong folder would look just the same. So xp asks at a terminal, and with no answer creates nothing. Where there is nobody to ask it refuses, and says how to confirm: a flag of the command, a parameter of the tool of the server, which an assistant gives only with the yes of the person, or a key in the file of the machine, for who wants no question ever. Inside a git repository xp does not ask, and the key changes nothing: the documents live in that repository, unless the flag or the parameter says that they live among the records. The person always gives the label.

**An item says which repositories it touches,** in a field, and xp fills it, so that nobody has to remember. To start an item is to mark it as in progress, saying the worktree and the branch; xp creates no worktree. The repository where the work starts is added to the item with them, and the server keeps it only when the call says it or git confirms it (ADR-006). Before that xp writes what it can infer: the only repository of the project, or the one of the checkout, the folder of a repository of code on the machine, where the item was created. When it can infer none, the field stays empty until the item starts or somebody fills it. An item may name a repository that nothing else of its project names, and by that makes it one of its project. The form that creates an item at a terminal offers the repositories of the project to choose from, as it does with the tags.

### Which project a command is about

**The project is said once, and what was said closest to the command wins.** xp takes the first of these that there is:

1. the project named in the command, with `-p` or `--project`, or in the call to the server;
2. the one in the variable `XP_PROJECT`;
3. the default of the folder, unless the command names another organization than the one that the default keeps;
4. the only project of the repository of the checkout, when a single one has it, as computed above.

With none, the command is refused and the refusal names `xp use`, which the person runs once for the folder, with the projects of that repository when there are several, and where no repository tells any, with all of the organization that are not reserved (ADR-022). xp never picks one by itself. Outside a checkout, and in one with no `origin`, there is no fourth: the only project there is, or the only one with no repository, is not taken either. A default or a variable that names a project that does not exist is refused too, with what to run, and xp does not go on to the next of the list.

**A project may be named from any folder, also to write in it,** by `-p`, by the variable or by the default, whatever repositories it has. The label is looked for only in the organization of the command (ADR-006). A name is a choice and not a guess. To accept it only in a checkout of the project would not protect more, since the answer of each write already says where it wrote.

**The default is of a folder, and keeps the organization and the project.** The label alone would not do, since another organization may have the same one. `xp use shop` keeps the default on the machine, in `~/.local/state/xp/defaults/`, one file for each folder, and writes nothing in the repository of the code. `xp create project` sets the default of the folder as `xp use` would, so that the person does not have to run it right after, and so does the tool of the server that creates one. In a checkout whose `origin` names another organization than the one of the command the creation is refused, and says of which one the checkout is: the project would name a repository from which no command finds it again. One that is to be wholly among the records names none, so it is created there too, and the default of the folder finds it. `xp use` alone says which project it is and why, and `xp use --clear` takes the default away. In a checkout the folder is its top, so that each worktree has a default of its own, and all that is below follows it. Outside a checkout the default is of that folder alone, and not of the ones below. `XDG_STATE_HOME`, the variable by which a user moves the folder where programs keep their state, is not followed: Codex does not hand it to the server, which would then be in another project than the command line in the same folder.

**A default is of the checkout that was in the folder, and not of another that took its place.** Folders are used again, and most of all those of worktrees, each time for another work. A default that passed to the next one would be a choice that nobody made for it. The default of a worktree is of that worktree alone, told by the second in which git made it. In a clone git leaves nothing that tells it from another one, so its default is of the folder and of the repository, the organization and the name that its `origin` has, and another clone of the same repository in the same place has it too. Where there is no `origin` it is of the folder alone, and of a clone that still has none. In a folder in no git repository it is of the folder while there is none. When what is in the folder is not that, when a clone is where a worktree was or the opposite, when a repository is where there was none or the opposite, or when the file does not say what the default is of, xp refuses it, until the project is chosen again or the default is cleared.

**Two assistants do not change each other's.** A default does not cross from one worktree to another, and two assistants in the same folder are told apart by the variable, which each process has for itself.

**The server follows the same order, and a session stays in its project.** The variable and the folder are the ones that it started with (ADR-006). The first call that names no project, and for which this order finds one, settles the one of the session. The next ones go to it, also when somebody sets another default or creates a second project meanwhile, since an assistant in the middle of its work would not see that it had passed to another backlog. A call that names a project is of that one, and changes nothing for the others; in a project that is not the one of the session, the server only reads or leaves a new item in the backlog (ADR-022). A session in which every call names its project is held to none: each call goes to the project that it names, so one assistant may work in two projects if it always says which. To hold it to the first one that it named was the other way, and would refuse the new item in the backlog of another project. While no project is settled, the server looks at the default again after each refusal for lack of one, so that `xp use` is enough and nobody has to start the assistant again. The answer of each write says in which project it was, so that a wrong one is seen at once.

**A command writes in one project.** `-A` shows all the projects, in the backlog, in the lists and in the search, with a column of the project, whatever the variable and the default say, and a command that writes refuses it. A command looks in the records of one organization, so all the projects are the ones of that organization. One command of a project writes in more than one: `xp edit project --label` writes again the links and the dependencies in the projects that cite the one that it renames. The exchange between machines is of the whole organization, and not of a project (ADR-011). What an assistant may do outside its own project is in ADR-022.

## Consequences

- In a repository that no project has, for no item nor settings named it, the first command asks for `xp use`, unless the project was created in that folder. The owner accepted this cost. After it, one who works in a single repository with a single project notices nothing.
- An item that names a repository makes its project one more of the projects there. If another was the only one, its commands now need a default, a variable or a name.
- An assistant may not hand its variables to the server, or may start it in another folder than the one of the session. The project is then the default of where the server started, and only the project named in each answer shows it.
- A folder that is removed leaves its default behind. A worktree created again at the same path is refused until somebody says its project, though it may be for the same one. Another clone of the same repository there gets the default, though it may be for another project.
- A clone whose `origin` comes to name another repository, as after the repository is renamed, or that gets its first `origin`, has its default refused once, until the project is said again.
- A project created with no `origin` is not found by the repository that its checkout names later until an item that starts there says it. Until then only the default of the folder, or its name, leads to it.
- A label is the name of a folder and a word of the command line, so it cannot be a name that Windows refuses, nor a word that the commands already use, such as `show`, which would then mean two things (ADR-009).
- The settings of a project, such as the language of its records, are its own, though two projects may point to the same folder of decisions.
- The records of an organization are in a git repository of their own, which may hold projects of many repositories of code, and of none. All of them share its history, its remote and its lock, beside which each project has one of its own (ADR-008). A project cannot have a remote apart from the others of its organization (ADR-002).
- A finished project counts as one more until it is closed.

## Revisions

- **2026-12-16:** a project is a folder with a `project.md`; before, it was a file of a database.
- **2026-12-22:** a label is a name that Windows can have.
- **2026-12-23:** the text is led by the question that it answers.
- **2026-12-25:** each project has a lock of its own, beside the one that all share.
- **2026-12-29:** another title and another question. A project stands by itself, and has no repository, one or several. A command gets its project also from a default of the folder or from a variable, and `-A` shows all the projects. What may be read of another project went to ADR-022.
- **2026-12-30:** the records are apart by organization, and a label is unique in its organization, so `-A` shows the projects of one organization. Two projects of one label created apart are a conflict; a project is renamed by `xp edit project --label`; a session in which every call names its project is held to none. The repositories of a project are computed from its settings and its items, with no list, and a deleted item does not count. The default of a folder keeps the organization and the project, and `xp create project` inside a checkout sets it. Of the commands of a project, only the rename writes in more than one.
- **2026-12-31:** the tool of the server that creates a project sets the default of the folder too, and a project is not created in a checkout of another organization.
- **2027-01-01:** a git repository with no remote is enough to create a project, whose documents are the ones of any checkout with no name, and of a named one whose default it is.
- **2027-01-02:** a project may be wholly among the records, with its documents, created outside any git repository once the person confirms it, or inside one, also of another organization, when they ask for it; the folder has it as its default as in any other case.
