# ADR-014 — The programs that xp calls

**Date:** 2026-12-16

**Status:** Accepted — extends ADR-003, where it was written until 2026-12-23. Last revised on 2026-12-28 ([revisions](#revisions)).

## Context

xp keeps the records of the work in a repository of git, and does it with the `git` that is installed on the machine (ADR-003). Where the user accepted the checks that xp offers for what enters the records, it also runs `pre-commit` (ADR-012), and on macOS, which has no `/proc`, it runs `ps` to see whether a git is at work. So xp starts programs that it did not bring, with the rights of the user, many times a day, and often with nobody looking, since it is an AI assistant that calls it. The name `git` does not say which file runs: that depends on the `PATH`, which other programs change, and on Windows the system looks first in the folder where one is, which may be a repository that somebody else wrote.

The question is: **who chooses the programs that xp runs?**

## Alternatives considered

**The `PATH`, at each run.** It is what every program does, and there is nothing to configure. Rejected: whoever changes the `PATH`, or a folder in it, would choose in silence what xp runs.

**xp, by rules on where a program may be.** It would refuse one inside the repository of the code that is being worked on, or in a folder that others can write. Rejected: where the programs are is a choice of the user.

**The user, once, for each program.** xp shows what it found, with its whole path, and runs that one from then on. **Chosen,** because it is the only one where what runs is what somebody saw.

## Decision

`xp setup`, the command that prepares a machine, shows the programs that it found, and asks. The user may leave the answer for later, and then the command that creates the first project asks, when `git` is not confirmed yet. The answer is kept in the configuration file of that machine (ADR-002), and xp calls each program by that whole path. Any path that can be executed is accepted.

**A change is asked about, and not followed.** When the `PATH` starts to find another program, xp says so and goes on with the confirmed one until the user answers. When the confirmed one is gone, nothing runs in its place. There is no flag that accepts whatever is found, because what is kept would not be what the user was shown.

**An assistant does not answer for the user.** Only a command that writes asks, and only at a terminal. The server of xp, which is what an assistant calls, has nobody to ask: it tells the assistant what was found, and to ask the user, and takes a path as one that they said yes to. It cannot check that they did.

**What is found by chance is not offered.** xp looks only in the folders that the `PATH` names, on every system, so a `git.exe` left in a repository is never the one found. One that came through a relative entry of the `PATH` is not used before it is confirmed.

**The editor is named, and not confirmed.** The user writes its name in the file of the machine, or in `VISUAL` or `EDITOR`, the variables that git reads for the same, and it opens in front of them. xp starts it with no shell, so that what is in those variables is a program with its arguments and never code ([design](../design/editing.md#how-the-editor-is-started)).

## Consequences

- An update that moves a program to another folder, as a manager of versions does, makes xp ask again.
- On a machine where nothing was confirmed, xp works with what the `PATH` finds, except to create a project.
- A value of `EDITOR` that only a shell understands does not open, and the message says how to name the editor.
- Besides the editor, two programs run without ever being confirmed. One is `tmux info`, which a library of the terminal calls inside tmux to know how many colors there are, with no way to turn it off. The other is xp itself, which the server asks for its version when its file changes.

## Revisions

- **2026-12-17:** `pre-commit` is one of the programs.
- **2026-12-21:** the editor is started with no shell; before, through `sh`, which Windows does not have.
- **2026-12-23:** on Windows the folder where xp runs is not looked into; a decision of its own, taken out of ADR-003.
- **2026-12-28:** `xp setup` asks too; before, only the command that creates the first project did, so an assistant was refused on a machine that had just been prepared.
