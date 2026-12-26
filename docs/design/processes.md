# The programs that xp starts

Supports [ADR-008](../decisions/ADR-008-writing-the-records.md).

## What is started as a tree

git and pre-commit start other programs: git its sh and its ssh, pre-commit each hook, and on Windows the git of the `PATH` is itself a program that starts git. So what ends at a limit, the 20 seconds of the hooks or the one of the network (ADR-011), is the whole tree, and never the first program alone. Three kinds of program are started in one place, `internal/tree`: the gits that xp runs in the repository of the records, those of a write among them, the git of the network, and `pre-commit run`. What needs neither the tree nor the lock is started apart: `ps` where there is no `/proc`, which looks for a living git under the lock; the cleaning that git decides on after a write; the `pre-commit install` and `install-hooks` of `xp setup`; the git that reads the repository of the code; the `--version` that the server asks of its own binary; and the editor of the person. None of them is handed the lock. The limits are the same on every system, and so is what xp says when one is reached.

At the limit of the network Windows ends the tree at once, since it has no way to ask a tree to end. A git that is asked takes its own lock files away, and one that ends at once may leave them, which the next command meets as those of any git that was killed: such a lock is likelier there.

A library of git in place of the program was not adopted: the person uses the same repository with git, whose locks and rules xp has to share.

## A limit on Linux and macOS

On Linux and macOS a program that runs under a limit, and only such a one, has a group of processes of its own, with no terminal. At the limit of the hooks the group is killed. At the one of the network it is asked to end, and what is left a second later is killed. The lock of the records goes along with every git of a write and the one of the project with `pre-commit run`, under a limit or not, so what outlives an xp that was killed still keeps the next write waiting.

## The jobs on Windows

On Windows a lock is of the process that took it, and a program is started with no file but its three standard ones, so the lock goes along with nothing: a write starts git without it. What stands for it is a Job Object for each program, which only xp holds. The program is started suspended, put in the job and resumed, so nothing that it starts is in no job. The job is ended at the limit, and Windows closes it when xp ends, killed or not, which ends all that is in it: nothing that was started so outlives xp, so nothing is left to wait for. The job of a command is also closed when the command returns, which ends whatever the command left at work in the background; on Linux and macOS that goes on. `pre-commit run` is started so too, and each hook that it starts is in its job, which ends whole at the 20 seconds; a test starts a program as the hooks are started, under the lock, and the program does not find the file of the lock among its own handles. Between its start and that job a program is in no job of a command, and an xp that was killed there would leave it suspended for good, with nobody to resume it: a git that never ran. So xp itself is in a job of its own, which only it holds, from before the first program that `program.Command` starts. A program is born in the job of who starts it, and the job of a command is inside that one, so Windows ends with xp, killed or not, all that xp starts from then on, at whatever moment. The editor alone is started outside that job: it may be a window that the person keeps open, with other files, after xp ended. Where Windows refuses xp that job, all is as without it.

The editor is outside the job of xp, and with it outside the jobs around xp, up to the first that lets no program leave.

What xp started in its job ends with it also when xp ends well. xp waits for each program that it starts, the cleaning of git too, so only what one of them left at work in the background is cut short there.

Other ways to end what xp started on Windows were weighed:

- xp itself in a job in place of the job of each program — not adopted so, and since 2026-12-23 adopted beside it: a limit still needs a job for each command, since ending the job of xp ends xp, and the editor that the person leaves open after `xp edit` has to be started outside it.
- Each program started inside the job of its command by a call of the system, in place of the start that Go has — not adopted: it is the whole start of a program written again, its pipes, its environment and its command line, and a program that xp starts with no job of a command, as the cleaning of git, would still be left.
- `taskkill /T` at a limit — rejected: it is one more program to call, it took 58 to 117 ms where the job took 5, and it does nothing for an xp that was killed.

## The cleaning of git after a write

The cleaning that git decides on after a write is started after the lock was given back, with no lock and in no job of a command, so on Linux and macOS it goes on after an xp that was killed. On Windows it is in the job of xp itself and ends with it: a cleaning that was killed loses nothing that git keeps, and what it leaves is what any git that was killed leaves. xp starts `git gc --auto` only when git would find work by the limits that git counts itself: more loose objects in `objects/17` than `gc.auto` allows there, or more packs without a `.keep` than `gc.autoPackLimit`, both at the values of git when nothing sets them. When the configuration of the repository has a section `gc`, or an `include` or `includeIf` that may bring one, or the repository has a `config.worktree`, or its configuration cannot be read, xp starts it and git decides. Each start of git costs tens of milliseconds on Windows, the suite started git some 170 thousand times, and after most writes git would do nothing.

## A git at work in the repository

Each system publishes the name of the processes that run, the number of each and the number of the one that started it:

- On Linux `/proc/<number>/stat` has them, and `/proc` also says where each git works: one is at work in the repository when its folder is there or its arguments name it, and not when they name a folder whose name only starts the same. One that the hooks of another write started works in `.git/xp-check-<project>`, a repository of its own, and does not count.
- On macOS `ps` lists them, and does not say where a git works, so any that runs counts, also one that the hooks of another write started: each of those ends in a moment, and xp takes the lock away the first time that it finds none.
- On Windows a snapshot of the system (`CreateToolhelp32Snapshot`) lists them and nothing else, so there too any `git.exe` that runs counts; `ps` is neither called nor asked about there.

