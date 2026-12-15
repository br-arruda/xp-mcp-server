# xp-mcp-server

A local MCP server that keeps the structure of XP work in progress (iterations, stories, spikes,
reviews and technical debts) in a per-project database, so that an assistant reads and updates one
backlog item at a time.

## Using it

With [mise](https://mise.jdx.dev), install `xp` from the latest release. Add this to the `mise.toml`
of your project, or to `~/.config/mise/config.toml` to have it everywhere, and run `mise install`:

```toml
[tool_alias]
xp = "github:br-arruda/xp-mcp-server"

[settings]
minimum_release_age_excludes = ["xp"]

[tools.xp]
version = "latest"
bin = "xp"
```

mise hides a release for its first 24 hours; `minimum_release_age_excludes` lifts that for `xp` alone.

To build it from a clone of this repository instead, with Go installed:

```sh
go install ./cmd/xp
```

Register the server in the assistant, from inside the repository whose work it will record:

```sh
claude mcp add xp -- xp mcp
codex mcp add xp -- xp mcp
```

To try the code of a clone beside the installed `xp`, `mise run install-dev` builds it as
`xp-dev` in `~/.local/bin`; register that one with `xp-dev mcp` in place of `xp mcp`.

The server comes with a skill that tells the assistant how to keep its XP records through it, in
`skills/xp/`, and the binary carries it. Install it with:

```sh
xp install skill
```

It writes the skill to `~/.agents/skills/xp/` and links it from `~/.claude/skills/xp`. Run it
again after an upgrade to replace what it installed before. It never replaces a folder or a link
it did not install: when you already have a skill named `xp` there, it refuses and changes
nothing, and `xp install skill --name <name>` installs this one under another name: up to 64
lower-case letters, digits and hyphens, starting with a letter or a digit.
`mise run install-dev` installs the skill of the clone with `xp-dev install skill --name xp-dev`,
beside any `xp` skill you already have. A `~/.agents/skills/xp-dev/` folder left by an earlier
`install-dev`, which copied the skill without the mark of `xp install skill`, is refused: remove
it once by hand.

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
backlog, every iteration, open and closed, one iteration whole or one story or spike, to read and
write the text of a story, a spike or an iteration, to change the title and the document of a
story or spike, to reorder it or move it to another iteration, to change its status, to close
an iteration, and to read and change the settings of the project: where each artifact lives (the
project document, the decisions, the contracts, the spikes and the texts of the items), in the
repository or in the folder of the project, and the language in which the records are written:
the predominant language of the repository (the default), the language of the user, or a fixed
language named in the setting. The server only keeps and answers the language; the assistant
works out which one it is, and nothing is translated. The texts of the items live only in the
folder of the project, because the server never reads or writes files of the repository. The
text is the prose kept apart from the record, by default in `iterations/<iteration>.md` and
`iterations/<iteration>/<item>.md` in the folder of the project, or under the path the settings
give the texts of the items; a text not yet written is read empty, with the path where it will be.
Changing a destination moves no file: a text already written stays where it is, and only texts
written afterwards go under the new path. A write gives the version
of the text it read and is refused, with the text as it is now, when the file changed since, by
another agent or in an editor; the copy it replaced stays beside the file as `<name>.previous`.

The same binary is the command line. A command puts the verb first and the type of record after
it: `xp <verb> [type] [flags] <label>`. For a story or a spike the type may be left out, because
one label names one item in the whole project; given, it is checked against the record. No record
may be labeled with a word of the command line.

```sh
xp create project <label>
xp create iteration <label> "<title>"
xp create story --iteration <label> --criterion "<text>" --points 2 <label> "<title>"
xp create spike --iteration <label> --uncertainty "<text>" --time-box 2h <label> "<title>"
xp backlog
xp list projects
xp list iterations
xp list iterations --status closed
xp list items
xp list stories --iteration <label> --status done
xp list spikes
xp show <label>
xp show story <label>
xp show --output json <label>
xp show iteration <label>
xp show text <label>
xp show text iteration <label>
xp show text --path <label>
xp edit --title "<title>" --criterion "<text>" <label>
xp edit <label>
xp edit text <label>
xp edit text iteration --from <file> <label>
xp edit text --append --from - <label>
xp show settings
xp edit settings --storage local --path notes/ item_texts
xp edit settings --mode fixed --language English language
xp move --before <other label> <label>
xp move --iteration <iteration label> <label>
xp status <label> <status>
xp status --reason "<text>" <label> discarded
xp status --discovery "<text>" <spike> done
xp status --by "<who>" <label> in_progress
xp close iteration --reason "<text>" <label>
xp delete <label>
xp list items --deleted
xp show --deleted <label>
xp recover <label> <status it had>
```

`--criterion` and `--uncertainty` repeat, one value each; given to `xp edit`, they replace the
whole list. `xp edit` without field flags opens `$EDITOR` on the title and the document as YAML,
and `xp edit text` without `--from` opens it on the text; `--from -` reads the standard input.
The commands that act inside a project accept `--project <label>` before the arguments, for a
repository with more than one open project, and `xp <verb> [type] --help` shows its flags.
`--output json` or `--output yaml` prints the record a command reads or writes, as the tools
answer it, for a script to read.

Deleting and recovering are for a person at the terminal: the MCP server offers neither, and its
tools answer only that the label belongs to a deleted story or spike. `xp delete` removes nothing
from the database; `xp recover` brings the item back with the status it had when it was deleted.
A closed iteration takes back only what agrees with its record: no pending or in-progress item,
and a discarded one only when the iteration ended, not when it closed as finished.

## Releases

A release is cut by GitHub Actions, with no manual step, at every push to `master` that brings a
`feat` or a `fix` commit since the last release, once the check of that push passes. The version
follows the commits ([svu](https://github.com/caarlos0/svu)): a `fix` raises the patch and a `feat`
the minor. While the project is at 0.x, a breaking change also raises only the minor. A push that
raises no version releases nothing.

The version and the notes read the commits by two rules. `svu` also raises the version for a
breaking mark on any type (`refactor!:`) and for `feat:` or `fix:` anywhere in a subject, while the
notes list only the subjects that start with `feat` or `fix`. Such a commit alone cuts a release
whose notes hold only the pull requests it brings.

The job pushes the tag before it publishes the release, so when a release fails after that, running
the job again finds the tag and releases nothing: delete the tag on GitHub, then run the job again.

Each release ([GoReleaser](https://goreleaser.com), configured in
[`.goreleaser.yaml`](.goreleaser.yaml)) holds one archive of `xp` for Linux and one for macOS, each
on amd64 and arm64, with the file of their checksums. Its notes list the `feat` and `fix` commits
since the release before, under Features and Fixes, and below them the pull requests the release
brings. `xp --version` answers the version, the commit and the date of the build.

## Checking the code

With Go and [mise](https://mise.jdx.dev) installed:

```sh
mise run check
```

It runs `go vet`, the linter and the tests. The linter also fails on a file that is not formatted,
without rewriting it. Its version is pinned in `mise.toml`, and mise installs it on the first run.

GitHub Actions runs the same `mise run check` on every pull request and on every push to `master`
([`.github/workflows/ci.yml`](.github/workflows/ci.yml)), and a failing check fails the run.

`mise run build` builds the binary into `bin/xp`, which git ignores.

```sh
mise run release-check
```

It validates the GoReleaser configuration and builds the release of the four platforms into
`dist/`, which git ignores, without publishing anything. GitHub Actions runs it on every pull
request and every push to `master`, so a broken release configuration shows before the merge.

Commit messages follow [Conventional Commits](https://www.conventionalcommits.org), with the types
listed in the Convention section of [`docs/contract.md`](docs/contract.md). With
[pre-commit](https://pre-commit.com) installed, install the hooks once in each clone so that git
refuses a message that breaks the rule:

```sh
pre-commit install
```

The same hooks refuse a commit that adds a conflict mark or a secret, or that leaves the Go code
failing formatting, `go vet` or the linter.

GitHub Actions runs `mise run check` on every pull request and on every push to `master`, and hands
the coverage the tests wrote to [SonarQube Cloud](https://sonarqube.us/dashboard?id=br-arruda_xp-mcp-server),
which runs no test itself. A failing check or a failing Quality Gate fails the run. GitHub gives a
pull request from a fork no identity to sign in with, so its analysis cannot run; its check does.

`mise run sonar` sends an analysis by hand to another Sonar server. It needs `sonar-scanner` on the
`PATH`, and `SONAR_TOKEN=<token>` and `SONAR_HOST_URL=<server address>` in a `.env` at the root of
the clone, which git ignores.
