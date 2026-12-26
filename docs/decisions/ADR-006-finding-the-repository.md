# ADR-006 — Finding the repository, and writing nothing in it

**Date:** 2026-12-13

**Status:** Accepted — extends ADR-002 and ADR-003. Last revised on 2026-12-25 ([revisions](#revisions)).

## Context

xp is one program that is used in two ways: as a command line, by a person, and as a server of MCP, the protocol by which an AI assistant calls the tools of a server. It keeps the backlog of a project, its records, outside the repository of its code (ADR-001), so something has to tie the two. What names a repository is its `origin`, the address of its remote, which is the same in every worktree, and in every clone unless somebody wrote it in another way, as with an SSH alias, another name for the host in the configuration of SSH. But xp first has to know in which checkout the user is. At the command line it is the folder where they are. As a server it is less clear, because it is the assistant that starts it, once, and the session of work may later enter another worktree. Two spikes, experiments made to learn before deciding, saw how Claude Code and Codex do it: the process is born in the folder of the session, and neither starts it again when the session changes folder.

The question is: **how does xp know which repository a session is about?**

## Alternatives considered

**The assistant says it, with the path of the checkout in every call.** It is always right, also when the session moves. Rejected: it costs an argument in every call, and the assistant can get it wrong. It was not built, and stays as what to do if xp cannot learn the folder by itself with some assistant.

**The protocol says it.** MCP has a list of folders, the roots, that the client gives to the server. Rejected: it is deprecated in the protocol since 2026-07-28, Codex answers an empty list, and the library waits forever for a client that does not answer.

**The assistant's environment says it,** in the variable `CLAUDE_PROJECT_DIR`. Rejected: only Claude Code sets it.

**xp looks at where it was born.** The folder of its process is in the checkout, and git says the rest. **Chosen,** because it works the same with both assistants and at the command line, and asks nothing of anybody.

## Decision

xp takes the folder where it started, asks git for the top of that checkout and for its `origin`, and with the `origin` finds the records, whose folder has the names of the organization and of the repository that are in that address (ADR-007). The host is not in that name, so a clone by an SSH alias comes to the same folder. The record of a project may say its repository with the host, and when that is not the one of the `origin` xp refuses the project and names both, for the user to say whether they are one repository and, if they are, to correct the `origin` or the record. A server does all this until it finds a repository, and then keeps it while it runs, also when the session goes to another repository. It asks git again only after such a refusal, since the `origin` may have been corrected.

**Seeing one checkout is enough, because xp writes nothing in it.** The session may be in another worktree than the one where the server was born, and a server that wrote in the files of the code would write in the wrong one. So neither the server nor the command line writes them. The server reads only the ones that govern the code, when they live there (ADR-002): the document of the project, the decisions and the contract, the rules that every agent follows. Since they may say something else in another worktree, its answer says from which folder and branch they were read. The command line reads those of the checkout where the user is, also to check the form of the decisions (ADR-013), and `xp setup` reads there also how the assistants and mise, a program that installs tools, are configured, to tell the user what is missing for them to find xp. Of each of these documents the server answers the text, when it is asked for by its name, and a path relative to the root of the repository, and the assistant, which knows where it is, resolves it there, to change the file or to read the one of its own worktree. That is why the server does not have to start again when the session changes worktree.

**Without an `origin` there is no answer, and xp invents none.** It refuses, says what is missing and creates nothing. An `origin` that cannot name a repository is refused too, without being shown, because an address may have a credential in it.

## Consequences

- In whichever worktree the session is, the repository and its records are the same.
- A repository just created, with no remote yet, cannot use xp until it has an `origin`. A map made by hand, from folder to repository, was left for when a real project needs it.
- The owner of xp accepted the relative paths as a strategy to try, on the condition of testing it with the worktrees of Claude Code, of Codex and of git. No record says yet that all three were tested.
- What the server knows is of the checkout where it was born; anything that depends on the current one is for the assistant to do.
- `XDG_DATA_HOME`, the variable by which a user moves the folder where programs keep their data, is not followed, because Codex does not hand it to the server, and the records of one project would be in two places depending on who calls.

## Revisions

- **2026-12-16:** the configuration file of each machine says where the records are (ADR-002).
- **2026-12-17:** the git of the checkout is also asked whether what looks like a commit, in the text of an item of the backlog, is one.
- **2026-12-21:** the home folder of the user, where the records are unless the configuration says otherwise, is on Windows the one that git and the assistants use there.
- **2026-12-23:** the text is led by the question that it answers.
- **2026-12-25:** the server asks for the `origin` again after it refused a project of another repository; it reads the documents that govern the code, which before it did not, and says from where; another title.
