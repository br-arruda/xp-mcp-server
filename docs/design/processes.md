# The programs that xp starts

Supports [ADR-008](../decisions/ADR-008-writing-the-records.md).

## What is started as a tree

git and pre-commit start other programs: git its sh and its ssh, pre-commit each hook, and on Windows the git of the
`PATH` is itself a program that starts git. So what ends at a limit, the 20 seconds of the hooks or the one of the
network (ADR-011), is the whole tree, and never the first program alone. Three kinds of program are started in one
place, `internal/tree`: the gits that xp runs in the repository of the records, those of a write among them, the git of
the network, and `pre-commit run`. The others are started as before: `ps` where there is no `/proc`, which looks for a
living git under the lock, the cleaning that git decides on after a write, and the `pre-commit install` and
`install-hooks` of `xp setup`. None of them was ever handed the lock on Linux or macOS either. The limits are the same
on every system, and so is what xp says when one is reached.

## A limit on Linux and macOS

On Linux and macOS a program that runs under a limit, and only such a one, has a group of processes of its own, with no
terminal. At the limit of the hooks the group is killed. At the one of the network it is asked to end, and what is left
a second later is killed. The lock of xp goes along with every git of a write and with `pre-commit run`, under a limit
or not, so what outlives an xp that was killed still keeps the next command waiting.

## The jobs on Windows

On Windows a lock is of the process that took it, and a program is started with no file but its three standard ones, so
the lock goes along with nothing: a write starts git without it. What stands for it is a Job Object for each program,
which only xp holds. The program is started suspended, put in the job and resumed, so nothing that it starts is in no
job. The job is ended at the limit, and Windows closes it when xp ends, killed or not, which ends all that is in it:
nothing that was started so outlives xp, so nothing is left to wait for. The job of a command is also closed when the
command returns, which ends whatever the command left at work in the background; on Linux and macOS that goes on.
`pre-commit run` is started so too, and each hook that it starts is in its job, which ends whole at the 20 seconds; a
test starts a program as the hooks are started, under the lock, and the program does not find the file of the lock among
its own handles. Between its start and that job a program is in no job of a command, and an xp that was killed there
would leave it suspended for good, with nobody to resume it: a git that never ran. So xp itself is in a job of its own,
which only it holds, from before the first program that `program.Command` starts. A program is born in the job of who
starts it, and the job of a command is inside that one, so Windows ends with xp, killed or not, all that xp starts from
then on, at whatever moment. The editor alone is started outside that job: it may be a window that the person keeps
open, with other files, after xp ended. Where Windows refuses xp that job, all is as without it.

The editor is outside the job of xp, and with it outside the jobs around xp, up to the first that lets no program leave.

## The cleaning of git after a write

The cleaning that git decides on after a write is started after the lock was given back, with no lock and in no job of a
command, so on Linux and macOS it goes on after an xp that was killed. On Windows it is in the job of xp itself and ends
with it: a cleaning that was killed loses nothing that git keeps, and what it leaves is what any git that was killed
leaves. xp starts `git gc --auto` only when git would find work by the limits that git counts itself: more loose objects
in `objects/17` than `gc.auto` allows there, or more packs without a `.keep` than `gc.autoPackLimit`, both at the values
of git when nothing sets them. When the configuration of the repository has a section `gc`, or an `include` or
`includeIf` that may bring one, or the repository has a `config.worktree`, or its configuration cannot be read, xp
starts it and git decides. Each start of git costs tens of milliseconds on Windows, the suite started git some 170
thousand times, and after most writes git would do nothing.

## A git at work in the repository

- On Linux a git is at work in the repository when `/proc` says that a process named git has its folder, its arguments
  or its variables there; on macOS, with `ps`, when any process named git runs.
- On Windows a snapshot of the system (`CreateToolhelp32Snapshot`) lists the processes by the name of their program,
  their number and the number of the process that started each, and nothing else; `ps` is neither called nor asked about
  there. When no `git.exe` runs, the lock is of a git that was killed and is taken away, as on Linux. When any runs, xp
  waits within the same limit and then refuses, naming each `git.exe`, its process and who started it, by the name that
  the list has for that number, or saying that who started it no longer runs. So the person can tell the git of an
  editor or of a terminal from one that a killed program left, and end the one of the records or wait for it. Whoever
  started it, a git that runs is never taken for one that holds no lock.

## When xp is killed on Windows

When xp is killed on Windows, the system frees its lock and closes its jobs in no order that it promises, and a tree
took about 5 ms to end when it was measured. A command that takes the lock in that time runs beside a git that is
ending. It meets what it meets with a git of the person, which takes no lock of xp either. A lock of git that is less
than 2 seconds old is waited for, far longer than the tree lives. A git that takes its lock after the command looked
makes the git of the command fail, and the write is done again from what is there. A commit that it concludes then is
found as one that a person made meanwhile. And what the tree leaves when it ends is what a command killed at that moment
leaves. With the hooks, the folder of the check cannot be removed while a hook of the killed xp still has it open, so
one command may fail then with the error of the system, having changed nothing.

## A program left suspended

An xp that is killed on Windows between the start of a program and the job of its command leaves that program suspended
([ADR-008](../decisions/ADR-008-writing-the-records.md)). Where Windows refused xp its own job, and with an xp of a
release before that job, such a program outlives xp and does not end by itself: it runs nothing, it holds its working
folder, most often one of the repository of the records, so that Windows lets nobody rename or remove that folder, and
when it is a git, a command that meets a lock left behind finds it among the processes.
