# ADR-008 — Writing the records on one host

**Date:** 2026-12-14
**Status:** Accepted — extends ADR-004 and ADR-007. Revised in place on 2026-12-16, with another title and
file name: it told how the database of a project was opened; it tells now how the files are written,
beside a person and other assistants that write them too.
Revised in place on 2026-12-17: `xp setup` and its hooks, which what xp writes goes through too,
and which run only as the person accepted them
Revised in place on 2026-12-20: what the limit of the hooks counts
Revised in place on 2026-12-21: what the lock is on Windows
Revised in place on 2026-12-21: what ends with a command at its limit, and what stands on Windows for the lock that
goes along with git
Revised in place on 2026-12-22: the cleaning after a write is started only when git would find work
Revised in place on 2026-12-22: how a git left behind is told from a git at work on Windows, without `ps` and
without reading another process
Revised in place on 2026-12-22: a file that another program has open on Windows is waited for a short time
Revised in place on 2026-12-22: on Windows the mode of a file and a link are kept in git, where the folder keeps
neither; the hooks of the records refuse a name that Windows cannot have, and what an earlier release wrote of them is
brought up to date
Revised in place on 2026-12-23: the hooks of the records are offered on Windows too
Revised in place on 2026-12-23: the hook of the markdown names its version of Node, and how the fixed versions of the
hooks are brought up to date
Revised in place on 2026-12-23: on Windows xp is itself in a job, so that what it started and had not yet put in the
job of its command ends with it, and the refusal for a git that runs says who started it

## Context
Several assistants, the command line and a person with an editor write the same files at the same time,
and any of them may be interrupted. An editor takes no lock, and git says nothing about a file that was
saved after it looked. The records must be readable at every moment, and nobody's text may be lost.

## Decision
- **Each write of xp is one commit,** of the paths it changed and no other, by the author `xp`. Its
  message says the project, the iteration, the item and what changed.
- **What was changed by hand is committed first,** apart from the write: by iteration, with each spike and
  its code in a commit of its own. A record with a problem waits for its correction and holds back no
  other.
- **A record is written also when the person ignores it; the code of a spike that git ignores never is.** It may have
  a secret. Git is asked, with the configuration of the person, so every `.gitignore` from the spike up and the rules
  they have for all their repositories count; what git already has is not ignored. Those files go along
  uncommitted when the spike moves or its number or the one of its iteration changes, here or by what another host
  did, go over no other file, and are not in what `xp edit` opens. A move or a sync after which git would no longer
  ignore them is refused before it changes anything, and the names of the files are said. When the sync opens a merge
  to solve, they go when `xp sync` concludes it, or with the next write or sync when the person did so with git. When
  another host took out the folder of the spike, they stay where they are, and a folder with no file at all is removed. One that the
  person took out of git with `git rm --cached` is committed as taken out. In a folder that was edited, the rules in
  place and the ones saved with it both count. When the person takes a rule out, what it ignored is code as any
  other, and the next write commits it; on another host, the sync that brings that stops, as above.
- **Secrets and generated files are left out by default,** by a `.gitignore` at the root of the repository, with
  the usual names of secrets, dependencies and caches. xp writes it before its first commit, or, where there is none,
  before the next one, in a commit of its own, so that nothing changed by hand goes in before it. A reading writes
  no default. The text of one that is there is never changed, and it is committed as it is, whoever wrote it, before
  anything else at each write and each join with the remote: one that stayed uncommitted would stop the join, and
  moving it away would let out what it kept in. An empty one turns the default off, and a deleted one comes back as
  the default. When two hosts each got one, the default gives way to the other in the join, since nobody wrote it. It has no
  name of a common folder of code, such as `bin/` or `target/`: those go in the `.gitignore` of each spike. Nor does
  it take the folders back in with `!`, which would win over the rules of the person and over `.git/info/exclude`.
