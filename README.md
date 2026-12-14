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

The skill stands by itself. If the assistant also has an older skill for the same work, turn that
one off in the project where you use this one, so that only one of them reaches the assistant.
In Claude Code that is the `skillOverrides` setting, in the `.claude/settings.local.json` of that
project, which the `/skills` menu also writes:

```json
{ "skillOverrides": { "xp": "off" } }
```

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

`mise run build` builds the binary into `bin/xp`, which git ignores.

Commit messages follow [Conventional Commits](https://www.conventionalcommits.org), with the types
listed in the Convention section of [`docs/contract.md`](docs/contract.md). With
[pre-commit](https://pre-commit.com) installed, install the hooks once in each clone so that git
refuses a message that breaks the rule:

```sh
pre-commit install
```

The same hooks refuse a commit that adds a conflict mark or a secret, or that leaves the Go code
failing formatting, `go vet` or the linter. Before a push they run the tests, then `mise run sonar`,
which sends the analysis of the branch, or of its open pull request, to Sonar and fails when the
Quality Gate fails; `SKIP=sonar git push` skips it. The Go checks are the `lint` and `test` tasks
of `mise run check`, so both use the same versions.

`mise run sonar` needs `sonar-scanner` and an authenticated [gh](https://cli.github.com) on the
`PATH`, a working tree with no uncommitted change to tracked files, and the pushed branch checked
out. It reads `SONAR_TOKEN` and `SONAR_HOST_URL` from the environment or, when they are not set
there, from lines `SONAR_TOKEN=<token>` and `SONAR_HOST_URL=<server address>` in a `.env` at the
root of the clone, which git ignores. After each merge, run it on `master` to analyse `master`.
