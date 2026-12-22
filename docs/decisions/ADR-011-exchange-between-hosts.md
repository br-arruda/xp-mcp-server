# ADR-011 — The exchange of the records between hosts

**Date:** 2026-12-16, revised 2026-12-20 with the model of the records and with what the limit of the network counts, and
2026-12-22 with what keeps an ssh from asking on Windows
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
- A process that synchronizes in the background — rejected: ADR-003 has no long-running process.
- An older xp that refuses only the items that use what it does not know — rejected: it would have to know what
  it does not know; refusing every write is safe.
- The version of the release in place of a model — rejected: most releases change no record, and every
  release would stop the older hosts from writing.
- Raising the model at the install — rejected: the first host updated would stop the others before anything
  new was written.

## Consequences
- The name of the machine goes to the remote with each start. `XP_HOST` gives another name.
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