- **Hooks of git are offered, never imposed, on every system.** `xp setup` completes the root
  with `.pre-commit-config.yaml`, whose hooks
  have fixed versions, and `.markdownlint.yaml`, by the same rules of the `.gitignore`: never over what a person wrote,
  committed as they are, and the default gives way in a join. Nothing else writes these two, also after they were deleted,
  but one that is just as an earlier release of xp wrote it, which nobody wrote either: the next write or `xp setup`
  writes the default of this release over it, on every system. Where the person accepted the hooks, that is a change of
  them as any other, so they are asked again (below) before any hook runs with it. `xp setup` downloads nothing by
  what an earlier release wrote, whose hooks may be ones that cannot be installed any more, and says which file it
  brought up to date. In a join, what an earlier release wrote gives way to any other version of the file.
  The Node that the hook of the markdown runs with is one of the fixed versions, named with its three numbers: the newest
  of a line with long support that nodejs.org has built for Linux, macOS and Windows. With none named, pre-commit uses the
  Node of the system where it finds `node` and `npm`, and never on Windows; otherwise it has nodeenv take the first
  version of the list of nodejs.org. From 2026-10-29 until 27 is released, in April 2027, that one is an alpha of 27,
  whose name nodeenv cannot read, so no hook was installed. A part of a version, as `26`, has nodeenv read that same
  list and fail as well, and `lts` is the one of the day of each host.
  The fixed versions, the `rev` of each hook and this Node, are brought up to date by hand, in a release of xp, all in one
  change: when one of them has a correction of security that the records need or is no longer supported, which for Node
  26 is the end of April 2029, and whenever the file changes for another reason. Who changes them checks that the hook
  of the markdown accepts that Node, as `engines` in its `package.json` says, and adds the text that the release before
  wrote to the ones that are brought up to date, so that every host gets the new one and is asked again. That question
  is the price of each change, so they are not changed more often than that.
  When the person ignores them they are only of that host: unlike the `.gitignore`, they keep no secret out, so xp
  commits neither, and `xp setup` says so.
  The searches (secrets, private keys, large files, marks of a conflict in a merge, names that Windows cannot have,
  ADR-004) see every file; what rewrites sees only
  markdown, and no code of a spike. The rules of markdown that complain most and cannot correct are off, so that the
  hooks accept every file that xp writes. So are those whose correction changes what a text says, and not only its
  form, as they correct what nobody looks at again: each rule with a correction was tried, and the text compared as it is
  shown. Installing the hooks downloads programs and makes each write slower, so the person is asked, on each machine
  (ADR-002), and at no terminal nothing is installed without a flag. They are downloaded before they are installed, so a
  failure of the network leaves no hook that would stop a commit. They count as in place only when the person accepted
  them and the hook that git would run there, with their configuration, is the one of pre-commit, a file that can be
  executed, or on Windows any file, since the folder there says of none that it can be, and git runs it; with a
  `core.hooksPath` of the person they are not installed, because pre-commit refuses to with one. A yes given before holds for what xp
  writes also then, and the hooks are downloaded for it. Nor do they count with a
  `color.ui` or a `color.diff` that is `always`: gitleaks then finds nothing in a commit made by hand, and `xp setup`
  says so. Who creates the repository is told once about `xp setup`; no tool of the server runs it.
- **A yes to the hooks is for the files at the root that the person saw,** all but the `.gitignore`, which is of git only.
  They travel by the remote and the hooks run with them: a hook in `.pre-commit-config.yaml` is a command,
  `.markdownlint-cli2.cjs` is a program, a script may be what a hook calls, and `.gitleaks.toml`, `.gitleaksignore` or
  `.gitattributes` may blind the search of secrets. So one that came from another host would act here with nobody looking.
  - They are the ones that git tracks at the root, also when a rule ignores them, and the two that `xp setup` writes. A
    stray file came from no other host, so it is not compared, and the check does not copy it, so it cannot act there.
  - A copy of each as it was accepted is in `.git/xp-hooks` of the records, which goes to no remote, so that `xp setup`
    shows by its name what changed in each. git compares them outside the repository, where no attribute that arrived, such
    as `ident`, has it show other than what the file has. One that is not text, or has more than 50 KB, is said by name and size.
  - While one is new, changed or gone, by a sync, by hand or by a release of xp, xp runs no hook, downloads nothing, and refuses every
    write, also the commit of what was changed by hand; readings go on. The check compares what it copied, and not the
    folder, so a file that changes meanwhile does not enter.
  - A join brings what is new, these files included. What was changed by hand then stays, nothing is sent, and the reason
    is said; with nothing changed by hand, all that waits was checked and goes.
  - `xp setup` asks before it commits anything, also with a merge open, which could not be concluded otherwise. When
    nobody accepted yet, it shows what is different from what xp writes. `--accept-hooks` accepts only what was shown
    before, kept in `.git/xp-hooks-shown`, because a sync may bring another between the question and the yes. For the same
    reason pre-commit downloads by the kept copy, and not by the file at the root. What is
    shown is data of another host, so what a terminal would obey is written out.
  - With no `.pre-commit-config.yaml` nothing runs, and a write is refused as with hooks that cannot run. xp does not
    control the hook of git in a commit by hand.
  - Below the root, markdownlint-cli2 obeys its configuration beside each file that it looks at, and git a
    `.gitattributes`. The check has only the files of the write, but code of another host is there when the person
    copies its spike or concludes a merge of it. Those names go to the hooks with `.as-data` at the end, so they are
    searched as the rest, and obeyed by nothing.
