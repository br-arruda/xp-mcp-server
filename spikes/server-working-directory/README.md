# Spike: how does the server know which repository the assistant is in?

Time box: 30 minutes, on 2026-12-13. The code here is throwaway; nothing in it is meant to be
promoted.

## Question

When an assistant starts an MCP server over standard input and output, how does that server find
out which repository (checkout) the assistant is working in?

## Answer

The server process is born in the working directory of the assistant's session, in both Claude
Code and Codex, so the mechanism is: read the process working directory once at start, resolve
the checkout with `git rev-parse --show-toplevel` from there, and read `origin`. The protocol's
roots must not be used: they are deprecated since protocol version 2026-07-28, and Codex answers
the request with an empty list.

The working directory is the directory the session was started in, which may be a subdirectory
of the checkout, so the server must resolve the top level and never treat the working directory
as the checkout itself.

## What was proven

Versions: Claude Code 2.1.346, Codex 0.171.0, Go SDK 1.9.1, Linux. `$W` is a disposable
directory outside this repository; `$W/checkout` is a git repository created for the test, with
`origin` set to `https://example.com/acme/sample.git` and a subdirectory `sub`. `$W/probe` is
this spike, built with `go build -o $W/probe .`; it appends what it sees to the log file given
as its only argument and exposes one tool, `where_am_i`, that returns the same data. The prompt
in every run was "Call the where_am_i tool of the probe MCP server once and print its JSON
result verbatim. Do nothing else."

1. **Claude Code starts the server in the directory the session was launched from, not in the
   checkout root.**
   `cd $W/checkout/sub && claude -p "<prompt>" --mcp-config $W/claude-mcp.json --strict-mcp-config --allowedTools mcp__probe__where_am_i`
   Result: `"working_dir": "$W/checkout/sub"`, `"git_top_level": "$W/checkout"`,
   `"git_origin": "https://example.com/acme/sample.git"`.
   The tool result of this run was rejected because of a defect in the probe's output schema;
   the values come from the probe's log file, written before the rejection.

2. **Claude Code sets `CLAUDE_PROJECT_DIR` in the server's environment, and it also holds the
   launch directory, not the checkout root.** Same run as 1.
   Result: `"CLAUDE_PROJECT_DIR": "$W/checkout/sub"`, `"PWD": "$W/checkout/sub"`.
   Claude Code passes its whole environment to the server (67 variables in this run).

3. **Claude Code negotiates protocol 2026-07-28, declares the roots capability and returns one
   root, the directory of the run, but only through the new multi round-trip request.**
   `cd $W/checkout && claude -p "<prompt>" --mcp-config $W/claude-mcp.json --strict-mcp-config --allowedTools mcp__probe__where_am_i`
   Result: `"protocol_version": "2026-07-28"`, `"roots": ["file://$W/checkout"]`,
   `"roots_via": "multi round-trip input request"`, `"working_dir": "$W/checkout"`.
   In the same run the SDK refused the plain call: `"roots/list" cannot be sent while serving a
   request on protocol version 2026-07-28: return an InputRequests map instead`.

4. **Codex starts the server in the directory the session was launched from, not in the
   checkout root.**
   `cd $W/checkout/sub && codex exec --ephemeral -s read-only -c 'mcp_servers.probe.command="$W/probe"' -c 'mcp_servers.probe.args=["$W/codex-run1.log"]' -c 'mcp_servers.probe.default_tools_approval_mode="approve"' "<prompt>"`
   Result: `"working_dir": "$W/checkout/sub"`, `"git_top_level": "$W/checkout"`,
   `"git_origin": "https://example.com/acme/sample.git"`.

5. **Codex passes the server a reduced environment with no variable naming the project.**
   Same run as 4.
   Result: the only variables are `HOME`, `LANG`, `LOGNAME`, `PATH`, `SHELL`, `TERM`, `USER`
   (no `PWD`, no `XDG_*`). `git` was still found through `PATH`.

