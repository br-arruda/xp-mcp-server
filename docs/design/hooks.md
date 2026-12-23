# The hooks of the records

Supports [ADR-002](../decisions/ADR-002-storage-configuration.md), [ADR-008](../decisions/ADR-008-writing-the-records.md).

## The two files that xp setup writes

`xp setup` completes the root of the repository of the records with `.pre-commit-config.yaml` and `.markdownlint.yaml`
([ADR-008](../decisions/ADR-008-writing-the-records.md)). `xp setup` downloads nothing by what an earlier release wrote,
whose hooks may be ones that cannot be installed any more, and says which file it brought up to date. In a join, what an
earlier release wrote gives way to any other version of the file. When the person ignores them they are only of that
host: unlike the `.gitignore`, they keep no secret out, so xp commits neither, and `xp setup` says so.

## When the hooks are in place

The hooks are installed only where the person accepted them ([ADR-008](../decisions/ADR-008-writing-the-records.md)).
They are downloaded before they are installed, so a failure of the network leaves no hook that would stop a commit. They
count as in place only when the person accepted them and the hook that git would run there, with their configuration, is
the one of pre-commit, a file that can be executed, or on Windows any file, since the folder there says of none that it
can be, and git runs it; with a `core.hooksPath` of the person they are not installed, because pre-commit refuses to
with one. A yes given before holds for what xp writes also then, and the hooks are downloaded for it. Nor do they count
with a `color.ui` or a `color.diff` that is `always`: gitleaks then finds nothing in a commit made by hand, and
`xp setup` says so.

## The files that the yes is for

Of the files at the root that the person accepted ([ADR-008](../decisions/ADR-008-writing-the-records.md)):

- They are the ones that git tracks at the root, also when a rule ignores them, and the two that `xp setup` writes. A
  stray file came from no other host, so it is not compared, and the check does not copy it, so it cannot act there.
- A copy of each as it was accepted is in `.git/xp-hooks` of the records, which goes to no remote, so that `xp setup`
  shows by its name what changed in each. git compares them outside the repository, where no attribute that arrived,
  such as `ident`, has it show other than what the file has. One that is not text, or has more than 50 KB, is said by
  name and size.
- The check compares what it copied, and not the folder, so a file that changes meanwhile does not enter.
- A join brings what is new, these files included. What was changed by hand then stays, nothing is sent, and the reason
  is said; with nothing changed by hand, all that waits was checked and goes.
- `xp setup` asks before it commits anything, also with a merge open, which could not be concluded otherwise. When
  nobody accepted yet, it shows what is different from what xp writes. `--accept-hooks` accepts only what was shown
  before, kept in `.git/xp-hooks-shown`, because a sync may bring another between the question and the yes. For the same
  reason pre-commit downloads by the kept copy, and not by the file at the root. What is shown is data of another host,
  so what a terminal would obey is written out.
- With no `.pre-commit-config.yaml` nothing runs, and a write is refused as with hooks that cannot run. xp does not
  control the hook of git in a commit by hand.
- Below the root, markdownlint-cli2 obeys its configuration beside each file that it looks at, and git a
  `.gitattributes`. The check has only the files of the write, but code of another host is there when the person copies
  its spike or concludes a merge of it. Those names go to the hooks with `.as-data` at the end, so they are searched as
  the rest, and obeyed by nothing.

## How a write goes through the hooks

xp calls `pre-commit run` in a repository apart inside `.git`, which has only the files of the write
([ADR-008](../decisions/ADR-008-writing-the-records.md)). There it goes: a write; what was changed by hand, before xp
commits it; and what this host brings to a merge, when `xp sync` concludes it. Not checked are what only changes place,
what arrived, the new numbers that xp gives and the join that it computes, whose parts were checked when they were
written, and the defaults of the root.

- The output is read with the line ends of either system: on Windows a hook in Python ends each line with CRLF, and
  pre-commit hands that on. A hook that a person added refuses too, with what it says, unless a search refuses.
- The hooks run again until nothing changes, all of them each time, so what is committed is what every search saw,
  whatever a hook before it changed or, with `fail_fast`, stopped. A text that goes as it was given is seen once more.
- They run with no configuration of git of the person, which changes what a hook reads, and with neither
  `GITLEAKS_CONFIG` nor `GITLEAKS_CONFIG_TOML`, the two variables that give gitleaks other rules. Who wants others has
  `.gitleaks.toml` at the root, which is seen and accepted.

## The limit of the hooks

The hooks run for 20 seconds at most in all ([ADR-008](../decisions/ADR-008-writing-the-records.md)). The 20 seconds
count only the time that the hooks run, so that the rest of a write on a slow machine is not counted as theirs: what git
does under the lock before and between them spends none. Hooks that are themselves slower than that, as a loaded machine
may make them, are still refused. The refusal for the time says first to try again, because the first run after a
download is slower.

## What the hooks cost

Measured with the real hooks on one Linux machine: 0.9 s for a creation or an edit, which takes 0.06 s without them; 1.9
s when the markdown is corrected; 1.9 s for a folder with 100 stories changed, 3.3 s with all corrected; 1.8 s when
something changed by hand goes first. Before this, a run of all the hooks was measured at about 0.9 s, and the search
for secrets alone at 0.5 s.

## On Windows

What was proven on Windows with a stand-in for pre-commit: that `xp setup` offers and installs them, that a write runs
them in a job, under the limit and with no lock handed on, and that a secret is refused. A line of `xp setup` to paste
that confirms pre-commit and then accepts the hooks is written for PowerShell without `&&`, which Windows PowerShell 5.1
has not.
