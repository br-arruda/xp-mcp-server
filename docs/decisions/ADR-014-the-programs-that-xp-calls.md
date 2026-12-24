# ADR-014 — The programs that xp calls

**Date:** 2026-12-16

**Status:** Accepted — extends ADR-003, where it was written until 2026-12-23. Last revised on 2026-12-23 ([revisions](#revisions)).

## Context

xp keeps the records of the work in a repository of git, and does it with the `git` that is installed on the machine (ADR-003). Where the person accepted the checks of the records it also runs `pre-commit` (ADR-012). So xp starts programs that it did not bring, with the rights of the person, many times a day, and often with nobody looking, since it is the assistant that calls it. The name `git` does not say which file runs: that depends on the `PATH`, which other programs change, and on Windows the system looks first in the folder where one is, which may be a repository that somebody else wrote.

The question is: **who chooses the programs that xp runs?**

## Alternatives considered

**The `PATH`, at each run.** It is what every program does, and there is nothing to configure. Rejected: whoever changes the `PATH`, or a folder in it, would choose in silence what xp runs.

**xp, by rules on where a program may be.** It would refuse one inside the repository of the code, or in a folder that others can write. It protects also who does not read what is asked. Rejected: where the programs are is a choice of the person, and there are good reasons for each of those places.

**The person, once, for each program.** xp shows what it found, with its whole path, and runs that one from then on. **Chosen,** because it is the only one where what runs is what somebody saw.

## Decision

The first project of a machine shows the programs that were found and asks. The answer is kept in the file of the machine (ADR-002), and xp calls each program by that whole path. Any path that can be executed is accepted.

**A change is asked about, and not followed.** When the `PATH` starts to find another program, xp says so and goes on with the confirmed one until the person answers. When the confirmed one is gone, nothing runs in its place. There is no flag that accepts whatever is found, because what is kept would not be what the person was shown.

**An assistant does not answer for the person.** Only a command that writes asks, and only at a terminal. The server says what was found, and takes a path only as something that the person said yes to.

**What is found by chance is not offered.** xp looks only in the folders that the `PATH` names, on every system, so a `git.exe` left in a repository is never the one found. One that came through a relative entry of the `PATH` is not used before it is confirmed.

**The editor is named, and not confirmed.** The person writes its name in the file of the machine, or in `VISUAL` or `EDITOR`, as for git, and it opens in front of them. xp starts it with no shell, so that what is in those variables is a program with its arguments and never code ([design](../design/editing.md#how-the-editor-is-started)).

## Consequences

- An update that moves a program to another folder, as a manager of versions does, makes xp ask again.
- On a machine where nothing was confirmed, xp works with what the `PATH` finds, except to create a project.
- A value of `EDITOR` that only a shell understands does not open, and the message says how to name the editor.
- Two programs run without being confirmed. One is `tmux info`, which a library of the terminal calls inside tmux to know how many colors there are, with no way to turn it off. The other is xp itself, which the server asks for its version when its file changes.

## Revisions

- **2026-12-17:** `pre-commit` is one of the programs.
- **2026-12-21:** the editor is started with no shell; before, through `sh`, which Windows does not have.
- **2026-12-23:** on Windows the folder where xp runs is not looked into; a decision of its own, taken out of ADR-003.