- **What xp writes goes through the hooks, where the person accepted them.** xp still commits with no hook of git. It
  calls `pre-commit run` itself, before it changes anything, in a repository apart inside `.git`, which has only the
  files of the write: in its one commit as they were, and then staged as they would be. So a hook sees what it sees in
  a commit by hand, the lines and the files that are new, and nothing around them; and what is refused reaches neither
  the records nor the objects of their git. There it goes: a write; what was changed by hand, before xp commits it;
  and what this host brings to a merge, when `xp sync` concludes it. Not checked are what only changes place, what
  arrived, the new numbers that xp gives and the join that it computes, whose parts were checked when they were
  written, and the defaults of the root.
  - The searches refuse. The refusal says the file, the line and the rule, read from the output, and never repeats the
    output, because gitleaks hides in a line only the secret that it is telling of. The output is read with the line
    ends of either system: on Windows a hook in Python ends each line with CRLF, and pre-commit hands
    that on. A hook that a person added refuses
    too, with what it says, unless a search refuses.
  - The hooks of markdown are told by their id. What they correct goes in the commit, unless xp would then read other
    fields or other sections, and then the text goes as it was given. What they only complain of refuses nothing.
  - The hooks run again until nothing changes, all of them each time, so what is committed is what every search saw,
    whatever a hook before it changed or, with `fail_fast`, stopped. A text that goes as it was given is seen once more.
  - They run with no configuration of git of the person, which changes what a hook reads, and with neither
    `GITLEAKS_CONFIG` nor `GITLEAKS_CONFIG_TOML`, the two variables that give gitleaks other rules. Who wants others has
    `.gitleaks.toml` at the root, which is seen and accepted.
  - What was changed by hand and is refused stops the writes of its project and the exchange, and no reading. The
    person takes the secret out, or writes `gitleaks:allow` in a line that has none.
  - Hooks that cannot run refuse the write. They run under the lock, so with no network (ADR-011) and for 20 seconds
    at most in all, less than what another xp waits for the lock. The 20 seconds count only the time that the hooks
    run, so that the rest of a write on a slow machine is not counted as theirs: what git does under the lock before
    and between them spends none. Hooks that are themselves slower than that, as a loaded machine may make them, are
    still refused. The refusal for the time says first to try again,
    because the first run after a download is slower. Only `xp setup` downloads, also another version that the configuration came to ask for; with
    `--decline-hooks` it runs none.
  - Not seen: a secret in a binary file, or in the name of a file or of a project, and what the files at the root that
    the person accepted have the searches pass over.
  - Measured with the real hooks on one Linux machine: 0.9 s for a creation or an edit, which takes 0.06 s without
    them; 1.9 s when the markdown is corrected; 1.9 s for a folder with 100 stories changed, 3.3 s with all corrected; 1.8 s when something changed
    by hand goes first. Before this, a run of all the hooks was measured at about 0.9 s, and the search for secrets
    alone at 0.5 s.
- **A contradiction is shown as a problem and refuses nothing.** An open item in a closed iteration, a
  discarded one in an iteration that ended as finished and a done one with no date are in files that can be
  read whole, and the commands can correct the first: they finish or discard the item, or move it once it is
  pending.
- **Nothing done by hand is overwritten with no commit.** Right before a write, git itself is asked about
  the very paths it touches, also ignored ones, and the write is refused when one has a change that
  could not be committed. The content the write was made from is compared with the file again right
  before the new one takes its place; when it is another, the write is made again from what is there.
- **One lock, of xp:** `flock` on `.git/xp-lock`, taken alone to write and shared to read. The system
  frees it when the process ends, killed or not. No network is used while it is held (ADR-011). On Windows it is
  `LockFileEx` on one byte far past the end of the same file, freed the same way: a lock there refuses the bytes
  it covers to who reads or writes them through another handle, so it covers none that a file has. Every lock
  of xp is taken in one place, `internal/lock`. On Linux and macOS it is `flock` on the same files and folders as
  before, so that an xp of an earlier release and a later one, at work on the same machine, keep each other out.
