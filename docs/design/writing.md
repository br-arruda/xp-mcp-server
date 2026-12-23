# Writing the records on one host

Supports [ADR-002](../decisions/ADR-002-storage-configuration.md), [ADR-008](../decisions/ADR-008-writing-the-records.md), [ADR-010](../decisions/ADR-010-checks-releases-and-installation.md).

## The code of a spike that git ignores

xp never commits the files of a spike that git ignores, and they go along with the spike when it moves
([ADR-008](../decisions/ADR-008-writing-the-records.md)). A move or a sync after which git would no longer ignore them
is refused before it changes anything, and the names of the files are said. When the sync opens a merge to solve, they
go when `xp sync` concludes it, or with the next write or sync when the person did so with git. When another host took
out the folder of the spike, they stay where they are, and a folder with no file at all is removed. One that the person
took out of git with `git rm --cached` is committed as taken out. In a folder that was edited, the rules in place and
the ones saved with it both count. When the person takes a rule out, what it ignored is code as any other, and the next
write commits it; on another host, the sync that brings that stops, as above.

## The default gitignore

The default is a `.gitignore` at the root of the repository of the records
([ADR-008](../decisions/ADR-008-writing-the-records.md)). xp writes it before its first commit, or, where there is none,
before the next one, in a commit of its own, so that nothing changed by hand goes in before it. A reading writes no
default. When two hosts each got one, the default gives way to the other in the join, since nobody wrote it. It has no
name of a common folder of code, such as `bin/` or `target/`: those go in the `.gitignore` of each spike. Nor does it
take the folders back in with `!`, which would win over the rules of the person and over `.git/info/exclude`.

## The lock

The lock of the records is of the file `.git/xp-lock` ([ADR-008](../decisions/ADR-008-writing-the-records.md)). On
Windows it is `LockFileEx` on one byte far past the end of the same file, freed the same way: a lock there refuses the
bytes it covers to who reads or writes them through another handle, so it covers none that a file has. Every lock of xp
is taken in one place, `internal/lock`. On Linux and macOS it is `flock` on the same files and folders as before, so
that an xp of an earlier release and a later one, at work on the same machine, keep each other out.

## The lock of a folder

The file of the host is replaced under a lock of its folder ([ADR-002](../decisions/ADR-002-storage-configuration.md)),
and one run at a time installs a skill, holding the folder of the skills with a lock of the system
([ADR-010](../decisions/ADR-010-checks-releases-and-installation.md)). Windows locks no folder, so there the lock is of
the file `.xp-lock` inside it, which stays.

## A file that another program has open on Windows

For a file that another program has open ([ADR-008](../decisions/ADR-008-writing-the-records.md)), Windows answers
`ERROR_SHARING_VIOLATION` or `ERROR_ACCESS_DENIED`. A record, the `config.toml` of the host (ADR-002), the folder of a
skill and an agent (ADR-010) are put in their place, moved or removed in one place, `internal/inuse`, which on those two
errors alone tries again every 50 ms. Past 2 seconds the command fails, naming the file, saying that nothing was written
and to try again; for `ERROR_ACCESS_DENIED`, which Windows also answers for a file that is read only or that an
antivirus protects, it gives the words of the system and says that another program may have it open. A join that a
killed command left is the one write that is not undone, since it is finished and not started again: there the message
says that it stopped midway and that the next command finishes it. Linux and macOS replace a file that is open, so there
nothing is tried again. What git writes is of git.

## The mode of a file on Windows

On Windows the mode of a file is in git alone ([ADR-008](../decisions/ADR-008-writing-the-records.md)). So on Windows xp
reads whether the code of a spike can be executed from the index, in one `git ls-files --stage` for a folder that
`xp edit` opens and for a write that sets a mode, and commits a mode that git would not take, of a file that is made
executable or not, or of one that a move takes to a new path, from an index apart, `.git/xp-index`, which it then gives
to the index of the person. A write that sets no mode and moves nothing starts git as often as before. What a join
brings takes its mode from the commit that it joins, as on every system, and the folder is compared with git by the text
alone. The copy that `xp edit` opens keeps no mode there either: a file in it is as executable as the one opened at its
place, or in the same spike of another iteration, and a new one is not.

## A link on Windows

A write of a record that is a link is refused on Windows ([ADR-008](../decisions/ADR-008-writing-the-records.md)); xp
asks the index only of the files that hold no line break, as a link checked out as a file does, so most writes start git
no more. A link moved with its spike stays a link, and one that a join brings is written as a file that holds where it
leads when Windows does not let xp make a link.
