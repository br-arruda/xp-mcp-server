# ADR-006 — Finding the repository, and writing nothing in it

**Date:** 2026-12-13

**Status:** Accepted — extends ADR-002 and ADR-003. Last revised on 2027-01-01 ([revisions](#revisions)).

## Context

xp is one program that is used in two ways: as a command line, by a person, and as a server of MCP, the protocol by which an AI assistant calls the tools of a server. It keeps the backlog of a project, its records, outside the repository of its code (ADR-001), so something has to tie the two. A project may also have no repository of code, or several (ADR-007), so a session may be in a folder where there is none, or in one of many. What names a repository is its `origin`, the address of its remote, which is the same in every worktree, and in every clone unless somebody wrote it in another way, as with an SSH alias, another name for the host in the configuration of SSH. But xp first has to know in which checkout the user is. At the command line it is the folder where they are. As a server it is less clear, because it is the assistant that starts it, once, and the session of work may later enter another worktree. Two spikes, experiments made to learn before deciding, saw how Claude Code and Codex do it: the process is born in the folder of the session, and neither starts it again when the session changes folder.

The question is: **how does xp know which repository a session is about, if any?**

## Alternatives considered

**The assistant says it, with the path of the checkout in every call.** It is always right, also when the session moves. Rejected: it costs an argument in every call, and the assistant can get it wrong. It is what is left to do if xp cannot learn the folder by itself with some assistant.

**The protocol says it.** MCP has a list of folders, the roots, that the client gives to the server. Rejected: it is deprecated in the protocol since 2026-07-28, Codex answers an empty list, and the library waits forever for a client that does not answer.

**The assistant's environment says it,** in the variable `CLAUDE_PROJECT_DIR`. Rejected: only Claude Code sets it.

**xp looks at where it was born.** The folder of its process is in the checkout, and git says the rest. **Chosen,** because it works the same with both assistants and at the command line, and asks nothing of anybody.

## Decision

xp takes the folder where it started, asks git for the top of that checkout and for its `origin`, and in the records of the organization finds the projects of that repository: the ones whose settings name it for their documents, or whose items say that they touch it (ADR-007). Each repository is written there with its host, and when one has the name of the `origin` and another host xp refuses the project and names both, for the user to say whether they are one repository and, if they are, to correct the `origin` or the record. A server does all this until it finds a repository, and then keeps it while it runs, also when the session goes to another repository. It asks git again only after such a refusal, since the `origin` may have been corrected, or after one because no project was chosen or the chosen one is not there (ADR-007), or after it created a project, which is then the default of the folder. It reads the default of the folder at these same times and at no other. So a default set after a refusal is enough to go on, and one changed after the session has its project holds for the server only when the assistant is started again. The variable is of the process of the server, and is always the one that it was started with.

**The organization of a command is found first,** because the records of each one are a repository apart (ADR-002). xp takes the first of these that there is:

1. the one named in the command, with the flag `-o` (`--organization`), or in the call to the server, in the parameter `organization`, beside `project`;
2. the one of the variable `XP_ORGANIZATION`;
3. the one of the default of the folder, which keeps it with the project (ADR-007);
4. the one that the `origin` of the checkout names;
5. the default one, which the file of the machine, `config.toml`, names;
6. the only one whose records the machine has.

When nothing says it and the machine has the records of two or more, xp refuses and lists the ways to say it. As for the project (ADR-007), the name in the command or in the call comes first and then the variable, so both go over the `origin`. So does the default of the folder, which somebody chose for that very folder, while the `origin` says only whose the code is: in a checkout of one organization whose folder has a default of another, the default holds. As it keeps its organization with its project, it does not come to mean another project when the default organization of the machine changes. The default one of the machine and the only one serve a folder outside a checkout and a checkout with no `origin`. To write the organization before the label of the project, as in `-p acme/shop`, was the other way, and the owner refused it.

**Seeing one checkout is enough, because xp writes nothing in it.** The session may be in another worktree than the one where the server was born, and a server that wrote in the files of the code would write in the wrong one. So neither the server nor the command line writes them. The one exception is the folder of work of a project created outside a checkout (ADR-007). When the project is created, xp makes that folder a repository, unless it is one already, writes there the first `README.md`, never over one that is there, and adds to git the files that the user chose, with no commit. After that it writes nothing in it. Of the files of the checkout the server reads only the ones that govern the code, when they live there (ADR-002): the document of the project, the decisions and the contract, the rules that every agent follows. Since they may say something else in another worktree, its answer says from which folder and branch they were read. The command line reads those of the checkout where the user is, also to check the form of the decisions (ADR-013), and `xp setup` reads there also how the assistants and mise, a program that installs tools, are configured, to tell the user what is missing for them to find xp. Of each of these documents the server answers the text, when it is asked for by its name, and a path relative to the root of the repository, and the assistant, which knows where it is, resolves it there, to change the file or to read the one of its own worktree. That is why the server does not have to start again when the session changes worktree.

**No repository is an answer too, and xp invents none.** A folder outside a checkout, or a checkout with no `origin`, leads to no repository, and so to no project by itself. The two are not the same for the rest: a checkout with no `origin` is a checkout with no name, where a project is created, a folder has its default and the documents are read as in any other (ADR-007), and a folder in no git repository has none of this. The project has to be named, in the command, by the variable or by the default of the folder (ADR-007). With none of these xp refuses, says what to run, lists every project of that organization that is not reserved (ADR-022), and creates nothing. With the names there, nobody has to run another command to choose. It works in the same way for the server, which finds a project in such a place only by the variable or by the default of the folder. An `origin` that is a folder of the machine, as a bare repository on its disk, names no organization, and is as no `origin`. Any other that cannot name a repository is refused, without being shown, because there is a repository and xp cannot tell which, and an address may have a credential in it.

**The repository of the work may not be the one of the session.** The assistant that conducts a project may start others, its subagents, in the worktrees of another repository, and all of them use the server that was born in the first. So when an item starts, the call may say the repository, as it may say the worktree and the branch. When it does not, and names no worktree, the work starts in the checkout where the server was born. When it names one, xp asks git whether that worktree is of this checkout, and keeps the repository only if git confirms it. Otherwise it keeps none, leaves the one that the item already had, and the answer says that it is missing, for a guess would be kept as a fact. At the command line there is no doubt, since it runs in the folder of the work. The documents that govern the code are read only from the repository that has them (ADR-002): in the checkout of another one, xp says in which repository they are and at which path, and does not take for them the files of the same name that it finds there. When the settings of the project name no repository, the documents are the ones of the checkout when that one has no name either, and in one that has a name only when that project is its default (ADR-007), and anywhere else xp says to run `xp use` in the checkout that has them.

## Consequences

- In whichever worktree the session is, the repository and its records are the same.
- A repository just created, with no remote yet, has no name for xp, and is enough to create a project, to keep its documents and to work in worktrees. An item that starts there keeps the worktree and the branch, and no repository, and the answer does not say that one is missing.
- To find the projects of a repository, xp reads the settings and the items of every project of its organization.
- The relative paths have to work with the worktrees of Claude Code, of Codex and of git: the owner accepted them on that condition.
- What the server knows is of the checkout where it was born; anything that depends on the current one is for the assistant to do.
- `XDG_DATA_HOME`, the variable by which a user moves the folder where programs keep their data, is not followed, because Codex does not hand it to the server, and the records of one project would be in two places depending on who calls. For the same reason `XDG_STATE_HOME` is not followed for the default of a folder (ADR-007).

## Revisions

- **2026-12-16:** the configuration file of each machine says where the records are (ADR-002).
- **2026-12-17:** the git of the checkout is also asked whether what looks like a commit, in the text of an item of the backlog, is one.
- **2026-12-21:** the home folder of the user, where the records are unless the configuration says otherwise, is on Windows the one that git and the assistants use there.
- **2026-12-23:** the text is led by the question that it answers.
- **2026-12-25:** the server asks for the `origin` again after it refused a project of another repository; it reads the documents that govern the code, which before it did not, and says from where; another title.
- **2026-12-29:** a folder with no repository is an answer, and not a refusal; the start of an item may say the repository of the work, which is kept only when it is said or git confirms it; the server reads the default of the folder.
- **2026-12-30:** the organization of a command is found first, by its name in the command or in the call to the server, a variable, the `origin`, the default of the machine or the only one that the machine has, in this order. The folder of work of a project created outside a checkout may already exist. The projects of a repository are found by their settings and their items.
- **2026-12-31:** the organization of the default of the folder comes before the one of the `origin`; the server reads that default again after it creates a project; an item that starts with no worktree named has the repository where the server was born.
- **2027-01-01:** a checkout with no `origin`, or whose `origin` is a folder of the machine, is a checkout with no name, and not the same as no repository; the documents of a project whose settings name no repository are of a checkout with no name, or of a named one whose default it is.