6. **In Codex the working directory is the session's working root, not the directory of the
   operating system process that launched it.**
   `cd $W && codex exec --ephemeral -s read-only -C $W/checkout -c ... "<prompt>"` (same `-c`
   options as 4, log file `codex-run2.log`)
   Result: `"working_dir": "$W/checkout"`.

7. **Codex does not declare the roots capability and answers `roots/list` with an empty list.**
   Same run as 6.
   Result: `"protocol_version": "2025-06-18"`, `"roots_capability_declared": false`,
   `"roots": []`, `"roots_via": "standalone roots/list request"`.

8. **The Go SDK sends `roots/list` even to a client that declared no roots capability, and the
   call blocks until its context expires when the client does not answer.**
   `(printf '%s\n' '<initialize with "capabilities":{}>' '<notifications/initialized>'; sleep 6) | $W/probe $W/raw.log`
   Result: `"roots_capability_declared": false`, `"roots_error": "context deadline exceeded"`.

9. **Documentation read before the experiment, consistent with the runs.**
   - MCP specification 2026-07-28, "Roots": deprecated by SEP-2577; "existing implementations
     SHOULD migrate to passing directories or files via tool parameters, resource URIs, or server
     configuration".
   - Claude Code documentation, "Add a local stdio server": "Claude Code sets
     `CLAUDE_PROJECT_DIR` in the spawned server's environment to the project root, so your server
     can resolve project-relative paths without depending on the working directory".
   - Codex source, stdio server launcher: the `cwd` key of a server entry sets the process
     working directory, and when it is omitted the launcher falls back to "the caller's runtime
     working directory". Only `env` and `env_vars` add variables to the reduced environment.

## What was not checked, and why

The limit was two trivial non-interactive runs per assistant, without touching the user's global
configuration.

1. **A session that changes directory after the server has started** (entering a git worktree,
   `cd`, an added directory). The working directory is read at process start, so it would be
   stale unless the assistant restarts the server. Not run: it needs a longer, non-trivial
   session.
2. **Interactive sessions and the desktop and editor integrations.** Only `claude -p` and
   `codex exec` were run. An integration that is not started from a terminal may give the server
   another working directory.
3. **A server registered in the user's global configuration or in a project file** (`.mcp.json`,
   a project `config.toml`). Only command-line configuration was used, to stay away from the
   global configuration and from the approval a project file asks for.
4. **The Codex `cwd` key.** Read in the source, not run. A user who sets it moves the server
   away from the session directory.
5. **macOS.** ADR-003 targets Linux and macOS; only Linux was run.
6. **What Claude Code returns as roots when launched from a subdirectory.** The run from the
   subdirectory lost the roots to the probe defect described in proof 1; the run that returned
   roots was made from the checkout root, where the two candidates coincide.
7. **The Claude Code runs were started from inside another Claude Code session.** Its `CLAUDE_*`
   variables were inherited, so only `CLAUDE_PROJECT_DIR`, absent from the parent shell, can be
   attributed to the client under test. The size of the environment (67 variables) is the
   parent's.

## What this changes in the next stories

**Creation of the project database**

- The server identifies the project once, at start: working directory, then
  `git rev-parse --show-toplevel`, then `git remote get-url origin`. It needs `git` on `PATH`,
  which both assistants provide.
- The working directory can be any directory inside the checkout. A test must start the server
  from a subdirectory and get the same project.
- The working directory may be outside any git repository, or the repository may have no
  `origin`. ADR-002 does not say what happens then; that needs a decision before the story is
  written.
- The location of the database must be derived from `HOME` alone. Codex does not forward
  `XDG_DATA_HOME` or any other variable outside the seven listed in proof 5, while Claude Code
  forwards everything, so a path built from `XDG_*` would give the same project two different
  databases depending on the assistant.
- `CLAUDE_PROJECT_DIR` adds nothing to the working directory in the cases run and does not exist
  in Codex; the server should not depend on it.

**Signature of the tools**

- The tools do not need a path parameter for the cases that were run: the assistant does not
  have to inform the checkout on each call.
- The server must not call `ServerSession.ListRoots`: it is refused inside a request under
  protocol 2026-07-28, returns nothing useful under Codex and blocks with a client that stays
  silent.