When no such git runs, a lock is of a git that was killed and is taken away. When one runs, xp waits for up to 10 seconds, looks once more, and then refuses, naming each such git, its process and who started it, by the name that the list has for that number, or saying that who started it no longer runs. On Linux only the gits that work in the records are named; on macOS and on Windows all that run are, and the refusal says that xp does not look where a git works. So the person can tell the git of an editor or of a terminal from one that a killed program left, and end the one of the records or wait for it. Whoever started it, a git that runs is never taken for one that holds no lock.

Linux and macOS give a process whose starter ended to process 1, which in a container may be the very one that started it, so of such a git the refusal says both. Linux may give it to another process that asked for that, such as the `systemd` of the person, and then that one is named.

Linux hides where the git of another user works, and a git may begin after the list was made. So on Linux and macOS a lock of less than 2 seconds is left, and the write refused, also when no git is found at the end of the wait.

xp waits for another git at work in the repository, and removes only a lock that no living git holds. During a merge, a cherry-pick or a rebase no record is written, and xp says how to go on; `xp sync` concludes a merge that is open.

xp opens no other process to read its memory, on any system, by no call of the system and no tool that does it for xp: a right to read the other programs of the person is one that a program that spies asks for. It reads only what the system publishes about the processes that run, and that is not the same everywhere. On Linux `/proc` says the folder and the arguments of each git; its variables are in its memory and may hold a secret, so xp does not read them. A git that works from another folder, and that only a variable such as `GIT_DIR` ties to the records, is then not seen, and a lock that it has held for 2 seconds is taken for one left behind; every git that xp starts there, works from a folder of the records, but the `git init` that creates them, which names it. On macOS `ps` does not. Windows says where a git works, with what arguments and variables, only to who opens the process to read its memory. So on macOS and on Windows a git of another repository, or of an editor that runs git by itself, keeps a lock left behind: xp then waits in vain for those 10 seconds and refuses.

Other ways to know which git holds a lock on Windows were rejected:

- Reading where a git works, its folder or its command line, from the memory of the process: xp reads the memory of no other process.
- Telling a git that a killed xp left from the others by the number of who started it, which each xp would write in the records: Windows may give the number of a process that ended to another, so a git of the person could be taken for one that never ran, and its lock taken away. For the same reason the name that a refusal gives of who started a git is the one of the process that has that number now.
- `tasklist.exe` to list the gits: it is one more program to start, which takes tens of milliseconds there, and its output is translated into the language of the system.

## When xp is killed

On Linux and macOS nothing ends with xp. What a write starts takes a lock of xp along, a git the one of the records and the hooks the one of their project, so what outlives an xp that was killed still keeps the next write waiting, and the records are safe. Its limit is gone with xp: a hook that hangs keeps the lock, so each next write of that project waits for it and gives up, saying that the process that started it ended, until a person ends the hook; the other projects go on, unless the hook ran under the lock of the records ([when it does](writing.md#the-locks)), and a reading [is still answered](writing.md#a-reading-while-another-writes). The git of the network takes no lock along, and goes on by itself. Tests show a git, and a hook, that go on and keep the lock; none shows the git of the network.

On Windows what xp started ends with it, except the editor ([the jobs](#the-jobs-on-windows)), and except where Windows refused xp its own job ([a program left suspended](#a-program-left-suspended)). Having the same on Linux and macOS was not tried: Linux has a signal for the death of who started a program, which reaches that program alone and not the tree, and macOS has none, so it would take a process that watches.

## When xp is killed on Windows

When xp is killed on Windows, the system frees its lock and closes its jobs in no order that it promises, and a tree took about 5 ms to end when it was measured. A command that takes the lock in that time runs beside a git that is ending. It meets what it meets with a git of the person, which takes no lock of xp either. A lock of git that is less than 2 seconds old is waited for, far longer than the tree lives. A git that takes its lock after the command looked makes the git of the command fail, and the write is done again from what is there. A commit that it concludes then is found as one that a person made meanwhile. And what the tree leaves when it ends is what a command killed at that moment leaves. With the hooks, the folder of the check cannot be removed while a hook of the killed xp still has it open, so one command of the same project may fail then with the error of the system, having changed nothing.

This was reasoned from the code and proven by no run, since no test makes the window happen; nothing closes it.

## A program left suspended

An xp that is killed on Windows between the start of a program and the job of its command leaves that program suspended. Where Windows refused xp its own job, and with an xp of a release before that job, such a program outlives xp and does not end by itself: it runs nothing, it holds its working folder, most often one of the repository of the records, so that Windows lets nobody rename or remove that folder, and when it is a git, a command that meets a lock left behind finds it among the processes.

In the CI, tests that kill commands at random met a `git.exe` still there after the whole limit, [started by a process that no longer ran](https://github.com/br-arruda/xp-mcp-server/actions/runs/51284343212/job/158419477920); no run showed it suspended, which was reasoned from the code. A test on Windows now kills an xp in that instant and looks for what is left.
