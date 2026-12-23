# The exchange of the records between hosts

Supports [ADR-011](../decisions/ADR-011-exchange-between-hosts.md).

## An ssh that asks nothing

Nobody answers a question of git or of an ssh, which gets `-o BatchMode=yes`
([ADR-011](../decisions/ADR-011-exchange-between-hosts.md)). On Linux and macOS a git under the limit has no terminal
either, so the program of `GIT_SSH` is left to git there. On Windows an ssh that asked would wait at a console that
nobody sees until the limit, so when `GIT_SSH` is an ssh it gets the same option through `GIT_SSH_COMMAND`, which git
prefers. There a plink, or a putty, gets `-batch` in the same ways, taken as git takes it: by `GIT_SSH_VARIANT`, or else
`ssh.variant`, or else the name of the program; git gives `-batch` to tortoiseplink itself. A program of a variant that
xp does not know of is left as the person wrote it.

## The branch that the hosts share

A host whose branch xp neither sent to the remote nor received from it takes the branch that the remote names as its
default ([ADR-011](../decisions/ADR-011-exchange-between-hosts.md)). The name is changed under the lock, after the
answer came, in steps that each leave the repository whole. The `HEAD` of a remote may name a branch that has no commit,
or no branch at all, beside the records, as when the remote was created with one name and the first host sent another:
in the same trip the host asks for the branches that are there. The only one holds the records, and the host takes it.
Of several, the one of the name of the host is fetched as it is; when none has that name, xp cannot tell which one holds
the records, so it refuses, names them, and says to give the name of one to the branch of the host. Only a remote with
no branch is empty, and takes the one of the host that sends first. A branch of the name of the shared one that the host
already has with other commits is of a person: xp refuses, and says to rename it.
