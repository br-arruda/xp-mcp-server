# ADR-011 — The exchange of the records between hosts

**Date:** 2026-12-16, revised 2026-12-20 with the model of the records and with what the limit of the network counts,
2026-12-22 with what keeps an ssh from asking on Windows, and 2026-12-23 with the branch that the hosts share
**Status:** Accepted — extends ADR-002, ADR-004 and ADR-008

## Context
The same backlog is used on more than one machine, by a person and by assistants, sometimes with no
network. Git carries commits, but alone it leaves open what matters here: two hosts give the same number
to two records, start the same item, or change the same file in ways that lines cannot join, and an
assistant that waits for a network that is not there stops working.

## Decision
**Offline first.** A write lands here and then goes. It never fails because of the network: what could not
be sent waits, and each answer says how many commits wait and why. A read brings what is new when the
last time was more than a minute ago. Only the start of an item goes to the remote first. The network
step has a limit, 10 seconds, or 2 minutes when asked for with `xp sync` or `sync_records`, which counts
only the time spent waiting on the remote, in its fetches and pushes: neither the work of git here nor the
wait for a lock spends it, so a loaded machine is not taken for a remote that did not answer. Who waits for
another command at work with the remote waits as long as for the lock of the records. After a failure in
which the remote made somebody wait, counted the same way, the next commands do not try again for a minute. No lock of the records is held while
the network is used.

**The way there** is the `git` of the person, with its configuration and credentials, and with nobody to
answer a question. Credentials in an address are taken out of every message. Nobody answers: git, its manager of credentials and
an askpass are told not to ask, and an ssh, by whatever path or case of its name, gets `-o BatchMode=yes` after the
command of the person, or as all of it when the person gave none. On Linux and macOS a git under the limit has no
terminal either, so the program of `GIT_SSH` is left to git there. On Windows an ssh that asked would wait at a console
that nobody sees until the limit, so when `GIT_SSH` is an ssh it gets the same option through `GIT_SSH_COMMAND`, which
git prefers. There a plink, or a putty, gets `-batch` in the same ways, taken as git takes it: by `GIT_SSH_VARIANT`, or
else `ssh.variant`, or else the name of the program; git gives `-batch` to tortoiseplink itself. A program of a variant
that xp does not know of is left as the person wrote it.

**The branch** that the hosts share is the one that the remote names as its default, the one of its `HEAD`. xp creates the
records of a host on `main`, and the git of another host, or its service, may have named the branch of the remote
otherwise. So a host whose branch xp neither sent to the remote nor received from it asks the remote for that name
before its first fetch. When it is another, the host takes it: its branch is renamed, with its commits, and what it has
is joined with what is there, as two histories with nothing in common are; no second branch is created on the remote.
The name is changed under the lock, after the answer came, in steps that each leave the repository whole. The `HEAD`
of a remote may name a branch that has no commit, or no branch at all, beside the records, as when the remote was
created with one name and the first host sent another: in the same trip the host asks for the branches that are
there. The only one holds the records, and the host takes it. Of several, the one of the name of the host is fetched
as it is; when none has that name, xp cannot tell which one holds the records, so it refuses, names them, and says to
give the name of one to the branch of the host. Only a remote with no branch is empty, and takes the one of the host
that sends first. A branch of the name of the shared one that the host already has with other commits is of a
person: xp refuses, and says to rename it. A host stays on a branch that it already shares with the remote, also when that is not the default one, so
a person who wants the records of a host on a branch apart sends it once with `git push`.

**The join** is made by xp, and not by the lines of git. Items are paired by type and number, wherever each
side put them. Each field and each section joins by itself: what only one side changed is taken. The
prose of a section joins by its lines. Of two dates given apart to a block the earliest stays, and the reason that is kept
keeps its date. The status, the start and the end of the work go together, so that
no item says what nobody wrote. It is computed apart, and the folder changes only when it is whole.

**A conflict is never solved in silence.** What both sides changed differently waits, with nothing arriving
and nothing sent, until somebody asks for it: `xp sync` opens an ordinary merge, with the usual marks in
the files. Who corrects them runs it again, and it concludes the merge, or refuses while marks or problems
are left. No record is written meanwhile.