- Unchecked item 1 becomes an acceptance criterion of the first story that exposes a tool: with
  the session moved to a worktree of the same repository, the tool still answers for the right
  project. A linked worktree shares `origin`, so identifying by `origin` is expected to hold,
  but files written to "the repository" would go to the checkout the server was born in. If
  that criterion fails, the fallback the specification itself recommends is an optional path
  parameter on the tools; choosing it is a decision for the owner, not taken here.
- Unchecked items 2 and 3 become acceptance criteria of the story that documents how to register
  the server in each assistant.

## Extension: git worktrees

Time box: 30 minutes, on 2026-12-13. This extension checks unchecked item 1 above for git
worktrees.

### Question

When the assistant's session is in a linked git worktree, does the server still identify the
right project? Which directory and which `origin` does it see, and is the server process
restarted when the session changes directory?

### Answer

Yes for the project, not always for the checkout. Every linked worktree reports the same
`origin` as the main checkout, so identifying the project by `origin` at start holds in every
case run, and the project database, derived from `HOME` and `origin`, is the same. What the
server sees as its checkout is the directory the session was in when the server was born: a
session started in a worktree gives a server in that worktree, but a session that enters a
worktree later, or changes directory through its shell, keeps the same server process in the
old directory. Neither assistant restarted the server in any run. In Claude Code only the
deprecated roots follow the session into the worktree.

### What was proven

Versions as above. `$W` is a new disposable directory; `$W/checkout` is a git repository with
`origin` set to `https://example.com/acme/sample.git` and a subdirectory `sub`, and
`$W/wt-linked` is a linked worktree of it made with `git worktree add $W/wt-linked -b feature`.
The probe now also records its process id (`pid`), the instant the process started
(`process_started`) and `git rev-parse --path-format=absolute --git-common-dir`, in every log
line and every tool result, so two calls answered by one process show the same `pid` and
`process_started`. The Claude Code runs use
`--mcp-config $W/claude-mcp-N.json --strict-mcp-config`, and the Codex runs the same `-c`
options as proof 4 above, each with its own log file.

1. **Git alone: a linked worktree has its own top level and shares `origin` and the common
   directory with the main checkout.**
   `cd $W/wt-linked/sub && git rev-parse --show-toplevel && git remote get-url origin && git rev-parse --git-common-dir`
   Result: `$W/wt-linked`, `https://example.com/acme/sample.git`, `$W/checkout/.git`.

2. **Claude Code, session started in the main checkout that enters a worktree with the
   `EnterWorktree` tool: the server is the same process and still sees the main checkout;
   only the roots move.**
   `cd $W/checkout && claude -p "<call where_am_i; call EnterWorktree with path $W/checkout/.claude/worktrees/wt-enter; call where_am_i again>" ... --allowedTools "mcp__probe__where_am_i EnterWorktree"`
   (the worktree was made beforehand with `git worktree add`, because the tool only enters
   existing worktrees under `.claude/worktrees/`)
   Result: both calls `"pid": 1274122` with the same `process_started`, `"working_dir"` and
   `"git_top_level": "$W/checkout"`, `"git_origin": "https://example.com/acme/sample.git"`,
   `CLAUDE_PROJECT_DIR` `$W/checkout`; `"roots"` went from `file://$W/checkout` to
   `file://$W/checkout/.claude/worktrees/wt-enter`.

3. **Claude Code, session started inside a linked worktree: the server is born there.**
   `cd $W/wt-linked && claude -p "<call where_am_i; cd $W/wt-linked/sub; pwd; call where_am_i again>" ... --allowedTools "mcp__probe__where_am_i Bash"`
   Result: `"working_dir"`, `"git_top_level"` and `CLAUDE_PROJECT_DIR` `$W/wt-linked`,
   `"git_common_dir": "$W/checkout/.git"`, `"git_origin": "https://example.com/acme/sample.git"`.