- **What xp starts under a limit or under the lock is never left at work unnoticed.** git and pre-commit start other
  programs: git its sh and its ssh, pre-commit each hook, and on Windows the git of the `PATH` is itself a program
  that starts git. So what ends at a limit, the 20 seconds of the hooks or the one of the network (ADR-011), is the
  whole tree, and never the first program alone. Three kinds of program are started in one place, `internal/tree`:
  the gits that xp runs in the repository of the records, those of a write among them, the git of the network, and
  `pre-commit run`. The others are started as before: `ps` where there is no `/proc`, which looks for a living git
  under the lock, the cleaning that git decides on after a write, and the `pre-commit install` and `install-hooks` of
  `xp setup`. None of them was ever handed the lock on Linux or macOS either.
  The limits are the same on every system, and so is what xp says when one is reached.
  - On Linux and macOS a program that runs under a limit, and only such a one, has a group of processes of its own,
    with no terminal. At the limit of the hooks
    the group is killed. At the one of the network it is asked to end, and what is left a second later is killed.
    The lock of xp goes along with every git of a write and with `pre-commit run`, under a limit or not, so what
    outlives an xp that was killed still keeps the next command waiting.
  - On Windows a lock is of the process that took it, and a program is started with no file but its three standard
    ones, so the lock goes along with nothing: a write starts git without it. What stands for it is a Job Object for
    each program, which only xp holds. The program is started suspended, put in the job and resumed, so nothing that
    it starts is in no job. The job is ended at the limit, and Windows closes it when xp ends, killed or not, which
    ends all that is in it: nothing that was started so outlives xp, so nothing is left to wait for. The job of a
    command is also closed when the command returns, which ends whatever the command left at work in the
    background; on Linux and macOS that goes on. `pre-commit run` is started so too, and each hook that it starts
    is in its job, which ends whole at the 20 seconds; a test starts a program as the hooks are started, under the
    lock, and the program does not find the file of the lock among its own handles.
    Between its start and that job a program is in no job of a command, and an xp that was killed there would leave it
    suspended for good, with nobody to resume it: a git that never ran. So xp itself is in a job of its own, which
    only it holds, from before the first program that `program.Command` starts. A program is born in the job of who
    starts it, and the job of a command is inside that one, so Windows ends with xp, killed or not, all that xp
    starts from then on, at whatever moment. The editor alone is started outside that job: it may be a window that the
    person keeps open, with other files, after xp ended. Where Windows refuses xp that job, all is as without it.
  - Windows has no way to ask a tree to end, so at the limit of the network it ends at once. A git that is asked
    takes its own lock files away, and one that ends at once may leave them, which the next command meets as those
    of any git that was killed, and the end at once makes such a lock likelier there.
  - The cleaning that git decides on after a write is started after the lock was given back, with no lock and in no
    job of a command, so on Linux and macOS it goes on after an xp that was killed. On Windows it is in the job of xp
    itself and ends with it: a cleaning that was killed loses nothing that git keeps, and
    what it leaves is what any git that was killed leaves. xp starts `git gc --auto` only when git would
    find work by the limits that git counts itself: more loose objects in `objects/17` than `gc.auto` allows there,
    or more packs without a `.keep` than `gc.autoPackLimit`, both at the values of git when nothing sets them. When
    the configuration of the repository has a section `gc`, or an `include` or `includeIf` that may bring one, or the
    repository has a `config.worktree`, or its configuration cannot be read, xp starts it and git decides. Each start
    of git costs tens of milliseconds on Windows, the suite started git some 170 thousand times, and after most
    writes git would do nothing.
