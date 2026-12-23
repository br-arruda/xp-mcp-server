# The programs that xp starts

Supports [ADR-008](../decisions/ADR-008-writing-the-records.md).

## What is started as a tree

Three kinds of program are started in one place, `internal/tree`: the gits that xp runs in the repository of the
records, those of a write among them, the git of the network, and `pre-commit run`. The others are started as before:
`ps` where there is no `/proc`, which looks for a living git under the lock, the cleaning that git decides on after a
write, and the `pre-commit install` and `install-hooks` of `xp setup`. None of them was ever handed the lock on Linux or
macOS either.

## A limit on Linux and macOS

On Linux and macOS a program that runs under a limit has a group of processes of its own
([ADR-008](../decisions/ADR-008-writing-the-records.md)). At the limit of the hooks the group is killed. At the one of
the network it is asked to end, and what is left a second later is killed.

## The jobs on Windows

On Windows each program that is started as a tree is in a Job Object, which only xp holds
([ADR-008](../decisions/ADR-008-writing-the-records.md)). The program is started suspended, put in the job and resumed,
so nothing that it starts is in no job. The job of a command is also closed when the command returns, which ends
whatever the command left at work in the background; on Linux and macOS that goes on. `pre-commit run` is started so
too, and each hook that it starts is in its job, which ends whole at the 20 seconds; a test starts a program as the
hooks are started, under the lock, and the program does not find the file of the lock among its own handles. xp itself
is in a job of its own, which only it holds, from before the first program that `program.Command` starts. A program is
born in the job of who starts it, and the job of a command is inside that one, so Windows ends with xp, killed or not,
all that xp starts from then on, at whatever moment. Where Windows refuses xp that job, all is as without it.

## The cleaning of git after a write

xp starts `git gc --auto` only when git would find work by the limits that git counts itself: more loose objects in
`objects/17` than `gc.auto` allows there, or more packs without a `.keep` than `gc.autoPackLimit`, both at the values of
git when nothing sets them. When the configuration of the repository has a section `gc`, or an `include` or `includeIf`
that may bring one, or the repository has a `config.worktree`, or its configuration cannot be read, xp starts it and git
decides.

## A git at work on Windows

On Windows a snapshot of the system (`CreateToolhelp32Snapshot`) lists the processes by the name of their program, their
number and the number of the process that started each, and nothing else; `ps` is neither called nor asked about there.
When a `git.exe` runs, xp waits within the same limit and then refuses, naming each `git.exe`, its process and who
started it, by the name that the list has for that number, or saying that who started it no longer runs.

## When xp is killed on Windows

A command that takes the lock while the tree of an xp that was killed is ending runs beside a git that is ending
([ADR-008](../decisions/ADR-008-writing-the-records.md)). It meets what it meets with a git of the person, which takes
no lock of xp either. A lock of git that is less than 2 seconds old is waited for, far longer than the tree lives. A git
that takes its lock after the command looked makes the git of the command fail, and the write is done again from what is
there. A commit that it concludes then is found as one that a person made meanwhile. And what the tree leaves when it
ends is what a command killed at that moment leaves. With the hooks, the folder of the check cannot be removed while a
hook of the killed xp still has it open, so one command may fail then with the error of the system, having changed
nothing.

## A program left suspended

An xp that is killed on Windows between the start of a program and the job of its command leaves that program suspended
([ADR-008](../decisions/ADR-008-writing-the-records.md)). Where Windows refused xp its own job, and with an xp of a
release before that job, such a program outlives xp and does not end by itself: it runs nothing, it holds its working
folder, most often one of the repository of the records, so that Windows lets nobody rename or remove that folder, and
when it is a git, a command that meets a lock left behind finds it among the processes.