4. **Claude Code, session started with the `--worktree` option: the server is born in the new
   worktree.**
   `cd $W/checkout && claude -w flagwt -p "<call where_am_i once>" ... --allowedTools mcp__probe__where_am_i`
   Result: `"working_dir"` and `"git_top_level": "$W/checkout/.claude/worktrees/flagwt"`,
   `"git_origin": "https://example.com/acme/sample.git"`.

5. **Claude Code, a `cd` through the shell tool changes nothing the server sees.** Same run as 3.
   Result: `pwd` printed `$W/wt-linked/sub`; both calls `"pid": 1274223` with the same
   `process_started` and `"working_dir": "$W/wt-linked"`.

6. **Codex, linked worktree as the session's working root: the server is born there, and a
   `cd` through the shell changes nothing it sees.**
   `cd $W && codex exec --ephemeral -s read-only -C $W/wt-linked -c ... "<call where_am_i; run cd $W/wt-linked/sub && pwd; call where_am_i again>"`
   Result: `pwd` printed `$W/wt-linked/sub`; both calls `"pid": 1274630` with the same
   `process_started`, `"working_dir"` and `"git_top_level": "$W/wt-linked"`,
   `"git_common_dir": "$W/checkout/.git"`, `"git_origin": "https://example.com/acme/sample.git"`.
   Codex runs each shell command as a separate `bash -lc` in the working root, so a `cd` does not
   even persist between its own commands.

7. **Documentation read, consistent with the runs.**
   - Claude Code `--help`: `-w, --worktree [name]` creates a git worktree for the session.
     The `EnterWorktree` tool switches the session into a new or existing worktree under
     `.claude/worktrees/`, and the Bash tool keeps a `cd` only while it stays inside the working
     directories.
   - Codex `exec --help`: `-C, --cd <DIR>` and `--worktree` ("Run the session in a new managed
     Git worktree"). Codex source, TUI slash commands: `/cd` ("change the current working
     directory") and `/worktree` (start or continue a conversation in a separate worktree).
     The TUI offers no command that restarts MCP servers; a reload exists only as the app-server
     request `config/mcpServer/reload`.

### What was not checked, and why

1. **Codex `/cd` and `/worktree` in the middle of a session.** They exist only in the
   interactive TUI, and this spike is limited to non-interactive runs. Whether Codex restarts
   MCP servers when `/cd` changes the working directory is not known.
2. **Codex `--worktree`.** `codex exec --worktree` refuses `--ephemeral`
   (`Error: --worktree cannot be combined with --ephemeral`), and a non-ephemeral run stores a
   session under the user's Codex directory, which this spike must not touch. By analogy with
   proof 6 the server would be born in the managed worktree, but that is not proven.
3. **`EnterWorktree` with a new name instead of an existing path.** Only the path form was run;
   the name form creates the worktree first and should behave as proof 2.
4. **Interactive Claude Code sessions.** Only `claude -p` was run; the `/mcp` reconnect of an
   interactive session restarts the server, and in which directory is not known.
5. The limits of the first spike still apply: Linux only, command-line configuration only.

### What this changes in the next stories

- Identification at start (the first story) holds: `origin` is the same in every worktree, so
  the project and its database are the same whichever worktree the session is in. Nothing in
  the earlier sections is contradicted.
- The checkout the server writes "repository" files to (decisions, spikes, the project
  document, per ADR-002) is the top level of the directory it was born in. A session that
  enters a worktree after start (Claude Code `EnterWorktree`, probably Codex `/cd` and
  `/worktree`) would get those files in the main checkout, not in the worktree it is working
  in. This is now proven for Claude Code, so the acceptance criterion proposed above for the
  first story that writes a repository file stands, and it fails without a change: the owner
  must choose between an optional path parameter on the tools (the fallback the specification
  recommends) and documenting that such sessions must restart the server.
- Roots are not a way out: they follow the worktree in Claude Code but are deprecated, empty in
  Codex, and only reachable through the multi round-trip request.
- `git rev-parse --show-toplevel` is the right call for the checkout and must not be replaced by
  `--git-common-dir`, which points to the main checkout's `.git` from every worktree.
