# The hooks of the records

Supports [ADR-002](../decisions/ADR-002-storage-configuration.md), [ADR-012](../decisions/ADR-012-checking-what-enters-the-records.md).

## The two files that xp setup writes

`xp setup` completes the root with `.pre-commit-config.yaml`, whose hooks have fixed versions, and `.markdownlint.yaml`, by the same rules of the `.gitignore`: never over what a person wrote, committed as they are, and the default gives way in a join. Nothing else writes these two, also after they were deleted, but one that is just as an earlier release of xp wrote it, which nobody wrote either: the next write or `xp setup` writes the default of this release over it, on every system. Where the person accepted the hooks, that is a change of them as any other, so they are asked again (below) before any hook runs with it. `xp setup` downloads nothing by what an earlier release wrote, whose hooks may be ones that cannot be installed any more, and says which file it brought up to date. In a join, what an earlier release wrote gives way to any other version of the file. When the person ignores them they are only of that host: unlike the `.gitignore`, they keep no secret out, so xp commits neither, and `xp setup` says so.

Having every write complete these files, as it does the `.gitignore`, was rejected: who does not want them would delete them each time.

## The fixed versions

The Node that the hook of the markdown runs with is one of the fixed versions, named with its three numbers: the newest of a line with long support that nodejs.org has built for Linux, macOS and Windows. With none named, pre-commit uses the Node of the system where it finds `node` and `npm`, and never on Windows; otherwise it has nodeenv take the first version of the list of nodejs.org. From 2026-10-29 until 27 is released, in April 2027, that one is an alpha of 27, whose name nodeenv cannot read, so no hook was installed. A part of a version, as `26`, has nodeenv read that same list and fail as well, and `lts` is the one of the day of each host. The fixed versions, the `rev` of each hook and this Node, are brought up to date by hand, in a release of xp, all in one change: when one of them has a correction of security that the records need or is no longer supported, which for Node 26 is the end of April 2029, and whenever the file changes for another reason. Who changes them checks that the hook of the markdown accepts that Node, as `engines` in its `package.json` says, and adds the text that the release before wrote to the ones that are brought up to date, so that every host gets the new one and is asked again. That question is the price of each change, so they are not changed more often than that.

Other ways to keep the versions were rejected:

- The Node of the system for the hook of the markdown, `system`: a host with no Node would have no hook, and neither would any Windows, where nodeenv takes none.
- A robot that proposes each new version, as Dependabot, which the project has for the Go modules and the actions: it would find neither the file, which the binary carries under another name, nor the Node in it; and a new version asks every person again, so it is for a release to decide.
- A test that fails once the line of Node is no longer supported: the build would break by the calendar, with no change of the code.

## What the hooks search and correct

The searches (secrets, private keys, large files, marks of a conflict in a merge, names that Windows cannot have, ADR-004) see every file; what rewrites sees only markdown, and no code of a spike. The rules of markdown that complain most and cannot correct are off, so that the hooks accept every file that xp writes. So are those whose correction changes what a text says, and not only its form, as they correct what nobody looks at again: each rule with a correction was tried, and the text compared as it is shown.

## When the hooks are in place

The hooks are installed only where the person accepted them ([ADR-012](../decisions/ADR-012-checking-what-enters-the-records.md)). They are downloaded before they are installed, so a failure of the network leaves no hook that would stop a commit. They count as in place only when the person accepted them and the hook that git would run there, with their configuration, is the one of pre-commit, a file that can be executed, or on Windows any file, since the folder there says of none that it can be, and git runs it; with a `core.hooksPath` of the person they are not installed, because pre-commit refuses to with one. A yes given before holds for what xp writes also then, and the hooks are downloaded for it. Nor do they count with a `color.ui` or a `color.diff` that is `always`: gitleaks then finds nothing in a commit made by hand, and `xp setup` says so.

At no terminal nothing is installed without a flag. Who creates the repository is told once about `xp setup`.

## The files that the yes is for

A yes to the hooks is for the files at the root that the person saw ([ADR-012](../decisions/ADR-012-checking-what-enters-the-records.md)), all but the `.gitignore`, which is of git only, and an `xp-model` that holds nothing but the model of the records, a number that no hook can run. They travel by the remote and the hooks run with them: a hook in `.pre-commit-config.yaml` is a command, `.markdownlint-cli2.cjs` is a program, a script may be what a hook calls, and `.gitleaks.toml`, `.gitleaksignore` or `.gitattributes` may blind the search of secrets. So one that came from another host would act here with nobody looking.

- They are the ones that git tracks at the root, also when a rule ignores them, and the two that `xp setup` writes. A stray file came from no other host, so it is not compared, and the check does not copy it, so it cannot act there.
- A copy of each as it was accepted is in `.git/xp-hooks` of the records, which goes to no remote, so that `xp setup` shows by its name what changed in each. git compares them outside the repository, where no attribute that arrived, such as `ident`, has it show other than what the file has. One that is not text, or has more than 50 KB, is said by name and size.
- While one is new, changed or gone, by a sync, by hand or by a release of xp, xp runs no hook, downloads nothing, and refuses every write, also the commit of what was changed by hand; readings go on. The check compares what it copied, and not the folder, so a file that changes meanwhile does not enter.
- A join brings what is new, these files included. What was changed by hand then stays, nothing is sent, and the reason is said; with nothing changed by hand, all that waits was checked and goes.
- `xp setup` asks before it commits anything, also with a merge open, which could not be concluded otherwise. When nobody accepted yet, it shows what is different from what xp writes. `--accept-hooks` accepts only what was shown before, kept in `.git/xp-hooks-shown`, because a sync may bring another between the question and the yes. For the same reason pre-commit downloads by the kept copy, and not by the file at the root. What is shown is data of another host, so what a terminal would obey is written out.
- With no `.pre-commit-config.yaml` nothing runs, and a write is refused as with hooks that cannot run. xp does not control the hook of git in a commit by hand.
- Below the root, markdownlint-cli2 obeys its configuration beside each file that it looks at, and git a `.gitattributes`. The check has only the files of the write, but code of another host is there when the person copies its spike or concludes a merge of it. Those names go to the hooks with `.as-data` at the end, so they are searched as the rest, and obeyed by nothing.

