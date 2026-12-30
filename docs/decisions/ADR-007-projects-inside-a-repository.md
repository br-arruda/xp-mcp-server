# ADR-007 — A project and the repositories of code

**Date:** 2026-12-13

**Status:** Accepted — extends ADR-004 and ADR-006. Not all that is here is built ([what is](#consequences)). Last revised on 2026-12-30 ([revisions](#revisions)).

## Context

xp keeps the records of the work, its iterations, stories, spikes and bugs, apart from the code (ADR-001). At first it took the repository of code and the project for the same thing. They are not. A repository may hold several products, whose backlogs would mix, and in any repository one initiative ends and another begins. So the owner defined a project as an initiative with a life cycle, and a repository came to have as many as it needs. The rest showed in use. The support tickets of a team are a project with no code, and an empty repository had to be created only for xp to accept it. An initiative that changes an application and the infrastructure under it touches two repositories, and xp knew one. And with two projects in a repository each command had to name one, however many times the same person or AI assistant had said it before.

Several assistants may be at work at once, in the same folder or in several worktrees, each in its own project. An assistant reaches xp through its server, which it starts once for each session. To write in the wrong backlog is worse than to be asked.

The question is: **what ties a project to the repositories of code, so that a command knows which project it is about?**

## Alternatives considered

**A repository is a project.** The folder where one is tells everything, and nobody names anything. It was the first model. Rejected: the backlogs of two products in one repository would mix.

**One backlog for each repository, with a mark in each record.** Only what is shown would be separate. Rejected by the owner, who wanted the projects physically apart. It also leaves without a place the work that has no repository.

**A project lives inside one repository,** and its name is said in each command when the repository has more than one. It was the model until 2026-12-29. A command depends neither on where one is nor on what another did before. It lost because a project with no code needs a repository made up for it, one that touches two has to choose, and the name is repeated for ever.

**The place where one works says the project,** a subfolder or a worktree. Nobody has to say anything. It was rejected at first because the server of xp starts once, in the folder of the session, and does not see that the assistant went into another worktree afterwards (ADR-006), and because two projects may share one worktree. It is not the answer by itself, but no longer has to be left out: the place now gives only a default, which the variable of the session or the name in a call goes over. The server still reads it once, so for a session that changes worktree the project stays the one of where it started. That is right when an assistant works for one project in many worktrees, and in the other cases the call names the project, and the answer of each write says which one it was.

**A current project, one for the repository, kept by xp and changed by a command.** One says it once. Rejected, and still so: two assistants in two projects of the same repository would change each other's. That reason does not hold for a value kept for each folder, with a variable for each session over it.

**A project stands by itself, and says which repositories it touches:** none, one or several. The command gets the project from whoever chose it, once for each folder or for each session. **Chosen,** because it is the only one in which all three cases are the same case, and the folder still tells the project when there is only one.

## Decision

**A project is a folder among the records,** with its own label, its own numbers, its own settings and a list of the repositories of code that it touches, which may be empty. The projects that exist are the folders that are there, so there is no list of them to keep. A project that is created in a checkout, the folder of a repository of code on the machine, has that repository in its list.

**The label of a project is unique in its organization,** and only there. The records of each organization are a repository apart (ADR-002), and xp refuses a new project with a label that another one there has, whatever the repository of code. Until now it was unique only inside a repository of code. But a project is named from any folder, and cited from any other project of its organization (ADR-022), so a label that two of them have would not say which. Two machines, working apart, may still create two projects with one label: their exchange then stops as a conflict, for the user to rename one (ADR-011).

**The folder of a project is `projects/<project>/`,** in the records of its organization, whether it has repositories or not (ADR-004). The organization is the one of `-o`, or else of the variable `XP_ORGANIZATION`, or else of the `origin` of the checkout; outside a checkout the last is the default one of the machine (ADR-002). The repositories are in its list, and nothing in the path says them, so the folder does not move when one enters or leaves.

**A project is renamed by `xp edit project --label <new>`,** a flag of a command that exists, and not a new verb (ADR-009). xp moves the folder of the project, writes again the links and the dependencies that cite it, and tells which defaults of folders named the old label.

**The list of repositories is in the settings of the project,** the file `project.md` in its folder. Each is written with its host, as `git.example.com/acme/shop`. The file had a field for one repository, which becomes a list of one in the passage to the new places. When xp is called in a checkout, it looks in these lists for the projects of that repository; kept only in the items, they would ask for the reading of every item. The order of the list means nothing: which repository has the documents of the project is said apart, in the same settings (ADR-002).

**A project created outside a checkout gets a folder to work in.** xp makes `~/work/<project>/`, or the same under another folder that the configuration of the machine says (ADR-002), starts there a repository of git with a `README.md` that names the project, and sets the project as the default of that folder. So creating it is the same command as for any other, and the person has at once a place to start an assistant. A repository that xp starts has no `origin`, so the list of the project stays empty. The folder is of that machine: on another one, the person runs `xp use <project>` in any folder.

**When that folder already exists, nothing in it is lost.** If it is empty, or already a repository of git, xp uses it, deletes nothing, and does not write over a `README.md` that is there. If it has files and is no repository, xp cannot know whether they are of the project. At a terminal it says that there are files, and asks whether to add them all or to review them, which is to select among what was found, with all and none as choices too. With no terminal there is nobody to ask, so the creation fails, and names the folder and the flag that says yes, `--add-existing`. With the flag, at a terminal or not, xp creates the repository and adds everything, with no question. To add is the `git add` of what was chosen, and of the `README.md` that xp writes when there is none. xp makes no commit: the first one is of the person.

**An item says which repositories it touches,** in a field, and xp fills it, so that nobody has to remember. To start an item is to mark it as in progress, saying the worktree and the branch; xp creates no worktree. The repository where the work starts is added to the item with them, and the server keeps it only when the call says it or git confirms it (ADR-006). Before that xp writes what it can infer: the only repository of the project, or the one of the checkout where the item was created. When it can infer none, the field stays empty until the item starts or somebody fills it. A repository that an item has and its project does not is accepted: xp says so, and leaves the list of the project as it is, because in the list it would make this project one more to choose from in that repository. The form that creates an item at a terminal offers the repositories of the project to choose from, as it does with the tags.

### Which project a command is about

**The project is said once, and what was said closest to the command wins.** xp takes the first of these that there is:

1. the project named in the command, with `-p` or `--project`, or in the call to the server;
2. the one in the variable `XP_PROJECT`;
3. the default of the folder;
4. the only project of the repository, when a single one has it in its list.

With none, the command is refused and the refusal says how to choose, with the projects of that repository when there are several, and where no repository tells any, with all of the organization that are not reserved (ADR-022). xp never picks one by itself. Outside a checkout there is no fourth: the only project there is, or the only one with no repository, is not taken either. A default or a variable that names a project that does not exist is refused too, with what to run, and xp does not go on to the next of the list.

**A project may be named from any folder, also to write in it,** by `-p`, by the variable or by the default, whatever repositories it has. The label is looked for only in one organization, the one told as above. A name is a choice and not a guess. To accept it only in a checkout of the project would not protect more, since the answer of each write already says where it wrote.

**The default is of a folder.** `xp use shop` keeps it on the machine, in `~/.local/state/xp/defaults/`, one file for each folder, and writes nothing in the repository of the code. `xp use` alone says which project it is and why, and `xp use --clear` takes the default away. In a checkout the folder is its top, so that each worktree has a default of its own, and all that is below follows it. Outside a checkout the default is of that folder alone, and not of the ones below. `XDG_STATE_HOME`, the variable by which a user moves the folder where programs keep their state, is not followed: Codex does not hand it to the server, which would then be in another project than the command line in the same folder.

**A default is of the checkout that was in the folder, and not of another that took its place.** Folders are used again, and most of all those of worktrees, each time for another work. A default that passed to the next one would be a choice that nobody made for it. The default of a worktree is of that worktree alone, told by the second in which git made it. In a clone git leaves nothing that tells it from another one, so its default is of the folder and of the repository, the organization and the name that its `origin` has, and another clone of the same repository in the same place has it too. Where there is no `origin`, as in the folder that xp makes, it is of the folder alone. When what is in the folder is not that, when a clone is where a worktree was or the opposite, or when the file does not say what the default is of, xp refuses it, until the project is chosen again or the default is cleared.

**Two assistants do not change each other's.** A default does not cross from one worktree to another, and two assistants in the same folder are told apart by the variable, which each process has for itself.

**The server follows the same order, and a session stays in its project.** The variable and the folder are the ones that it started with (ADR-006). The first call that names no project, and for which this order finds one, settles the one of the session. The next ones go to it, also when somebody sets another default or creates a second project meanwhile, since an assistant in the middle of its work would not see that it had passed to another backlog. A call that names a project is of that one, and changes nothing for the others; in a project that is not the one of the session, the server only reads or leaves a new item in the backlog (ADR-022). A session in which every call names its project is held to none: each call goes to the project that it names, so one assistant may work in two projects if it always says which. To hold it to the first one that it named was the other way, and would refuse the new item in the backlog of another project. While no project is settled, the server looks at the default again after each refusal for lack of one, so that `xp use` is enough and nobody has to start the assistant again. The answer of each write says in which project it was, so that a wrong one is seen at once.

**A command writes in one project.** `-A` shows all the projects of the organization, in the backlog, in the lists and in the search, with a column of the project, whatever the variable and the default say, and a command that writes refuses it. As long as a project is inside one repository, all of them are the ones of the repository where the command runs. One command writes in more than one: `xp edit themes --to-tags`, which makes tags of the themes that an earlier xp gave to the items. With no project named it goes over every project of the repository, also with a variable or a default, because what it corrects is in all of them. What an assistant may do outside its own project is in ADR-022.

### Left open

The owner did not decide these, and each waits for them.

- **A project whose list has a repository of another organization.** From a checkout of that repository xp would look in the records of the other organization, and not find the project. Whether such a repository may be in the list, or in an item, was not said.
- **To reach a project of another organization from a checkout.** The flag and the variable come before the `origin`. But whether they are accepted in a checkout whose `origin` names another organization was not said, nor whether a call to the server may say the organization.
- **The organization in the default of a folder.** Where there is no `origin`, the default of the folder is a label, and the same label may be in another organization when the default one of the machine changes. Whether the default of the folder keeps the organization too was not said.
- **Two projects with one label and one folder of work.** A project `support` in each of two organizations would have the same `~/work/support/`, and the second would find there a repository of git, which xp uses.
- **A folder of work that is already a repository, with an `origin`.** Whether that repository enters the list of the project, and whether its `origin` tells the organization, was not said.

## Consequences

- One who works in a single repository with a single project notices nothing.
- To give a project a second repository makes it one more of the projects of that repository. If another was the only one there, its commands now need a default, a variable or a name.
- An assistant may not hand its variables to the server, or may start it in another folder than the one of the session. The project is then the default of where the server started, and only the project named in each answer shows it.
- A folder that is removed leaves its default behind. A worktree created again at the same path is refused until somebody says its project, though it may be for the same one. Another clone of the same repository there gets the default, though it may be for another project.
- A clone whose `origin` comes to name another repository, as after the repository is renamed, has its default refused once, until the project is said again.
- A label is the name of a folder and a word of the command line, so it cannot be a name that Windows refuses, nor a word that the commands already use, such as `show`, which would then mean two things (ADR-009).
- The settings of a project, such as the language of its records, are its own, though two projects may point to the same folder of decisions.
- The records of an organization are in a git repository of their own, which may hold projects of many repositories of code, and of none. All of them share its history, its remote and its lock, beside which each project has one of its own (ADR-008). A project cannot have a remote apart from the others of its organization (ADR-002).
- The rule of the [contract](../contract.md) that refused whenever there was more than one project and no label was given has now this order, and refuses only when the variable and the default say nothing either.
- The lists of repositories, in a project and in an item, are new fields, which an older xp would take for a mistake. So they raise the model of the records, the number that says what they may hold (ADR-021). The default project changes nothing in the records.
- On 2026-12-30 only the choice of the project is built: `xp use`, the variable, `-p` and `-A`. Until the rest is, nothing says the organization but the `origin`, no command renames a project, all the organizations are in one repository of records, a project is still inside the one repository of code that its folder is named after, is named only from a checkout of it, and has a label that is unique only there. The server changes any project that a call names. In a folder with no repository a command about a project is refused, `xp use` too, whatever names the project. The order of what is missing is the new places of the files, with the records of each organization apart (ADR-004), the projects with no repository, and then the ones with several.
- To close a project was decided and is not built. Until then a finished project still counts as one more.

## Revisions

- **2026-12-16:** a project is a folder with a `project.md`; before, it was a file of a database.
- **2026-12-22:** a label is a name that Windows can have.
- **2026-12-23:** the text is led by the question that it answers.
- **2026-12-25:** each project has a lock of its own, beside the one that all share.
- **2026-12-29:** another title and another question. A project stands by itself and has no repository, one or several; before, it was inside one. A command gets its project also from a default of the folder or from a variable, and one may show all the projects. A default is of the checkout that was in the folder, and a session of the server stays in the project that it first had. The owner also decided, of what was left open, that a project is named from any folder, that the label of a new one is unique in all the records, what holds outside a checkout, and that an item may have a repository that its project does not. Then also the rest: every project is in `projects/<project>/`, the ones that share a label are renamed before the passage, and one created outside a checkout gets a folder to work in. That a project may be read from another, which was decided at first and not built, went to ADR-022.
- **2026-12-30:** the records are apart by organization, so a label is unique only in its organization, and no longer in all the records. The owner also decided what xp does when the folder of work already exists, with the flag `--add-existing`; that two projects of one label created apart are a conflict, for a person to rename one; and that a session in which every call names its project is held to none. Then also that `-o` and `XP_ORGANIZATION` say the organization, and that a project is renamed by `xp edit project --label`. What these leave without an answer is [left open](#left-open).
