# xp-mcp-server

A local MCP server that keeps the structure of XP work in progress (iterations, stories, spikes,
reviews and technical debts) in a per-project database, so that an assistant reads and updates one
backlog item at a time.

## Using it

With Go installed, build and install the `xp` binary from a clone of this repository:

```sh
go install ./cmd/xp
```

Register the server in the assistant, from inside the repository whose work it will record:

```sh
claude mcp add xp -- xp mcp
codex mcp add xp -- xp mcp
```

To try the code of a clone beside the installed release, `mise run install-dev` builds it as
`xp-dev` in `~/.local/bin`; register that one with `xp-dev mcp` in place of `xp mcp`.

The server comes with a skill that tells the assistant how to keep its XP records through it, in
`skills/xp/`. `mise run install-dev` also installs it as `xp-dev` in `~/.agents/skills/xp-dev/`,
linked from `~/.claude/skills/xp-dev`, beside any `xp` skill you already have.

The server finds the repository from the directory it is started in, so the repository needs a
git remote named `origin`. Records live outside the checkout, in
`~/.local/share/xp/<organization>/<repository>/<project>/`.

The assistant gets tools to create a project, an iteration, a story and a spike, to read the open
backlog or one story or spike, and to change the status of a story or spike. The same binary is the
command line:

```sh
xp backlog
xp status <label> <status>
xp status --reason "<text>" <label> discarded
xp status --discovery "<text>" <spike> done
xp status --by "<who>" <label> in_progress
```

Both accept `--project <label>` before the arguments, for a repository with more than one open
project.

## Checking the code

With Go and [mise](https://mise.jdx.dev) installed:

```sh
mise run check
```

It runs `go vet`, the linter and the tests. The linter also fails on a file that is not formatted,
without rewriting it. Its version is pinned in `mise.toml`, and mise installs it on the first run.