- **The git of a person is respected.** xp waits for another git at work in the repository, and removes
  only a lock that no living git holds. It writes nothing during a merge, a cherry-pick or a rebase, and
  says how to go on.
  - On Linux a git is at work in the repository when `/proc` says that a process named git has its folder, its
    arguments or its variables there; on macOS, with `ps`, when any process named git runs.
  - On Windows a snapshot of the system (`CreateToolhelp32Snapshot`) lists the processes by the name of their
    program, their number and the number of the process that started each, and nothing else; `ps` is neither called
    nor asked about there. When no `git.exe` runs, the lock is of a git that was killed and is taken away, as on
    Linux. When any runs, xp waits within the same limit and then refuses, naming each `git.exe`, its process and
    who started it, by the name that the list has for that number, or saying that who started it no longer runs. So
    the person can tell the git of an editor or of a terminal from one that a killed program left, and end the one
    of the records or wait for it. Whoever started it, a git that runs is never taken for one that holds no lock.
  - **On Windows xp never reads the memory of another process,** by no call of the system and no tool that does it
    for xp: Windows says where a git works, with what arguments and variables, only to who opens the process to
    read its memory. A program that keeps records has no reason to look into the other programs of the person, and
    a right to read them is one that a program that spies asks for.
- **A file that another program has open on Windows is waited for 2 seconds, and then named.** There a file that a
  program opened without letting it be deleted, as an antivirus, an indexer or an editor does, can be neither
  replaced nor removed, nor can a folder with such a file be moved: Windows answers `ERROR_SHARING_VIOLATION` or
  `ERROR_ACCESS_DENIED`. A record, the `config.toml` of the host (ADR-002), the folder of a skill and an agent
  (ADR-010) are put in their place, moved or removed in one place, `internal/inuse`, which on those two errors alone
  tries again every 50 ms. Past 2 seconds the command fails, naming the file, saying that nothing was written and to
  try again; for `ERROR_ACCESS_DENIED`, which Windows also answers for a file that is read only or that an antivirus
  protects, it gives the words of the system and says that another program may have it open. What the write had
  already changed is undone as for any other failure, and the file written beside it is removed, on every system, so
  the file of before is whole and the same command succeeds once the file is closed. A join that a killed command
  left is the one write that is not undone, since it is finished and not started again: there the message says that
  it stopped midway and that the next command finishes it. Such programs
  hold a file for some tenths of a second, so 2 seconds let them end without making a person wait for one that
  stays open, which only they can close; a write waits under the lock, so another command waits as long. The limit
  is the same for every file and nobody changes it. Linux and macOS replace a file that is open, so there nothing is
  tried again. What git writes is of git.
- **On Windows the mode of a file is in git alone.** The folder there says of no file that it can be executed, and
  git, with `core.fileMode` false, takes the mode from its index; `git commit --only`, which xp commits with, takes it
  from the commit before. So on Windows xp reads whether the code of a spike can be executed from the index, in one
  `git ls-files --stage` for a folder that `xp edit` opens and for a write that sets a mode, and commits a mode that git
  would not take, of a file that is made executable or not, or of one that a move takes to a new path, from an index
  apart, `.git/xp-index`, which it then gives to the index of the person. A write that sets no mode and moves nothing
  starts git as often as before. What a join brings takes its mode from the commit that it joins, as on every system,
  and the folder is compared with git by the text alone. The copy that `xp edit` opens keeps no mode there either: a
  file in it is as executable as the one opened at its place, or in the same spike of another iteration, and a new one
  is not. Who makes a file executable on Windows does it with `git add --chmod=+x` and a commit of their own.
- **A link is not written over on Windows.** Git there checks a link out as a file that holds where it leads, unless
  Windows lets it make links, and takes the mode of such a file from the index, so what xp wrote in it would be
  committed as where the link leads. A write of a record that is a link, in the folder or in the index, is refused
  there, and the file and the reason are said; xp asks the index only of the files that hold no line break, as a
  link checked out as a file does, so most writes start git no more. A link moved with its spike stays a link, and one
  that a join brings is written as a file that holds where it leads when Windows does not let xp make a link. On Linux
  and macOS a write of a link replaces it by a file, as before.
- **The configuration of the person does not change a record:** xp commits with no signature, hook or
  conversion of line ends, whatever git is set to do. It calls the hooks of `xp setup` by itself.
- **A command that was killed** leaves the records readable, and the next one finishes or sets aside what
  it left.
- **An item is edited whole.** `xp edit` opens the file of the item as it is, and what is saved is checked by the
  reader of the records, with no rules of its own. It is refused when it changes a field that xp writes, with
  the command that does it, when it changes more than the prose of a done or discarded item, and when the file
  is not the one that was opened any more.
