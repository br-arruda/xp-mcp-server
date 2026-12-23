# ADR-003 — Single local program in Go

**Date:** 2026-12-13
**Status:** Accepted — revised in place on 2026-12-16: the program runs the `git` of the machine, also
for the network; no database driver; the person confirms the programs that it calls.
Revised in place on 2026-12-17: `pre-commit`, only for who accepted the hooks of the records; a library of forms for
the terminal, and one that shows markdown there.
Revised in place on 2026-12-21: xp starts the editor itself, with no shell, and no longer confirms `sh`; and on
2026-12-22: the step that opens a file of settings is written for PowerShell on Windows, and the server watches the
binary it really is when the PATH finds another file by the name it was called by.
Revised in place on 2026-12-22: on Windows what xp starts opens no console window.
Revised in place on 2026-12-23: on Windows a program is found only in the folders that the `PATH` names, never in the
folder where xp runs.

## Context
The server is used by assistants on several machines of the owner, running Linux and macOS, and
the owner also wants to look at the backlog without the assistant. They have experience with Go and
with Python and, in an earlier project, already chose Go for the program that runs on every
machine, because it is a single binary.

## Decision
- The system is a single local program with no network service and two modes: an MCP server over
  standard input and output, started by the assistant, and a command line over the same records.
- The language is Go, with the official MCP SDK, distributed as a single binary.
- The program runs the `git` of the machine, for the records and for their remote (ADR-011). It opens no
  connection of its own. It also runs `ps` where there is no `/proc`.
  It runs `pre-commit` only where the person accepted the hooks of the records (ADR-008): `xp setup`, which asks about its path, to
  download them, and each write to run them, with no network.
- It calls each program by its full path, the one that the person confirmed. The first project of a host asks,
  and the choice is kept in the file of the host (ADR-002). Any path that can be executed is valid, wherever it
  is. A host where nothing was confirmed works with the absolute path that the `PATH` finds, except to
  create a project; what is found through a relative entry of the `PATH` waits for the confirmation. Windows looks
  first in the folder where a program runs, which the `PATH` does not name, and a repository could carry a `git.exe`
  there: xp asks only the folders that the `PATH` names, so that file is never the one found, offered or compared.
- The confirmed path is compared with what the `PATH` finds. Another one is asked about, once for each path, and
  the confirmed one stays in use meanwhile. When the confirmed one is gone, nothing runs until another is
  confirmed.
- On Windows every program that xp starts, but the editor, which is at the terminal of the person, is started with no
  console window (`CREATE_NO_WINDOW`) and hidden: an assistant starts the server with no console, and Windows would open
  a window for each console program, where what it asked would wait unseen.
