# ADR-002 — Where the records are, and where each artifact lives

**Date:** 2026-12-13
**Status:** Accepted — revised in place on 2026-12-15: the server answers and changes the
configuration. Revised in place on 2026-12-16: a file of each host says where the records are and their
remote; the settings of a project are in its `project.md`; the texts of the items left the settings,
since they are in the records; xp keeps in the file of the host the programs that the person confirms.
Revised in place on 2026-12-17: the answer about the hooks
Revised in place on 2026-12-21: what is locked to write the file of the host on Windows; on Windows the places are
the same, under the folder of the user, and a folder is written and compared as Windows does.
Revised in place on 2026-12-21: the table `[editor]`
Revised in place on 2026-12-22: the file of the host that another program has open on Windows

## Context
Projects differ in where each artifact may live: some repositories accept folders for decisions and
spikes, some accept no methodology file at all, and some mirror the backlog in GitHub issues. Hosts
differ too: one person keeps the records of work and of home in different places, or sends only some of
them to a remote.

## Decision
Two configurations, by who they belong to.

**Of the host:** `~/.config/xp/config.toml`, or `xp/config.toml` in `XDG_CONFIG_HOME`, written by the
person. xp writes only the table `[programs]`, with what the person confirmed (ADR-003), and the table `[hooks]`, with
what they answered. `~` is the folder of the user (ADR-006), on Windows too: there the file is
`.config\xp\config.toml` and the records `.local\share\xp` inside it, and not in `%APPDATA%` or `%LOCALAPPDATA%`, so
that the places are the same on every system.
- `folder` is the repository of the records; without it, `~/.local/share/xp`. `remote` is the address
  of its remote; without it, the records stay on this host.
- `[projects."<organization>/<repository>/<project>"]` gives another `folder`, with its own `remote`,
  to one project.
- `[editor]` names the editor that xp opens, with `command`, a name that the `PATH` finds or a whole path, and `args`,
  which go before the file (ADR-003, [design](../design/editing.md#which-editor)). xp never writes it.
- `[hooks]` has, by the folder of each repository of records, whether the person accepted its hooks on this host
  (ADR-012). A no is kept too, so that nothing insists, and only `xp setup` asks again. Which files at the root the yes
  was for is kept in the `.git` of that repository ([design](../design/hooks.md#the-files-that-the-yes-is-for)).
- A folder is a whole path of the system, or starts at `~` with a slash of the system: on Windows a whole path has its
  drive, and `~\` is taken as `~/` is. A relative one is refused, and the message says how a whole path starts on
  that system.
- On Windows two folders whose names differ only in the case of their letters are one, unless the system says, of two
  that exist, that they are not: a key of `[hooks]` answers for its folder in any case
  ([design](../design/host.md#the-keys-of-hooks)).
- It is read again at each command and at each call of a tool. What is wrong in it is refused with its
  line, and xp never falls back to the default place.
- The address of the remote becomes the `origin` of the repository of the records.
- When xp writes a table, every other byte stays, comments and line ends included, and a link stays a link.
  It replaces the file at once, under a lock of the folder of the file, since the file itself is replaced
  ([design](../design/writing.md#the-lock-of-a-folder)). When another program has the
  file open on Windows, it is waited for 2 seconds and then named, and the file of before stays whole (ADR-008,
  [design](../design/writing.md#a-file-that-another-program-has-open-on-windows)). A broken file, or a table written in a way that xp does not
  recognize, is refused and not written, and the message says what to write by hand; so does a lock that cannot be
  opened, as in a folder that cannot be written on Windows.

**Of the project:** `project.md`, among the records, answered and changed by `read_settings`,
`change_settings`, `xp show settings` and `xp edit settings`, so every host has the same. What is not
written there has its default.
- Each artifact (project document, decisions, contracts, spikes) has a destination: a folder of the
  repository of the code, answered as a path relative to its root, or `local`, in the folder of the
  project among the records, answered as an absolute path.
- For the spikes, whose setting is of the code of a new one, `local` is the folder of each spike, beside its
  report (ADR-001), so it takes no path.
- The server only keeps and answers these places; it never reads or writes those files. Of the folder of a
  spike it sees only whether there is code beside the report.
- Changing a destination moves no file, and the answer says so.

| Artifact | Destination | Path |
|---|---|---|
| Project document | repository | `docs/project.md` |
| Decisions | repository | `docs/decisions/` |
| Contracts | repository | `docs/` |
| Spikes | local | the folder of each spike, `it06/K074/` |

GitHub Issues can only be a projection of the backlog, one issue per iteration, never its source. The
server does not talk to GitHub: a skill publishes it. No projection exists yet.

## Alternatives considered
- A section in the agent instructions — rejected because it requires writing to the repository of the
  code, which is what some projects do not allow.
- The folder and the remote in `project.md` — they say where to find that file, so they cannot be in it.
- The programs in a file of their own — rejected: the person would have two files of this host to look at.
- The settings of a project in the file of the host — rejected: each host would need the same copy.
- An issue as the source of the backlog — rejected because every read would need the network and
  credentials.
- The server publishing the issues — rejected to keep it free of the credentials of GitHub.

TOML was refused for the settings of a project on 2026-12-13, because xp would have to check a text
written by hand. It is the format of the file of the host, which is written mostly by hand, is small, and
takes comments.

## Consequences
- A repository that accepts nothing has every destination set to `local`; there is no separate rule for
  that case. xp commits only records, the folder of a spike with its code included, so whoever puts
  other files there commits them.
- An assistant that does not forward `XDG_CONFIG_HOME` to the server, as Codex (ADR-006), makes the
  server and the command line read different files.
- Changing `folder` moves no record: what is in the old place is no longer seen until it is moved.
- The spikes of a project that never set where they live, and whose code is in the repository of the code, say
  nothing about it: an open one may be given its branch and its commit (ADR-004), a done one only in its text.