- **A folder is many files under the same rules.** `xp edit iteration` and `xp edit project` open a copy of the
  folder, with the names of the records and without what is deleted. What was saved is written in one commit, or
  nothing is; a refusal says what is wrong in each file. A new markdown file with fields is a new story, or a new bug when its name starts as `B9`, and a new
  folder with such a `README.md` a new spike: the number of its name is kept when no file of the project has it or
  almost has it. A file in another
  iteration is the item moved. Of a file that is gone or renamed the person is asked whether the item is deleted or
  the file comes back; where there is no terminal that is refused. Iterations are not created, closed or deleted
  there, nor the settings changed, which have commands of their own. What the person changed has to be there as it
  was opened. The spike that receives code, and the iteration that receives an item, only have to be the same record,
  by its `created_at`, and not deleted, because their numbers may be of others after a sync. Another process may
  change everything else meanwhile.
- **Drafts.** What `xp edit` opens in the editor is a file or a folder in `.drafts/`, at the root of the repository of
  the records, which git ignores. It is removed when it is written. Refused for what is in it, it opens again in
  the terminal with the reason above the text, in lines that start with `# xp: ` and are taken out when it is read
  back. It is kept, without them, when the person leaves it as it is, when what refused it is not in the text,
  and where there is no terminal. In a folder, the reasons are in the file they are about, and what is not of a
  record is named and stays in the copy, which is then kept with it.
- **An editor that does not wait** is one that returns in less than 3 seconds with nothing changed. In a terminal,
  xp then waits for Enter before it reads the file.

## Alternatives considered
- A lock file created exclusively — rejected because a crash leaves the lock behind.
- A write refused while anything is not committed — rejected: a person would have to commit before each
  command.
- The changes by hand inside the commit of the next write — rejected: the history would say that xp made
  them.
- A contradiction that refuses a write, as a broken file does — rejected: the person would be locked out of
  the commands that correct it, and what was changed by hand would not be committed.
- The fields in YAML, with the sections among them, and the prose apart — replaced: the person saw the item in two
  pieces, in a form that is not the one of the file.
- The folder of the records itself opened in the editor, with a check after it — rejected: another process would
  read and commit what is half done, and nothing could refuse it.
- A library of git in place of the program — not adopted: the person uses the same repository with git,
  whose locks and rules xp has to share.
- xp itself inside a Job Object that ends with it, so that every program that it starts is in it with nothing done
  at each start — not adopted: an editor that the person leaves open after `xp edit` would end with xp, and a limit
  would still need a job for each command, since ending the job of xp ends xp. On 2026-12-23 that job was adopted
  beside the one of a command, which stays for the limits, and with the editor started outside it (above): only a
  job that a program is born in reaches what a killed xp had started and not yet put in the job of its command.
- Telling a git that a killed xp left from the others by the number of who started it, which each xp would write in
  the records — rejected: Windows may give the number of a process that ended to another, so a git of the person
  could be taken for one that never ran, and its lock taken away; the list of the system says nothing else that
  tells them apart.
- Each program started inside the job of its command by a call of the system, in place of the start that Go has —
  not adopted: it is the whole start of a program written again, its pipes, its environment and its command line,
  and a program that xp starts with no job of a command, as the cleaning of git, would still be left.
- Reading where a git works on Windows, its folder or its command line, from the memory of the process — rejected:
  xp reads no other process there (above).
- A file that another program has open retried for as long as the lock is waited for, or for a time that the
  person sets — rejected: a file that stays open is one that the person has to close, and they would wait for
  nothing, with every other command waiting behind the lock.
- `tasklist.exe` to list the gits on Windows — rejected: it is one more program to start, which takes tens of
  milliseconds there, and its output is translated into the language of the system.
- `taskkill /T` at a limit on Windows — rejected: it is one more program to call, it took 58 to 117 ms where the
  job took 5, and it does nothing for an xp that was killed.
- The default in `.git/info/exclude` or in the configuration of xp — rejected: it would not reach another host, and
  the person would not find it where git users look.

- The hooks installed by the first write, or by a tool of the server — rejected: what is downloaded and the time of
  each write are for the person to accept.
- The hook of git left on in the commits of xp — rejected: it would correct files that are already in the folder, what
  it refuses would have to be taken back, and the secret would stay in the objects of git.
- Only the search for secrets in the writes of xp, which takes half of the time — rejected: the markdown would be
  corrected only in the commits by hand.
- The hooks downloaded by the write that needs them — rejected: what another host changed in the configuration would
  bring programs to this one with nobody looking.
- The hash of the accepted files in the `config.toml` of the host — rejected: it tells that one changed, and
  not what changed, which is what the person decides on.