- The editor is not one of the programs that xp confirms: the person names it, in the table `[editor]` of the file of
  the host, with `command` and `args`, or else in `VISUAL`, or else in `EDITOR`, as git and chezmoi read them. xp
  starts it itself, with `exec.Command` and no shell, on every system, with the path of the file after the arguments.
  The value of the variable is the program when its whole value is one, and otherwise words that xp splits at the
  spaces outside quotes; nothing else in it is read. On Windows a `.cmd` or a `.bat` can be started only by `cmd.exe`:
  xp writes the line, `cmd.exe /d /v:off /s /c ""<program>" "<arg>" "%XP_EDITED_FILE%""`, given as it is through
  `SysProcAttr.CmdLine`, with the path of the file in that variable, and refuses an argument with a `%`, a `"` or a
  line break, or that ends in `\`, and a program whose path has a `%`. `cmd.exe` is the one of `SystemRoot`. The step
  that `xp setup` prints to open a file of settings names that editor, quoted for the shell of the system, or `vi`, or
  `notepad` on Windows, when none is named or the one named cannot be started. On Windows the line is for PowerShell,
  Windows PowerShell 5.1 and PowerShell 7, and starts with its operator of calls, `&`, when the program is quoted. A `sh` that an older xp confirmed stays
  in the file, is read and is not used.
- Only a command that writes asks, and only at a terminal. Everything else says what was found and the command
  that confirms, `xp edit settings --program <name>=<path>`. The tool `create_project` takes the confirmed paths,
  which an assistant gives only with the yes of the person.
- The questions that create an item (ADR-009) are a form of `huh`, a library compiled into the binary, with newer versions of
  what it is made of: `bubbletea`, because the one of its release sometimes stopped drawing after the editor closed, which 2.1.2
  corrects, and `lipgloss`, because `glamour` needs it. A question with one short answer, as the path of a program, stays a line.
- What a person reads at a terminal (ADR-009) is shown by `glamour`, also compiled into the binary. The tables are laid out by xp
  with `lipgloss`, and the lines are broken by xp: `glamour` chooses by itself which column shrinks, cuts the headers of the
  narrow ones, and breaks an address in two.
- There is no web interface.

## Alternatives considered
- The first program that the `PATH` finds at each run — rejected because whoever changes the `PATH`, or a folder in
  it, would choose in silence what xp runs.
- The editor through `sh -c`, as before — rejected: Windows has no `sh`, and the line of `EDITOR` ran as code of a shell. Through
  PowerShell — rejected: it costs 135 to 220 ms a start, takes `EDITOR` as code of PowerShell, and still goes through `cmd.exe`
  for a batch file, expanding `%OS%` (spike 150). The file of a batch editor written in the line of `cmd.exe`, as Go writes it for a
  program — rejected: in a folder with a space 118 of 132 paths arrived broken, and a `&` in a name ran a command; with the
  path in a variable, 132 of 132 arrived whole (spike 150).
- Refusing a path inside the repository of the code, or in a folder that others can write — rejected: where the
  programs are is the choice of the person.
- A flag that accepts whatever is found — rejected because what is kept would not be what the person was shown.
- Questions written by xp itself, one line after the other — rejected: filling in, filtering, going back and several
  lines would be code of our own, and a later interface at the terminal needs the same family of libraries.
- Style written by xp itself over `goldmark`, which it already has — rejected by the owner, who saw both at the terminal and
  preferred `glamour`, knowing what it costs.
- The accessible mode of `huh` — not used: it does not show what is filled in, refuses Enter on it, opens no editor and
  fails with Ctrl+D. With a screen reader an item is created with the flags.
- Python with the official SDK, run through `uv` — rejected because it needs an interpreter and
  dependencies on every machine; the program also being a command line weighed heavily.
- TypeScript — rejected for the same installation cost and because the owner does not use it.
- A web interface over a CRUD API — rejected because it amounts to building an editor.
- A service that the hosts share — rejected: see ADR-004.

## Consequences
- With no network service there is no port, no authentication and no long-running process.
- The same core serves the MCP tools and the command line.
- `git` has to be installed. The way to the remote and its credentials are the ones the person already
  has in it.
- A person who has `VISUAL` and `EDITOR` set to two editors now sees the one of `VISUAL`, which xp did not read before.
- A value of `VISUAL` or `EDITOR` that only a shell understood, with a `$VAR`, a `~`, a pipe, a `;`, an assignment before the program
  or a `\` that escapes, no longer opens: its first word is not found, and the message says that xp starts it with no shell
  and how to name the editor in `[editor]`.
- The binaries come from cross-compilation, with no cgo.
- The forms add 2.5 MiB to the binary of a release, from 11.8 to 14.3, and nothing to the start of a command that asks nothing.
- `glamour` adds 9.6 MiB to it, up to 23.9, and 13 ms to the start of every command, `xp mcp` too, on the machine where it was
  measured: from 5 to 18 ms for `xp --version`, and from 26 to 38 ms for `xp mcp` until its first answer. Of these, 11 ms are of
  `chroma`, which colors code and reads all its languages and styles as the program starts, whether they are used or not; no version
  of it up to 2.27.0 does otherwise. `go-runewidth`, which cost more than that in other versions, builds its table only when it is needed
  since the one that the forms already brought, and so is not pinned.
- `lipgloss`, which the forms and `glamour` need, runs `tmux info` as the program starts, with the `tmux` of the `PATH`, when the output is a
  terminal inside tmux and `COLORTERM` does not say `truecolor`. It is one of the two programs that xp runs and nobody confirmed; the library has no way
  to turn it off. `xp mcp` does not run it, because its output is not a terminal.
- `xp mcp` runs the other: the file at the path that the server itself was started by, with `--version`, once the file changes, to say
  that the assistant must restart. The path is the one it was started by, with its links kept, only when the PATH finds this same
  binary by the name it was called by; otherwise it is the binary the server really is, so that a shim or a launcher does not hide a
  new release. It is xp itself, and only its version is asked.
- There are fewer MCP servers written in Go than in TypeScript or Python, so fewer ready-made
  examples. Verified on 2026-12-13: the official SDK is at version 1.9.1 and covers what this
  project uses, typed tools over standard input and output.