Keeping the hash of the accepted files in the `config.toml` of the host was rejected: it tells that one changed, and not what changed, which is what the person decides on.

## How a write goes through the hooks

xp still commits with no hook of git. It calls `pre-commit run` itself, before it changes anything, in a repository apart inside `.git`, which has only the files of the write: in its one commit as they were, and then staged as they would be. So a hook sees what it sees in a commit by hand, the lines and the files that are new, and nothing around them; and what is refused reaches neither the records nor the objects of their git. There it goes: a write; what was changed by hand, before xp commits it; and what this host brings to a merge, when `xp sync` concludes it. Not checked are what only changes place, what arrived, the new numbers that xp gives and the join that it computes, whose parts were checked when they were written, and the defaults of the root.

- The searches refuse. The refusal says the file, the line and the rule, read from the output, and never repeats the output, because gitleaks hides in a line only the secret that it is telling of. The output is read with the line ends of either system: on Windows a hook in Python ends each line with CRLF, and pre-commit hands that on. A hook that a person added refuses too, with what it says, unless a search refuses.
- The hooks of markdown are told by their id. What they correct goes in the commit, unless xp would then read other fields or other sections, and then the text goes as it was given. What they only complain of refuses nothing.
- The hooks run again until nothing changes, all of them each time, so what is committed is what every search saw, whatever a hook before it changed or, with `fail_fast`, stopped. A text that goes as it was given is seen once more.
- They run with no configuration of git of the person, which changes what a hook reads, and with neither `GITLEAKS_CONFIG` nor `GITLEAKS_CONFIG_TOML`, the two variables that give gitleaks other rules. Who wants others has `.gitleaks.toml` at the root, which is seen and accepted.
- Of two projects the hooks run at the same time, and after them xp looks at the records again ([the locks](writing.md#the-locks)). What changed meanwhile goes through the hooks too, and what is committed is the very text that they saw ([how](writing.md#what-goes-in-a-commit)).
- When what was changed by hand is refused, the person takes the secret out, or writes `gitleaks:allow` in a line that has none.

Two other ways were rejected. With the hook of git left on in the commits of xp, it would correct files that are already in the folder, what it refuses would have to be taken back, and the secret would stay in the objects of git. With only the search for secrets in the writes of xp, which takes half of the time, the markdown would be corrected only in the commits by hand.

Not seen by the hooks: a secret in a binary file, or in the name of a file or of a project, and what the files at the root that the person accepted have the searches pass over.

## The limit of the hooks

Hooks that cannot run refuse the write. They run under the lock of their project ([the locks](writing.md#the-locks)), so with no network and for 20 seconds at most each time that the write lets go of the lock of the records for them. When they run under that lock, the 20 seconds are for all the times together, less than what another write waits for it. They count only the time that the hooks run, so that the rest of a write on a slow machine is not counted as theirs: what git does before and between them spends none. Hooks that are themselves slower than that, as a loaded machine may make them, are still refused. The refusal for the time says that the machine may be busy and to try again, and nothing of a way to go on without the hooks, since they can run. Only `xp setup` downloads, also another version that the configuration came to ask for; with `--decline-hooks` it runs none.

A write that downloads the hooks it needs was rejected: what another host changed in the configuration would bring programs to this one with nobody looking.

## What the hooks cost

Measured with the real hooks on one Linux machine: 0.9 s for a creation or an edit, which takes 0.06 s without them; 1.9 s when the markdown is corrected; 1.9 s for a folder with 100 stories changed, 3.3 s with all corrected; 1.8 s when something changed by hand goes first. Before this, a run of all the hooks was measured at about 0.9 s, and the search for secrets alone at 0.5 s.

Node is downloaded for the hook of the markdown also where pre-commit used the one of the system: 61 MB from nodejs.org, and about 230 MB more in the cache of pre-commit, on the one Linux machine where it was measured. With the real pre-commit 4.7.0 and no Node in the `PATH` there, that hook could not be installed without the version and, with it, was installed and corrected a file; for macOS only the download of that version was seen to exist, and on Windows it was installed ([below](#on-windows)).

## On Windows

No test of the project runs the real pre-commit, on Linux or on Windows; the tests run a stand-in for it. On 2026-12-23 the real one was run by hand on one Windows machine, with the Node of the fixed versions named in the file: the hooks were installed in 40 s, four writes passed in 4 to 8 s each, and a story with a made-up token was refused.

What was proven on Windows with a stand-in for pre-commit: that `xp setup` offers and installs them, that a write runs them in a job, under the limit and with no lock handed on, and that a secret is refused. A line of `xp setup` to paste that confirms pre-commit and then accepts the hooks is written for PowerShell without `&&`, which Windows PowerShell 5.1 has not.