- Files of the hooks written by every write, as the `.gitignore` — rejected: who does not want them would delete them
  each time.
- The Node of the system for the hook of the markdown, `system` — rejected: a host with no Node would have no hook, and
  neither would any Windows, where nodeenv takes none.
- A robot that proposes each new version, as Dependabot — rejected: the project has none; it would find neither the file,
  which the binary carries under another name, nor the Node in it; and a new version asks every person again, so it is
  for a release to decide.
- A test that fails once the line of Node is no longer supported — rejected: the build would break by the calendar, with
  no change of the code.

## Consequences
- The history tells what xp wrote from what a person did, and any state can be taken back with git.
- Between the last comparison and the rename there is an instant in which a save of an editor is
  replaced. It is as short as two calls of the system, and no lock closes it, since editors take none.
- When xp is killed on Windows, the system frees its lock and closes its jobs in no order that it promises, and a
  tree took about 5 ms to end when it was measured. A command that takes the lock in that time runs beside a git
  that is ending. It meets what it meets with a git of the person, which takes no lock of xp either. A lock of git
  that is less than 2 seconds old is waited for, far longer than the tree lives. A git that takes its lock after
  the command looked makes the git of the command fail, and the write is done again from what is there. A commit
  that it concludes then is found as one that a person made meanwhile. And what the tree leaves when it ends is
  what a command killed at that moment leaves. With the
  hooks, the folder of the check cannot be removed while a hook of the killed
  xp still has it open, so one command may fail then with the error of the system, having changed nothing. This
  was reasoned from the code and proven by no run, since no test makes the window happen; nothing closes it.
- On Windows the hooks were proven with a stand-in for pre-commit, as on Linux, where no test runs the real one
  either: that `xp setup` offers and installs them, that a write runs them in a job, under the limit and with no
  lock handed on, and that a secret is refused. The real pre-commit and its three sets of hooks were never run
  there by the project; what they take there to download and to run was not measured. A line of `xp setup` to paste
  that confirms pre-commit and then accepts the hooks is written for PowerShell without `&&`, which Windows
  PowerShell 5.1 has not.
- Node is downloaded for the hook of the markdown also where pre-commit used the one of the system: 61 MB from
  nodejs.org, and about 230 MB more in the cache of pre-commit, on the one Linux machine where it was measured. With the
  real pre-commit 4.7.0 and no Node in the `PATH` there, that hook could not be installed without the version and,
  with it, was installed and corrected a file; for macOS and Windows only the download of that version was seen to
  exist.
- Nothing warns when a fixed version grows old: it is looked at when the file changes, and no sooner.
- An xp that is killed on Windows between the start of a program and the job of its command, which Go cannot start it
  in, leaves that program suspended, and Windows ends it with xp, in whose own job it was born. Where Windows refused
  xp its own job, and with an xp of a release before that job, such a program outlives xp and does not end by itself:
  it runs nothing, it holds its working folder, most often one of the repository of the records, so that Windows lets
  nobody rename or remove that folder, and when it is a git, a command that meets a lock left behind finds it among
  the processes. In the CI, tests that kill commands at random met a `git.exe` still there after the whole limit,
  [started by a process that no longer ran](https://github.com/br-arruda/xp-mcp-server/actions/runs/51284343212/job/158419477920);
  no run showed it suspended, which was reasoned from the code. A test on Windows now kills an xp in that instant and
  looks for what is left.
- On Windows any git that runs keeps a lock left behind, also one of another repository or of an editor that runs
  git by itself: xp then waits in vain for the whole limit and refuses, naming that git. That is the price of
  reading no other process. The name of who started a git is the one of the process that has that number now:
  Windows may give the number of a process that ended to another.
- On Windows what xp started in its job ends when xp ends, also when it ends well. xp waits for each program that it
  starts, the cleaning of git too, so only what one of them left at work in the background is cut short there; the
  editor is outside the job of xp, and with it outside the jobs around xp, up to the first that lets no program leave.
- Two processes that write the same project wait for each other. One that waits more than 30 seconds
  gives up and changes nothing.
- A file in the folder that is not of a record is never committed by xp, except the `.gitignore` and the two files of the hooks at the
  root.
- An organization, a repository or a project with a name that the default has, such as `node_modules`, is ignored
  by it: a new record made there by hand is committed only when xp writes it. What xp creates is committed as any other.
