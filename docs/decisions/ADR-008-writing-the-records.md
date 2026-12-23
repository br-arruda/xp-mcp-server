# ADR-008 — Writing the records on one host

**Date:** 2026-12-14

**Status:** Accepted — extends ADR-004 and ADR-007. Last revised on 2026-12-23 ([revisions](#revisions)).

## Context

Several assistants, the command line and a person with an editor write the same files at the same time, and any of them may be interrupted. An editor takes no lock, and git says nothing about a file that was saved after it looked. The records must be readable at every moment, and nobody's text may be lost.

## The commit of a write

### Decision

- **Each write of xp is one commit,** of the paths it changed and no other, by the author `xp`. Its message says the project, the iteration, the item and what changed.
- **What was changed by hand is committed first,** apart from the write, so that the history tells what xp wrote from what a person did ([design](../design/writing.md#what-was-changed-by-hand)).
- **The configuration of the person does not change a record:** xp commits with no signature, hook or conversion of line ends, whatever git is set to do; the hooks that the person accepted it calls by itself ([the hooks](#the-hooks)).
- **A contradiction is shown as a problem and refuses nothing:** it is in files that can be read whole, and a write may be what corrects it ([design](../design/writing.md#a-contradiction)).
- **A command that was killed** leaves the records readable, and the next one finishes or sets aside what it left.

### Alternatives considered

- A write refused while anything is not committed — rejected: a person would have to commit before each command.
- The changes by hand inside the commit of the next write — rejected: the history would say that xp made them.
- A contradiction that refuses a write, as a broken file does — rejected: the person would be locked out of the commands that correct it, and what was changed by hand would not be committed.

### Consequences

- Any state can be taken back with git.
- A file in the folder that is not of a record is never committed by xp, except the `.gitignore` and the two files of the hooks at the root.

## The lock, and what a person does meanwhile

### Decision

- **Nothing done by hand is overwritten with no commit.** An editor takes no lock, so right before a write git itself is asked about the very paths it touches, and the write is refused when one has a change that could not be committed ([design](../design/writing.md#before-a-file-is-replaced)).
- **One lock, of xp, kept by the system:** it is taken alone to write and shared to read, and the system frees it when the process ends, killed or not. No network is used while it is held (ADR-011) ([design](../design/writing.md#the-lock)).

### Alternatives considered

- A lock file created exclusively — rejected because a crash leaves the lock behind.

### Consequences

- Between the last comparison and the rename there is an instant in which a save of an editor is replaced. It is as short as two calls of the system, and no lock closes it, since editors take none.
- Two processes that write the same project wait for each other, and one that waits too long gives up and changes nothing ([design](../design/writing.md#the-lock)).

## What is left out of the records

### Decision

- **A record is written also when the person ignores it; the code of a spike that git ignores never is.** It may have a secret. Git is asked, with the configuration of the person, and those files go along uncommitted when the spike moves ([design](../design/writing.md#the-code-of-a-spike-that-git-ignores)).
- **Secrets and generated files are left out by default,** by a `.gitignore` at the root of the repository, with the usual names of secrets, dependencies and caches. The text of one that is there is never changed ([design](../design/writing.md#the-default-gitignore)).

### Alternatives considered

- The default in `.git/info/exclude` or in the configuration of xp — rejected: it would not reach another host, and the person would not find it where git users look.

### Consequences

- An organization, a repository or a project with a name that the default has, such as `node_modules`, is ignored by it: a new record made there by hand is committed only when xp writes it. What xp creates is committed as any other.

## The hooks

### Decision

- **Hooks of git are offered, never imposed, on every system.** Installing the hooks downloads programs and makes each write slower ([design](../design/hooks.md#what-the-hooks-cost)), so the person is asked, on each machine (ADR-002), and at no terminal nothing is installed without a flag ([design](../design/hooks.md#when-the-hooks-are-in-place)). Who creates the repository is told once about `xp setup`; no tool of the server runs it.
  - `xp setup` completes the root with the two files of their configuration, by the same rules of the `.gitignore`: never over what a person wrote ([design](../design/hooks.md#the-two-files-that-xp-setup-writes)).
  - The searches (secrets, private keys, large files, marks of a conflict in a merge, names that Windows cannot have, ADR-004) see every file; what rewrites sees only markdown, and no code of a spike. The rules of markdown that complain most and cannot correct are off, and so are those whose correction changes what a text says, so that the hooks accept every file that xp writes and change only its form ([design](../design/hooks.md#what-the-hooks-search-and-correct)).
  - The hooks have fixed versions, and so has the Node that the hook of the markdown runs with. With none named, pre-commit, where it does not use the Node of the system, takes the first version that nodejs.org lists, which from 2026-10-29 is a pre-release whose name cannot be read, so no hook was installed. The fixed versions are brought up to date by hand, in a release of xp, all in one change: every host is then asked again, and that question is the price of each change, so they are not changed more often than they have to be ([design](../design/hooks.md#the-fixed-versions)).
- **A yes to the hooks is for the files at the root that the person saw.** They travel by the remote and the hooks run with them, so one that came from another host would act here with nobody looking: no hook runs with a file that the person did not accept on that host ([design](../design/hooks.md#the-files-that-the-yes-is-for)).
- **What xp writes goes through the hooks, where the person accepted them.** xp still commits with no hook of git: it calls pre-commit itself, before it changes anything, apart from the records and with only the files of the write. So a hook sees what it sees in a commit by hand, the lines and the files that are new, and nothing around them; and what is refused reaches neither the records nor the objects of their git ([design](../design/hooks.md#how-a-write-goes-through-the-hooks)). The hooks run under the lock, so with no network (ADR-011): only `xp setup` downloads ([design](../design/hooks.md#the-limit-of-the-hooks)).

### Alternatives considered

- The hooks installed by the first write, or by a tool of the server — rejected: what is downloaded and the time of each write are for the person to accept.
- The hook of git left on in the commits of xp — rejected: it would correct files that are already in the folder, what it refuses would have to be taken back, and the secret would stay in the objects of git.
- Only the search for secrets in the writes of xp, which takes half of the time — rejected: the markdown would be corrected only in the commits by hand.
- The hooks downloaded by the write that needs them — rejected: what another host changed in the configuration would bring programs to this one with nobody looking.
- The hash of the accepted files in the `config.toml` of the host — rejected: it tells that one changed, and not what changed, which is what the person decides on.
- Files of the hooks written by every write, as the `.gitignore` — rejected: who does not want them would delete them each time.
- The Node of the system for the hook of the markdown, `system` — rejected: a host with no Node would have no hook, and neither would any Windows, where nodeenv takes none.
- A robot that proposes each new version, as Dependabot — rejected: the project has none; it would find neither the file, which the binary carries under another name, nor the Node in it; and a new version asks every person again, so it is for a release to decide.
- A test that fails once the line of Node is no longer supported — rejected: the build would break by the calendar, with no change of the code.

### Consequences

- A write whose hooks cannot run, or pass their limit of time, is refused ([design](../design/hooks.md#the-limit-of-the-hooks)).
- What was changed by hand and is refused stops the writes of its project and the exchange, and no reading ([design](../design/hooks.md#how-a-write-goes-through-the-hooks)).
- Not seen by the hooks: a secret in a binary file, or in the name of a file or of a project, and what the files at the root that the person accepted have the searches pass over.
- On Windows the hooks were proven with a stand-in for pre-commit, as on Linux, where no test runs the real one either ([design](../design/hooks.md#on-windows)). The real pre-commit and its three sets of hooks were never run there by the project; what they take there to download and to run was not measured.
- Node is downloaded for the hook of the markdown also where pre-commit used the one of the system, which costs a download and room in the cache of pre-commit ([design](../design/hooks.md#what-the-hooks-cost)). That the hook is installed with the version, and not without it, was seen with the real pre-commit on one Linux machine; for macOS and Windows only the download of that version was seen to exist.
- Nothing warns when a fixed version grows old: it is looked at when the file changes, and no sooner.

## What xp starts

### Decision

- **What ends at a limit is the whole tree that xp started, and never the first program alone:** git and pre-commit start other programs, and a connection that hangs is of one of them. What becomes of that tree when xp itself is killed is not the same on every system, because the systems do not offer the same ([design](../design/processes.md#what-is-started-as-a-tree)).
  - On Linux and macOS nothing ends with xp. What a write starts takes the lock of xp along, so what outlives an xp that was killed still keeps the next command waiting, and the records are safe. Its limit is gone with xp, and the git of the network takes no lock along: both go on until they end by themselves ([design](../design/processes.md#a-limit-on-linux-and-macos)).
  - On Windows a lock is of the process that took it, and goes along with nothing. What stands for it is a Job Object for each program, which only xp holds: it is ended at the limit, and Windows closes it when xp ends, killed or not, so nothing that was started so outlives xp, and nothing is left to wait for. Since 2026-12-23 xp itself is in a job of its own too: Go cannot start a program in the job of its command, so one that was just started is not yet in it, and an xp that was killed there would leave it suspended for good; born in the job of xp, it ends with xp. The editor alone is started outside that job: it may be a window that the person keeps open, with other files, after xp ended ([design](../design/processes.md#the-jobs-on-windows)).
  - The cleaning that git decides on after a write is started after the lock was given back, and only when git would find work: each start of git costs tens of milliseconds on Windows, and after most writes git would do nothing ([design](../design/processes.md#the-cleaning-of-git-after-a-write)).

### Alternatives considered

- xp itself inside a Job Object that ends with it, so that every program that it starts is in it with nothing done at each start — not adopted in place of the job of each program: an editor that the person leaves open after `xp edit` would end with xp, and a limit would still need a job for each command, since ending the job of xp ends xp. On 2026-12-23 it was adopted beside the job of a command, with the editor started outside it (above).
- What xp started ending with it on Linux and macOS too, as on Windows — not tried: Linux has a signal for the death of who started a program, which reaches that program alone and not the tree, and macOS has none, so it would take a process that watches.
- Each program started inside the job of its command by a call of the system, in place of the start that Go has — not adopted: it is the whole start of a program written again, its pipes, its environment and its command line, and a program that xp starts with no job of a command, as the cleaning of git, would still be left.
- `taskkill /T` at a limit on Windows — rejected: it is one more program to call, it took 58 to 117 ms where the job took 5, and it does nothing for an xp that was killed.

### Consequences

- On Linux and macOS a program that outlives an xp that was killed runs with no limit. A hook that hangs keeps the lock, so each next command waits for it and gives up, until a person ends the hook; and the git of the network goes on by itself. No run showed either.
- Windows has no way to ask a tree to end, so at the limit of the network (ADR-011) it ends at once. A git that is asked takes its own lock files away, and one that ends at once may leave them, which the next command meets as those of any git that was killed, and the end at once makes such a lock likelier there.
- When xp is killed on Windows, the system frees its lock and closes its jobs in no order that it promises. A command that takes the lock in that time runs beside a git that is ending ([design](../design/processes.md#when-xp-is-killed-on-windows)). This was reasoned from the code and proven by no run, since no test makes the window happen; nothing closes it.
- Where Windows refused xp its own job, and with an xp of a release before that job, a program that was started and not yet put in the job of its command when xp was killed outlives xp, suspended, and does not end by itself ([design](../design/processes.md#a-program-left-suspended)). In the CI, tests that kill commands at random met a `git.exe` still there after the whole limit, [started by a process that no longer ran](https://github.com/br-arruda/xp-mcp-server/actions/runs/51284343212/job/158419477920); no run showed it suspended, which was reasoned from the code. A test on Windows now kills an xp in that instant and looks for what is left.
- On Windows what xp started in its job ends with it also when xp ends well: xp waits for each program that it starts, the cleaning of git too, so only what one of them left at work in the background is cut short there ([design](../design/processes.md#the-jobs-on-windows)).

## The git of a person

### Decision

- **The git of a person is respected:** they use the same repository with git, whose locks and rules xp has to share. xp waits for another git at work in the repository, and removes only a lock that no living git holds. It writes nothing during a merge, a cherry-pick or a rebase, and says how to go on ([design](../design/processes.md#a-git-at-work-in-the-repository)).
  - **xp never reads the memory of another process, on any system,** by no call of the system and no tool that does it for xp. A program that keeps records has no reason to look into the other programs of the person, and a right to read them is one that a program that spies asks for. xp reads only what the system publishes about the processes that run, and that is not the same everywhere. On Linux `/proc` says where each git works, so xp tells a git of these records from any other. On macOS xp asks `ps` only for the names, and Windows says where a git works, with what arguments and variables, only to who opens the process to read its memory. So on those two a git that runs, whoever started it and wherever it works, is never taken for one that holds no lock; on Windows the refusal names each and who started it, for the person to tell them apart.

### Alternatives considered

- A library of git in place of the program — not adopted, for the reason that opens the decision above.
- Telling a git that a killed xp left from the others by the number of who started it, which each xp would write in the records — rejected: Windows may give the number of a process that ended to another, so a git of the person could be taken for one that never ran, and its lock taken away; the list of the system says nothing else that tells them apart.
- Reading where a git works on Windows, its folder or its command line, from the memory of the process — rejected: xp reads the memory of no other process, on any system (above).
- `tasklist.exe` to list the gits on Windows — rejected: it is one more program to start, which takes tens of milliseconds there, and its output is translated into the language of the system.

### Consequences

- So on macOS and on Windows a git of another repository, or of an editor that runs git by itself, keeps a lock left behind: xp then waits in vain for the whole limit and refuses. That is the price of reading only what the system publishes about a process. And on Windows the name of who started a git is the one of the process that has that number now, which may be another (above).

## What the system does not let xp change

### Decision

- **What a write changed before a file could not be put in its place is undone, on every system,** so the file of before is whole and the same command succeeds once what stood in the way is gone; only the finishing of a join that a killed command left is not undone, since it is finished and not started again. On Windows a file that another program has open is first waited for 2 seconds, and then named: there a file that a program opened without letting it be deleted, as an antivirus, an indexer or an editor does, can be neither replaced nor removed, which Linux and macOS allow. Such programs hold a file for some tenths of a second, so 2 seconds let them end without making a person wait for one that stays open, which only they can close; a write waits under the lock, so another command waits as long ([design](../design/writing.md#a-file-that-another-program-has-open-on-windows)).
- **On Windows the mode of a file is in git alone.** The folder there says of no file that it can be executed, so xp reads there from git, and not from the folder, whether the code of a spike can be executed ([design](../design/writing.md#the-mode-of-a-file-on-windows)).
- **A record that is a link is not written over, on any system.** A person put the link there, and what xp wrote would take its place as a plain file, so a write of a record that is a link is refused, saying which file it is and what to do. On Windows the reason is graver: git there checks a link out as a file that holds where it leads, unless Windows lets it make links, so what xp wrote in it would be committed as where the link leads ([design](../design/writing.md#a-link)).

### Alternatives considered

- A file that another program has open retried for as long as the lock is waited for, or for a time that the person sets — rejected for the reason above: the person would wait for nothing, with every other command waiting behind the lock.

### Consequences

- Who makes a file executable on Windows does it with git, in a commit of their own ([design](../design/writing.md#the-mode-of-a-file-on-windows)).

## Editing

### Decision

- **An item is edited whole.** `xp edit` opens the file of the item as it is, and what is saved is checked by the reader of the records, with no rules of its own ([design](../design/editing.md#an-item)).
- **A folder is many files under the same rules.** `xp edit iteration` and `xp edit project` open a copy of the folder, and what was saved is written in one commit, or nothing is ([design](../design/editing.md#a-folder)).
- **What the editor opens is a draft,** a copy among the records that git ignores, so that no other process reads or commits what is half done ([design](../design/editing.md#drafts)). An editor that returns in a few seconds with nothing changed is taken for one that does not wait ([design](../design/editing.md#an-editor-that-does-not-wait)).

### Alternatives considered

- The fields in YAML, with the sections among them, and the prose apart — replaced: the person saw the item in two pieces, in a form that is not the one of the file.
- The folder of the records itself opened in the editor, with a check after it — rejected: another process would read and commit what is half done, and nothing could refuse it.

## Revisions

- **2026-12-16:** another title and file name: it told how the database of a project was opened; it tells now how the files are written, beside a person and other assistants that write them too.
- **2026-12-17:** `xp setup` and its hooks, which what xp writes goes through too, and which run only as the person accepted them.
- **2026-12-20:** what the limit of the hooks counts.
- **2026-12-21:** what the lock is on Windows; what ends with a command at its limit, and what stands on Windows for the lock that goes along with git.
- **2026-12-22:** the cleaning after a write is started only when git would find work; how a git left behind is told from a git at work on Windows, without reading another process; a file that another program has open on Windows is waited for a short time; on Windows the mode of a file and a link are kept in git; the hooks of the records refuse a name that Windows cannot have, and what an earlier release wrote of them is brought up to date.
- **2026-12-23:** the hooks of the records are offered on Windows too; the hook of the markdown names its version of Node, and how the fixed versions of the hooks are brought up to date; on Windows xp is itself in a job, so that what it started and had not yet put in the job of its command ends with it, and the refusal for a git that runs says who started it; a record that is a link is not written over on any system, where before only Windows refused it.
