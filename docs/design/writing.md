# Writing the records on one host

Supports [ADR-002](../decisions/ADR-002-storage-configuration.md), [ADR-008](../decisions/ADR-008-writing-the-records.md), [ADR-018](../decisions/ADR-018-the-skill-comes-with-the-program.md).

## The commit of a write

Each write of xp is one commit ([ADR-008](../decisions/ADR-008-writing-the-records.md)), of the paths it changed and no other, by the author `xp`. Its message says the project, the iteration, the item and what changed. xp commits with no signature, hook or conversion of line ends, whatever the git of the person is set to do; the hooks that the person accepted it calls by itself ([ADR-012](../decisions/ADR-012-checking-what-enters-the-records.md)).

A file in the folder that is not of a record is never committed by xp, except the ones that xp itself keeps at the root: the `.gitignore`, the two files of the hooks and `xp-model`. A command that was killed leaves the records readable, and the next one finishes or sets aside what it left.

## What was recorded is on the disk

When xp says that a change was recorded, it is on the disk, so that a power cut does not lose it. The git that writes the records, exchanges them or cleans after a write is told to wait for the disk for the objects and for the references (`core.fsync=committed,reference`). On macOS git does not wait unless it is told how, so there alone it is also told `core.fsyncMethod=fsync`; on Linux and Windows that is what it does by itself. In the folder where the hooks look at a change ([how](hooks.md#how-a-write-goes-through-the-hooks)), which is thrown away, git waits for none (`core.fsync=none`, and on Windows `core.fsyncObjectFiles=false` too, without which the git of there waits for each object): on one Linux machine that was 16 of the 24 waits of a write.

`batch`, which waits once for all the loose objects of an operation, was not adopted: [the documentation of git](https://github.com/git/git/blob/v2.55.0/Documentation/config/core.adoc?plain=1#L689-L704) says that on macOS it is as safe on HFS+ and APFS alone, and the folder of the records may be on another disk.

## What goes in a commit

With the hooks accepted, a commit of xp has the very text that they saw. Git reads a file by itself, at `git add` and again at `git commit --only`, and an editor may save right before each. So xp puts those texts in a folder apart, `.git/xp-commit`, and has git take them from there, with that folder as its `GIT_WORK_TREE` for these two commands and for the `git hash-object` told below. What a write moves was committed right before, so git compares the file with what it has, with the attributes of its place, and the write is made again when a save came in between. The file then goes as it is in the folder, so no encoding and no end of line is converted twice. A file that was saved meanwhile stays as the person left it, and goes through the hooks in the next write. The rest is as from the folder of the records: the same number of starts of git, except one more for a move, the modes, and the attributes, whose files are laid there too. The files there have an old time, so that git never takes a later save for what it has in the index.

Two other ways were rejected. An index made from the objects of the texts takes several starts of git more in each write, which are slow on Windows. To look at the commit after it was made leaves the secret in the objects of git, and in the history when xp is killed in between.

Without the hooks git reads the folder of the records. With them it does so only for a move that takes along the folder of another repository, of which git records only the commit. When such a folder changed or is gone, the hooks cannot look into it, so the write is refused, naming the folder, until the person commits it with git or restores it. A filter of git that the person set up in the configuration of the records with a relative path is not found from `.git/xp-commit`: give it a whole path.

## What was changed by hand

What was changed by hand is committed first, apart from the write ([ADR-008](../decisions/ADR-008-writing-the-records.md)): by iteration, with each spike and its code in a commit of its own. A record with a problem waits for its correction and holds back no other.

Putting the changes by hand inside the commit of the next write was rejected: the history would say that xp made them.

## The code of a spike that git ignores

xp never commits the code of a spike that git ignores ([ADR-008](../decisions/ADR-008-writing-the-records.md)). Git is asked, with the configuration of the person, so every `.gitignore` from the spike up and the rules they have for all their repositories count; what git already has is not ignored. Those files go along uncommitted when the spike moves or its number or the one of its iteration changes, here or by what another host did, go over no other file, and are not in what `xp edit` opens. A move or a sync after which git would no longer ignore them is refused before it changes anything, and the names of the files are said. When the sync opens a merge to solve, they go when `xp sync` concludes it, or with the next write or sync when the person did so with git. When another host took out the folder of the spike, they stay where they are, and a folder with no file at all is removed. One that the person took out of git with `git rm --cached` is committed as taken out. In a folder that was edited, the rules in place and the ones saved with it both count. When the person takes a rule out, what it ignored is code as any other, and the next write commits it; on another host, the sync that brings that stops, as above.

## The default gitignore

The default is a `.gitignore` at the root of the repository of the records. xp writes it before its first commit, or, where there is none, before the next one, in a commit of its own, so that nothing changed by hand goes in before it. A reading writes no default. The text of one that is there is never changed, and it is committed as it is, whoever wrote it, before anything else at each write and each join with the remote: one that stayed uncommitted would stop the join, and moving it away would let out what it kept in. An empty one turns the default off, and a deleted one comes back as the default. When two hosts each got one, the default gives way to the other in the join, since nobody wrote it. It has no name of a common folder of code, such as `bin/` or `target/`: those go in the `.gitignore` of each spike. Nor does it take the folders back in with `!`, which would win over the rules of the person and over `.git/info/exclude`.

The default has the usual names of secrets, dependencies and caches. A record is written also when the person ignores it. An organization, a repository or a project with a name that the default has, such as `node_modules`, is ignored by it: a new record made there by hand is committed only when xp writes it, and what xp creates is committed as any other.

Keeping the default in `.git/info/exclude` or in the configuration of xp was rejected: it would not reach another host, and the person would not find it where git users look.

## A contradiction

A contradiction is shown as a problem and refuses nothing ([ADR-008](../decisions/ADR-008-writing-the-records.md)). An open item in a closed iteration, a discarded one in an iteration that ended as finished and a done one with no date are in files that can be read whole, and the commands can correct the first: they finish or discard the item, or move it once it is pending. So can they an item of the backlog that is in progress or insane, which has to be in an iteration: they move it to one, or put it back to pending or give it another priority. One that is done there, as when one host concluded what another took to the backlog, goes back by hand to the folder of the iteration where it was done, for no command moves what is closed.

A contradiction that refuses a write, as a broken file does, was rejected: the person would be locked out of the commands that correct it, and what was changed by hand would not be committed.

## Before a file is replaced

Nothing done by hand is overwritten with no commit ([ADR-008](../decisions/ADR-008-writing-the-records.md)). Right before a write, git itself is asked about the very paths it touches, also ignored ones, and the write is refused when one has a change that could not be committed. The content the write was made from is compared with the file again right before the new one takes its place; when it is another, the write is made again from what is there.

While a file is waited for on Windows ([below](#a-file-that-another-program-has-open-on-windows)), a person may save it, so it is compared again before each new try, also when it is to be removed, when a join brings it and when a write is undone. A move looks again whether something came to be at its destination. What it moves is not compared: a save goes along with it, in the commit of the move when no hooks were accepted, and in the next write otherwise.

## The locks

A write takes two locks ([ADR-008](../decisions/ADR-008-writing-the-records.md)), and the rest of xp the second alone:

1. The one of its project, `.git/xp-lock-<project>`, where the name of the project is a hash of its path, since the path may be too long for a name. It is held to the end of the write.
2. The one of the records, `.git/xp-lock`. Under it xp makes the repository ready, commits what was changed by hand, makes the change and refuses what it has to. Where the hooks have something to look at, it lets this lock go, runs them, takes the lock again and does the write from its start; with no hooks, the write ends in the first turn.

The second look trusts nothing of the first but two things, each only while what it came from is the same. What the hooks said counts for the very texts that they saw, before and after, and for the very files at the root that they ran with; anything else goes through them again. The change that was made is kept while every file, folder and name that it was made from answers the same: made again it would have another time in it, and would never be what the hooks saw. So what an xp of an earlier release writes in between, under the lock of the records alone, is seen as what a person changes is. After four runs of the hooks a write lets go no more: what they did not see yet they look at under the lock of the records, as an xp of an earlier release does, so that who saves all the time does not keep it from ending. Four are enough for what was changed by hand before the write, for the change, and for both once more after a save.

What is not of one project takes only the lock of the records and runs its hooks, when it has any, under it: the exchange with the remote, the conclusion of a merge, a new project, `xp setup`. The locks are always taken in one order, the one of the network, of the project and of the records, so no two commands wait for each other. The folder where the hooks look at a change is of the project too, `.git/xp-check-<project>`: an xp of an earlier release takes away `.git/xp-check`, the only one that it knows. One that a killed xp left is taken away by the next command that writes, in any project, once nobody holds the lock of its project.

Each lock is `flock` on its file, and the one of the records is taken alone to write and shared to read. The system frees it when the last process that holds it ends, killed or not: on Linux and macOS what a write started holds it too ([when xp is killed](processes.md#when-xp-is-killed)). No network is used under the lock of the records (ADR-011). On Windows it is `LockFileEx` on one byte far past the end of the same file, freed the same way: a lock there refuses the bytes it covers to who reads or writes them through another handle, so it covers none that a file has. Every lock of xp is taken in one place, `internal/lock`. On Linux and macOS it is `flock` on the same files and folders as before, so that an xp of an earlier release and a later one, at work on the same machine, keep each other out. A write that waits more than 30 seconds, at the two locks together, gives up and does not do what was asked; what was changed by hand may already be committed, because that comes first. A write has no limit of its own: to end a git in the middle of a commit costs more than to wait for it.

Who writes leaves in the file of each lock its process, the time, the project and the command, or the tool of the server, and empties the file before it gives the lock back. So one that gives up says who holds the lock and since when, and that the lock goes away by itself. When that process is no more, what holds the lock is something that it started, or an xp of an earlier release, and that is what is said. What is in the file counts only while the lock is held. An xp of an earlier release writes nothing there, nor takes out what a killed one left; when nothing is there, nobody is named.

A lock file created exclusively was rejected, because a crash leaves the lock behind.

One command at a time is at work with the remote, under a lock of its own, `.git/xp-network`, which is taken before the one of the records. So a command that finds another there, after its own write, goes on at once and waits for no turn in the records; what it wrote is sent by the other or by the next command.

## A reading while another writes

What only reads waits for the lock for 2 seconds, once in a command. Then it reads what was last committed, from the commit of `HEAD`, which git changes in one step, so it never shows half of a write. What is being written and what was changed by hand since are not there, and a notice says so and who writes. The exchange with the remote that comes before a reading is passed over, as when another command is at the remote. What is read to be written waits as a write does: made from the last commit, the write would be refused for a change that the other was making.

Waiting as long as a write does was how it worked, and was left: on a slow machine, one long write of any project kept every reading from being answered.

## The lock of a folder

The file of the host is replaced under a lock of its folder, and one run at a time installs a skill, holding the folder of the skills with a lock of the system ([ADR-018](../decisions/ADR-018-the-skill-comes-with-the-program.md)). Windows locks no folder, so there the lock is of the file `.xp-lock` inside it, which stays.

## A file that the system does not let xp change

When the system refuses to replace, to move or to remove a file of xp, the command fails naming the file, with the words of the system, and says that nothing was written and to try again once the file can be changed ([ADR-008](../decisions/ADR-008-writing-the-records.md)). What the write had already changed is undone, as told [below](#a-file-that-another-program-has-open-on-windows).

- On Linux and macOS that is a folder or a file with no permission, a disk that is read only and a file that is busy: `EACCES`, `EPERM`, `EROFS` and `EBUSY`. It is said at once, since none of them passes by itself in a moment. There it is the folder that says whether a file in it can be replaced, so a move names both its ends, and the same is said when xp cannot write what then takes the place of the file, create a folder for it, lay it in `.git/xp-commit`, or open the lock.
- On Windows it is a file that another program has open, which is waited for first, or one that is read only or protected.

In the exchange with the remote that follows a write, which was recorded by then, no refusal says that nothing was written or changed, nor to try again: it says that what was not exchanged yet waits, and when the next exchange goes on or to run `xp sync`.

## A file that another program has open on Windows

A file that another program has open on Windows is waited for 2 seconds, and then named. There a file that a program opened without letting it be deleted, as an antivirus, an indexer or an editor does, can be neither replaced nor removed, nor can a folder with such a file be moved: Windows answers `ERROR_SHARING_VIOLATION` or `ERROR_ACCESS_DENIED`. A record, the `config.toml` of the host (ADR-002), the folder of a skill and an agent (ADR-018) are put in their place, moved or removed in one place, `internal/inuse`, which on those two errors alone tries again every 50 ms. What a join and the exchange write in `.git` goes through it too, and so does taking out `.git/xp-joining` when the join is done, and `.git/xp-commit` and `.git/xp-check` before a write; nothing else that xp takes out of `.git` is waited for. Past 2 seconds the command fails, naming the file, saying that nothing was written and to try again; for `ERROR_ACCESS_DENIED`, which Windows also answers for a file that is read only or that an antivirus protects, it gives the words of the system and says that another program may have it open. The limit is the same for every file and nobody changes it. Linux and macOS replace a file that is open, so there nothing is tried again. What git writes is of git.

What the write had already changed is undone as for any other failure, and the file written beside it is removed, on every system, so the file of before is whole and the same command succeeds once the file is closed. The folder of a new spike, iteration or project is written whole in `.git/xp-new` and then moved, so there it is this folder that is held and named; what the system does not let xp remove of it stays there, out of the records. The undo, and each write until it is free, use another name beside it, `.git/xp-new-`, so what is still held stops neither, and the first write after it is free removes it. The undo removes only the files that the write created and that still have what it wrote, and only the folders that it created, once they are empty; one of these that is held is waited for as a file is, and named when it stays. An undo that could not go whole ends the command, with no other attempt, which would take what stayed for what a person did.

Only a join that a killed command left, or that git already has, because the branch moved or the merge to solve is open, is not undone, whatever made it fail: to git, a folder put back as it was would be of a person who takes back what the other host wrote, and the next sync would send that. There the message says that it stopped midway and that the next command finishes it, which leaves what a person changed since and tells once what the join has to tell. A merge that a command opened and did not tell is told by the next `xp sync`, and only a later one concludes it.

Such programs hold a file for some tenths of a second, so 2 seconds let them end without making a person wait for one that stays open, which only they can close. A write waits under the lock, so another command waits as long. Trying for as long as the lock is waited for, or for a time that the person sets, was rejected for that reason: they would wait for nothing, with every other command waiting behind the lock.

A save of a record that is found during the wait has the write start again. The second time in one command, xp stops and names the file, so that a file that is saved again and again does not keep the lock taken. A save of the `config.toml` of the host has the write refused at once, and the same command, run again, writes in what is there. An agent and the folder of a skill are not looked at again during the wait.

## The mode of a file on Windows

On Windows the mode of a file is in git alone. The folder there says of no file that it can be executed, and git, with `core.fileMode` false, takes the mode from its index; `git commit --only`, which xp commits with, takes it from the commit before. So on Windows xp reads whether the code of a spike can be executed from the index, in one `git ls-files --stage` for a folder that `xp edit` opens and for a write that sets a mode, and commits a mode that git would not take, of a file that is made executable or not, or of one that a move takes to a new path, from an index apart, `.git/xp-index`, which it then gives to the index of the person. A write that sets no mode and moves nothing starts git as often as before. What a join brings takes its mode from the commit that it joins, as on every system, and the folder is compared with git by the text alone. The copy that `xp edit` opens keeps no mode there either: a file in it is as executable as the one opened at its place, or in the same spike of another iteration, and a new one is not. Who makes a file executable on Windows does it with `git add --chmod=+x` and a commit of their own.

## A link

A record that is a link is not written over, on any system ([ADR-008](../decisions/ADR-008-writing-the-records.md)). A person put the link there, and what xp wrote would take its place as a plain file, so a write of a record that is a link is refused, and the file, the reason and what to do are said; the link is looked for where the change moves the file from. On Linux and macOS the folder says that a file is a link. Git on Windows checks a link out as a file that holds where it leads, unless Windows lets it make links, and takes the mode of such a file from the index, so what xp wrote in it would be committed as where the link leads; there xp asks the index too, only of the files that hold no line break, as a link checked out as a file does, so most writes start git no more. A link moved with its spike stays a link, and one that a join brings is written as a file that holds where it leads when Windows does not let xp make a link.