**Equal numbers.** Of two records created with one number, the one already on the remote keeps it, and the
one here, not sent yet, takes the next. What the items of this host depend on follows. The person is told
of the new number, with the commit of each side. A write that names a number whose change was not told yet
is refused once, with the new one.

**Equal starts.** An item in progress keeps the host, who started it and when. A second start is refused, and
only `--take-over`, or `take_over` with the yes of the person, rewrites it. Of two starts made without
seeing each other, the one already on the remote stays, and the other host is told with
`already_started`. A conclusion stays over a start that did not see it.

**A remote that was rewritten is refused.** xp remembers what it sent and received. When that is no longer on
the remote, it neither joins nor sends, never forces, and says what the person can choose.

**The model of the records** has a version of its own, apart from the releases and from how they are numbered, so that
a change of that numbering changes no model, in `xp-model` at the root of
the repository of the records: its number, and the release of xp that raised it, so that an older one can name
the release to install. Without the file it is 1, the model before the bugs, the blocks and the tags, which
make 2. Each xp knows the last model it writes, and how a record shows that it uses each one; the next change
of the model is one more version with its test of use. The first write that uses what came with a model, or
that finds records that already do, raises it in its own commit, never at the install, so that hosts of
different versions work together until then. Of two hosts that raised it apart, the join keeps the later.
An xp older than the records only reads them, and says so once: every write is refused, by the command line
and by the server, and so is the join of what waits on that host with them; what is only new on the remote
still arrives. A file of the model that cannot be read refuses every write too.

What has to be told is kept on disk until a command or a tool has told it.

## Alternatives considered
- The merge of git alone — rejected: it pairs files that are alike, joins two fields of different meaning
  because their lines are apart, and stops at the date of the last change.
- The later change wins — rejected: it loses the other in silence, and trusts the clocks.
- Numbers reserved at the remote, or random names — rejected: the first needs the network to create, and
  the second gives names that nobody says aloud.
- Waiting for the network at each write — rejected: the work would stop with it.
- Sending the branch of each host by its own name — rejected: two hosts whose branches have different names would
  each write to a branch that the other never reads, and both would say that nothing is new.
- Keeping the name of the branch of the host, and pairing it with the one of the remote — rejected: every fetch, join
  and push would translate the name, and what a person does there with git would see two names; renaming loses nothing.
- Asking the remote for its default branch at every fetch — rejected: one more trip to the remote in each command, for
  a name that changes almost never; a host that already shares a branch stays on it.
- A process that synchronizes in the background — rejected: ADR-003 has no long-running process.
- An older xp that refuses only the items that use what it does not know — rejected: it would have to know what
  it does not know; refusing every write is safe.
- The version of the release in place of a model — rejected: most releases change no record, and every
  release would stop the older hosts from writing.
- Raising the model at the install — rejected: the first host updated would stop the others before anything
  new was written.

## Consequences
- The name of the machine goes to the remote with each start. `XP_HOST` gives another name.
- The first time that a host meets a remote takes one more trip to it, to ask for the name of its default branch.
- A remote that changes its default branch afterwards is not followed: the hosts stay on the branch that they share.
- Versions up to 0.12.0 sent the branch of the host by its own name, so a remote may hold a second branch that one of
  them created. The host that created it stays on it, as on any branch that it shares, until a person renames the
  branch of that host to the default one, with `git branch --move`; the second branch is then theirs to delete.
- Two hosts that are offline may work on the same item, and know it only when they meet.
- A number written in prose, in a commit message or in the code does not follow a change of number.
- While a conflict waits, the records here are still written and read, and those of the other hosts do not
  arrive.
- The project keeps a join of its own to maintain, tested with hosts that write at random and are
  interrupted.
- Versions 0.4.0 to 0.8.0 do not read `xp-model`, and go on writing whatever model the records have. On a host
  where the person accepted the hooks, they take the file, new or raised, for a file at the root that was not
  accepted, and refuse to write until `xp setup` is accepted again.
- A write made before this host saw the later model is kept here and waits, unsent, for the newer xp.

This is a decision of its own because none was about it: ADR-004 says what a record is, and ADR-008 how one
host writes it.
