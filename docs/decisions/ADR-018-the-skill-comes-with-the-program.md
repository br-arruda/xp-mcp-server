# ADR-018 — The skill comes with the program

**Date:** 2026-12-15

**Status:** Accepted — it was in ADR-010 until 2026-12-23. Last revised on 2026-12-23 ([revisions](#revisions)).

## Context

An AI assistant uses xp guided by a skill, a set of texts that it reads from a folder of the user, and by two agents, one that writes code and one that reviews it. The skill tells how to use the tools of the server of xp, which the assistant calls, so the two have to speak of the same thing. Each is in its own place on the machine, and an update of the program did not touch the skill. It was seen what happens when they part: the command line went to a new version in the middle of a session whose skill was the one of before, a command that the skill named was gone, and the assistant had to learn the new rules from the refusals, with nothing to warn of it.

The question is: **how does the skill reach a machine, and stay in step with the program?**

## Alternatives considered

**From a clone of the repository.** The skill is a folder of files, and a link to it is always up to date for who changes it. Rejected by the owner: who installs xp from a release would get a server with nothing to tell the assistant how to use it.

**Inside the program, and installed when the user asks.** The binary carries the skill of its own commit, and a command writes it. Both say their version, and the assistant tells the user when they differ. It was so for some days. Rejected: at each update somebody has to remember a second command, and until then the two disagree.

**Inside the program, which keeps it up to date.** The user installs it once, and the first command of a new version writes it again. **Chosen,** because one update is then an update of everything.

## Decision

xp carries its skill and its agents, and `xp setup` puts them where Claude Code and Codex look for them: the skill is written in the folder of one, and the folder of the other has a link to it, or a copy on Windows. From then on they follow the program: the first command after an update installs them again, and says so in one line.

**xp touches only what it installed.** The folder and the files that it writes have a mark. Anything else in those places, such as a skill that the user wrote with the same name, is refused and stays as it is. A person who wants both gives another name to the one of xp.

**By itself it never goes back.** The first command of a version leaves alone the skill of a later one, so two projects that use two versions of xp on one machine do not make it be rewritten in turns. In the same way, a build of development updates by itself only the skill of another such build, and a release only the one of a release. `xp setup`, which the user runs on purpose, installs the skill of its own version over any of them.

**The server only tells.** It runs with nobody at a terminal, so it writes no skill: it says in its answers that the versions differ, and the command that solves it. It also says when its own binary is no longer the one on disk, and that restarting the assistant puts the new one in use.

## Consequences

- xp writes in the folders of the assistants of the user, but only after they ran `xp setup` once.
- A correction of the skill reaches the user only with a release.
- xp knows the folders of two assistants. Another one needs a change in the program.
- Only an administrator, or the mode for developers, can make a link on Windows, so there the folder of each assistant has a copy of the skill.
- A session that is open goes on with the skill that it has already read.

## Revisions

- **2026-12-16:** the skill and the server say their versions.
- **2026-12-20:** the first command of a new version installs the skill again; `xp setup` installs it, in the place of `xp install skill`; a second skill, a small one that sends an idea to the backlog, is installed with it.
- **2026-12-22:** the skill is installed on Windows.
- **2026-12-23:** a decision of its own, taken out of ADR-010.
