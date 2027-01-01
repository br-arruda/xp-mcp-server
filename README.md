# xp-mcp-server

[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/br-arruda/xp-mcp-server/badge)](https://scorecard.dev/viewer/?uri=github.com/br-arruda/xp-mcp-server) [![OpenSSF Best Practices](https://www.bestpractices.dev/projects/18929/badge)](https://www.bestpractices.dev/projects/18929)

A local MCP server, and a command line, that keep the records of XP work in progress (iterations, stories, spikes and bugs) as markdown files in a git repository of their own, so that an assistant reads and updates one backlog item at a time, a person edits the same files in any editor, and both work with no network.

This version does not read the SQLite records of 0.1.0, and leaves those files untouched, where they are.

## Installing

With [mise](https://mise.jdx.dev), install `xp` from the latest release. Add this to the `mise.toml` of your project, or to `~/.config/mise/config.toml` to have it everywhere, and run `mise install`:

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

**On Windows,** each release has a zip of `xp` for amd64 and, from the first one after 0.21.0, one for arm64: `xp-mcp-server_<version>_windows_amd64.zip` and `xp-mcp-server_<version>_windows_arm64.zip`, with `xp.exe`, its licence, the ones of the libraries inside it and this README. Install it in one of two ways:

- With mise, by the same lines as above, which are the ones that `xp setup` writes for mise: mise takes the zip of your processor on Windows and puts `xp.exe` on the `PATH`. Or, to have it everywhere, run `mise use -g github:br-arruda/xp-mcp-server`, which declares it under that name, with no alias.
- By hand: download the zip from the [latest release](https://github.com/br-arruda/xp-mcp-server/releases/latest), take `xp.exe` out of it and put it in a folder that is on your `PATH`.

`xp setup` offers the hooks of the records on Windows as everywhere, and they need [pre-commit](https://pre-commit.com/#install) there too, as with `pip install pre-commit`.

Each file of a release, from the first one after 0.16.1, has an [attestation of GitHub](https://docs.github.com/en/actions/concepts/security/artifact-attestations), which says the commit and the workflow that built it. mise checks it by itself when it installs. For a file downloaded by hand, [`gh`](https://cli.github.com) checks it, and refuses a file that is not as it was built:

```sh
gh attestation verify <file> --repo br-arruda/xp-mcp-server --source-ref refs/heads/master
```

From the first release after 0.20.0 the attestation is also a file of the release, `xp-mcp-server_<version>.intoto.jsonl`, which the same command takes with `--bundle`.

To build it from a clone of this repository instead, with Go installed:

```sh
go install ./cmd/xp
```

`xp` runs `git`, which has to be installed, and starts your editor itself, with no shell (see [Configuration](#configuration)). Where there is no `/proc`, as on macOS, it also runs `ps`; on Windows it runs no `ps` and asks Windows for the names of the programs that run and for which one started each. Inside tmux, when `COLORTERM` does not say `truecolor`, a command run at the terminal also runs `tmux info`, with the `tmux` of the `PATH`, to know how many colors there are; that one is not asked for.

Register the server in the assistant; `xp setup` ends with these lines when it is missing (see below):

```sh
claude mcp add --scope user xp -- xp mcp
codex mcp add xp -- xp mcp
```

The server comes with a skill that tells the assistant how to keep its XP records through it, in `skills/xp/`, and the binary carries it. Prepare the machine with:

```sh
xp setup
```

It installs the skill, with its agents, asks about `git` and `ps` when you did not confirm them on this machine yet, and then, inside the repository of your code, completes the repository of the records and asks about its hooks (see [Hooks](#hooks)). Outside a repository of code it installs the skill and says how to create the records or bring those of another machine. `xp setup --only skill` installs only the skill, and `xp setup --only hooks` only the records and their hooks, asking about the programs too. To the question about the programs, `later` confirms none of them, and the first project asks when `git` was not confirmed before. With no terminal, `xp setup` confirms none and says how to do it. Run it again after an upgrade: it says what was already in place and what it changed.

At its end, `xp setup` with no `--only` lists what only you can do, each with what to paste: registering the server in Claude Code and in Codex, turning it on where you turned it off or refused it, and declaring `xp` in mise when the repository of your code has a file of mise. Those files are the ones that the configuration of mise lists for a project (`mise.toml`, `mise.local.toml`, `.config/mise.toml`, the `conf.d` folders, their dotfiles and local companions), with the aliases of any of them, and `.tool-versions`, which alone does not say that the project uses mise; the files of an environment, as `mise.production.toml`, are not read. The lines are the tables above that the first of them does not have yet. It only reads where they keep this: `~/.claude.json`, the `.mcp.json` of the repository and the `disabledMcpjsonServers` of `.claude/settings.local.json`, `.claude/settings.json` and `~/.claude/settings.json` for Claude Code, and `config.toml` in `$CODEX_HOME`, or `~/.codex`, for Codex, with the `.codex/config.toml` at the root of the repository over it, where each key that it sets of a server of the same name comes before yours; a server counts when it runs this program with `mcp`. The file of the repository counts only when your `config.toml` says that you trust the repository, with `trust_level = "trusted"` in `[projects."<its path>"]`, as Codex reads it only in a project that you trust; as Codex does, `xp` looks for the path of the repository itself with no link in it, or for the one of the main checkout when you are in a worktree, and not for a folder above it nor for a path through a link. What is done, an assistant that is not installed, and mise in a repository with no file of its own are left out; when a file cannot be read, it says that it is unknown, and why, as with a `projects` of the wrong shape in the `config.toml` of Codex, with which Codex does not start either. It never writes in them, nor runs the assistants. The command names this program as it was started, as `xp-dev` for the development build, and by its full path when the `PATH` does not find it by that name, quoted for the shell when it needs to be. With `--output json`, the list is in `for_the_person`, each with `what`, its `state`, `missing`, `disabled` or `unknown`, the `command` and, when unknown, `why`.

It writes the skill to `~/.agents/skills/xp/` and links it from `~/.claude/skills/xp`, and replaces what it installed before. It never replaces a folder or a link it did not install: when you already have a skill named `xp` there, it writes neither the skill nor its agents, still sets up the records, and says so; `xp setup --skill-name <name>` installs this one under another name: up to 55 lower-case letters, digits and hyphens, starting with a letter or a digit and not ending in `-backlog`, `-contract` or `-wave`, so that `<name>-contract` fits in the 64 characters of the name of a skill.

Beside it, and linked in the same way, it installs three small skills, each called by its name, after `/` in Claude Code and after `$` in Codex:

- **`<name>-backlog`,** `/xp-backlog high <idea>` in Claude Code and `$xp-backlog high <idea>` in Codex, sends one idea to the backlog without stopping the work in progress. `insane`, `high`, `low` or `lowest`, when it is the first word, is the priority. What is `insane` goes to the open iteration, what is `low` or `lowest` to the backlog, in no iteration, and the assistant chooses for the others. It answers in one line with the number, the title, the priority and where it went.
- **`<name>-contract`,** `/xp-contract` in Claude Code and `$xp-contract` in Codex, brings the contract of the project up to date with what you decided or corrected in the conversation. It asks which of at most 5 rules to write, and commits only the ones that you choose; what follows the call, if anything, is a rule in your own words.
- **`<name>-wave`,** `/xp-wave` in Claude Code and `$xp-wave` in Codex, runs a wave of work: it plans as many fronts as do not conflict, with what you talked about and what the backlog has ready about it, each with a writer in a worktree of its own and a new reviewer, then joins them in one branch, has the whole reviewed again and opens the pull request, whose merge waits for your yes. What follows the call, if anything, is the model and the effort of the writers and the model and the effort of the reviewers, in this order; the assistant chooses what is missing, and says which.

Only you call `<name>-wave`: the assistant does not start it by itself, and it puts nothing in its context until you do. The other two the assistant may also use by itself: `<name>-backlog` when you tell it an idea to keep for later, and `<name>-contract` when you correct the same behaviour a second time.

The three are installed and updated with the skill, and refused with it: a folder or a link of your own at `<name>-backlog`, `<name>-contract` or `<name>-wave` leaves the skill, its small skills and their agents as they are, also when an upgrade would install them again, and says so. It also writes the two agents the skill delegates to, `<name>-writer` and `<name>-reviewer`, to `~/.claude/agents/` and `~/.codex/agents/` (or `$CODEX_HOME/agents/`), and says for each whether it installed, updated or left it; a file there that xp did not write, or any link, is left as it is.

On Windows, where only an administrator or the Developer Mode makes a link, `xp setup` copies the skill, and its small skills, into `~/.claude/skills/` too, in place of the links, and an update replaces the copies too; a folder there that xp did not install is refused, as everywhere. It asks about the hooks of the records there as everywhere. Every line that `xp` prints to paste is written there for PowerShell, both Windows PowerShell 5.1 and PowerShell 7.

The writer and the reviewer read and update the item that they work on by the server: in Codex they have the servers of the session, and in Claude Code `xp setup` gives them the ones of `xp` by the names that they are registered by. When you register the server by another name later, run `xp setup --only skill` again.

The installed skill says, in its first lines, the version of `xp` it came from, and the server says its own to the assistant when it starts. After an upgrade, the first command of `xp` other than `xp mcp`, `xp setup --only hooks`, `--version` and `--help` installs again, under their names, the skills and agents that an earlier release of the same program installed, or, for a development build, another commit; and says so in one line. A release never takes back the skill of a later one, and a development build and a release leave each other's alone. The server only tells the assistant that they are of another version. Restart the assistant to use the new server.

From the backlog the skill proposes the next iterations, each with its items and the reason of the group, and moves them only after your yes. What needs refinement it investigates first, before any code, and then brings you each decision with its alternatives and the one that it recommends. It also proposes how to break an iteration or an item that you ask to break.

The skill stands by itself. If the assistant also has an older skill for the same work, turn that one off in the project where you use this one, so that only one of them reaches the assistant. In Claude Code that is the `skillOverrides` setting, in the `.claude/settings.local.json` of that project, which the `/skills` menu also writes:

```json
{ "skillOverrides": { "xp": "off" } }
```

## First use

The server finds the repository of your code from the directory it is started in. The git remote named `origin` gives it an organization and a name: `https://example.com/acme/sample.git` is `acme/sample`. A git repository with no remote is enough too: there you say the organization once, as in `xp create project -o acme website`, and the default of the folder keeps it. Ask the assistant to start a project, or do it at the terminal. The first project of a machine asks which programs `xp` calls, unless `xp setup` already did: Enter confirms each path, or write another.

```console
$ xp create project website
xp calls these programs. Enter confirms the path that was found, or give another.
git [/usr/bin/git]: 
ps [/usr/bin/ps]: 
Project "website" created; it is now the default of /srv/code/sample.
$ xp create iteration "First release"
Iteration 1 created.
$ xp create story --iteration 1 --acceptance-criteria "- A visitor signs in by a link in the mail." --acceptance-criteria "- (client) The mail reads well." --acceptance-criteria "- An old link is refused." --points 3 "Sign in"
Story 1 created in iteration 1.
$ xp create spike --iteration 1 --uncertainties "- Does the provider send a refresh token?" --time-box 2h --priority high "Sign-in provider"
Spike 2 created in iteration 1.
$ xp create story --iteration 1 --acceptance-criteria "- A visitor signs out." --points 1 --depends-on 1 "Sign out"
Story 3 created in iteration 1.
$ xp backlog

   Project website

  1 validation waits for you:  xp list criteria --client

  ## Iteration 1: First release

  0 of 3 done, 0 of 4 points done

  NUMBER │ TYPE │ PRIORITY │ STATUS  │ ESTIMATE │ CREATED    │ TITLE            │ NEEDS
  ───────┼──────┼──────────┼─────────┼──────────┼────────────┼──────────────────┼──────
  2      │ K    │ high     │ ready   │ 2h       │ 2026-12-16 │ Sign-in provider │
  1      │ S    │ normal   │ ready   │ 3        │ 2026-12-16 │ Sign in          │
  3      │ S    │ normal   │ waiting │ 1        │ 2026-12-16 │ Sign out         │ 1
```

This is how a terminal shows it, with colors and at its width: in a narrow one the titles wrap and the headers are short, and where not even that fits each row becomes lines such as `TITLE: Sign in`. In a pipe, in a file, or with `NO_COLOR` set, what the commands that read print is plain markdown, to paste in an issue or a pull request:

```markdown
## Iteration 1: First release

0 of 3 done, 0 of 4 points done

| NUMBER | TYPE | PRIORITY | STATUS  | ESTIMATE | CREATED    | TITLE            | NEEDS |
| ------ | ---- | -------- | ------- | -------- | ---------- | ---------------- | ----- |
| 2      | K    | high     | ready   | 2h       | 2026-12-16 | Sign-in provider |       |
```

A code has the colors of its language when the background of the terminal is known: from `COLORFGBG`, or by asking the terminal, only when there is a code to show; with no answer, it has none. A console of Windows is not asked: its background is taken for dark. `XP_STYLE=dark`, `light` or `none` says it, and nothing is asked.

A link, a path and the lines of a code are never broken by `xp`, so they are copied whole. What a terminal would obey in a text, which may have come from another machine, is shown as a symbol, such as `␛`.

The type is the letter that starts the name of the file: `S` is a story, `K` a spike and `B` a bug.

An item that is not planned yet needs only a title, and with no `--iteration` it goes to the backlog. An iteration takes it when it has what the creation there asks, and only then can it start:

```console
$ xp create story "Sign in with a passkey"
Story 4 created in the backlog. To plan it: xp move --iteration <number> 4
$ xp edit --acceptance-criteria "- A visitor signs in by a passkey." 4
$ xp move --iteration 1 4
Story 4 is now in iteration 1.
$ xp move --iteration backlog 4
Story 4 is now in the backlog.
```

An item that somebody still has to think through is created with `--needs-refinement`, or gets it with `xp edit`. Until it is refined it needs only a title, also in an iteration, and neither starts nor is done. It stays the same item, with its number; one that becomes several is discarded, with their numbers in the reason:

```console
$ xp create story --iteration 1 --needs-refinement "Sign in on a shared machine"
Story 5 created in iteration 1.
$ xp status 5 in_progress
xp status: story 5 still needs refinement, so refine it first, and then take the mark away with xp edit --needs-refinement=false 5, or change_item with "needs_refinement" false
$ xp edit --needs-refinement=false --acceptance-criteria "- The session ends with the window." 5
```

The backlog, the lists and `xp show` write `[Refine]` before its title, and `--output` has it apart, in `needs_refinement`. It may be the next to take: `xp backlog` then says that what comes is the refinement, and not the code.

To plan is to move many at once, as in `xp move --iteration 2 3 4`, in one commit. When one of them cannot move, none does, and `xp` says which and why; one that is already there stays.

`xp` gives the numbers, one sequence for stories, spikes and bugs. The priorities are `insane`, `high`, `normal`, `low` and `lowest`. The order is computed from what is in progress, the priority and what each item depends on, with what is `insane` before everything else, whatever its iteration, and then the open bugs. The other priorities order only the items inside one iteration. What is in the backlog is never the next to take, and what is `insane` is never there.

## Where the records are

In `~/.local/share/xp/<organization>/`, one ordinary git repository for each organization, that `xp setup` or the first write creates, apart from the repository of your code. The organization is the one that `origin` names, as `acme` of `https://example.com/acme/sample.git`, or the one that you say, and nothing of one goes to the records of another. They may be private while your code is public.

```text
projects/website/
  project.md            the settings of the project
  stories/S001.md
  spikes/K002/README.md the report of a spike, whose code may stay beside it
  bugs/B004.md
  iterations/01.md      an iteration
```

The fields are on top of each file, then the title, and the prose below. The iteration of an item is a field of it, and an item of the backlog has none:

```markdown
---
status: pending
iteration: 1
depends_on: [1]
points: 1
created_at: 2026-12-16T17:54:11.486Z
updated_at: 2026-12-16T17:54:11.486Z
---
# Sign out

## Acceptance criteria

- [ ] A visitor signs out.
```

The dates are in UTC there, and `xp` shows them in the local time of the machine.

Each write of `xp` is a commit, so `git log` there tells what changed and when. The type and the number come from the path.

### The code of a spike

It goes beside the report, and `xp` commits it with its next write. To keep the code of the next spikes in the repository of your code, in a folder of each one such as `spikes/K002/`, run `xp edit settings --storage repository --path spikes/ spikes`, and give its branch and its commit when you conclude the spike:

```sh
xp status --findings "It does." --decisions none --result "The mail goes out." --code spike/sign-in@1a2b3c4 2 done
```

`xp show 2` says where the code is, and prints a command that opens it, whatever branch is checked out:

````markdown
- **Code:** spikes/K002 in the commit 1a2b3c4 of the branch spike/sign-in

To open it:

```
d=$(mktemp -d) && git worktree add --detach "$d" 1a2b3c4 && cd "$d"/spikes/K002
```
````

On Windows the command is for PowerShell, the one of Windows and PowerShell 7:

```powershell
$d = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid()); git worktree add --detach $d 1a2b3c4; if ($?) { cd (Join-Path $d spikes/K002) }
```

`xp` does not check the commit. When it came from another machine, run `git fetch` first. The folder is the one of the setting and of the number as they are now: when the code was committed in another, as before the spike took another number, give it too, as in `--code spike/sign-in@1a2b3c4:spikes/K001`. A done spike does not change any more.

What git ignores beside the report, by a `.gitignore` there or above or by your own rules for all repositories, is never committed: it stays on this machine, goes along when the spike moves or takes another number, also by a sync, and is not in what `xp edit iteration` opens. When git would not ignore it in the new place, `xp` stops and names the file: put the rule in the `.gitignore` of the spike, or, when it is already there, move the file out of the spike, and try again.

Code beside the report with a `.git` of its own, as `git init` and `cargo new` leave, is not committed: `xp` points to it until you remove that `.git`.

#### Secrets and generated files

`xp` writes a `.gitignore` at the root of the records of each organization, `~/.local/share/xp/acme/.gitignore`, in a commit of its own. It leaves out `.env` and its variants (not `.env.example`, `.env.sample` and `.env.template`), private keys and certificates, files of credentials, the state and the variables of Terraform, kubeconfigs, and the dependencies and caches that the common languages keep in folders such as `node_modules/`. Binaries and outputs depend on the language, so they go in a `.gitignore` in the folder of the spike.

The file is yours to change: `xp` never writes over it, and commits it as you left it before anything else, at its next write or `xp sync`. An empty one turns it off; a deleted one comes back as `xp` wrote it. To keep one file that it leaves out, write `!server.key` in the `.gitignore` of the spike; that does not work for a file inside a folder that is left out whole, such as `.cache/`.

A `.gitignore` goes by names, so it does not see a password inside a file of code. Nor does it take out a secret that git already has: `git rm --cached` takes the file out of the next commits only, and the history, here and on the remote, still has it. Change that password or key where it is used.

#### Hooks

Besides the skill, `xp setup` completes the repository of the records, or creates it: the `.gitignore` above, `.pre-commit-config.yaml` and `.markdownlint.yaml`. The first write that creates the repository reminds you of it. Run again, it changes nothing, and it never writes over a file that is there; one that you deleted it writes again. When git ignores one of the last two, it stays only on this machine.

Then it asks about the hooks of [pre-commit](https://pre-commit.com/#install), which refuse a secret, a private key, a large file, a name that Windows cannot have and, while a merge is concluded, the marks of a conflict, and correct the markdown, in the commits that you make there by hand and in those of `xp`. They are installed on each machine, only with your yes: about 600 MB are downloaded, and each commit takes about a second longer. The answer is kept in `[hooks]` of `~/.config/xp/config.toml`, and `xp setup` asks again after a no, or when git does not run them any more. With a `core.hooksPath` of your own, it says where that is set and does not install the hook of git; when you had said yes before, it still downloads the hooks, and `xp` goes on checking what it writes. With `color.ui` or `color.diff` set to `always`, the hooks find no secret in your own commits, and it says so. With no terminal, `xp setup --only hooks --accept-hooks` or `--decline-hooks` answers. On a second machine the files arrive by the remote, and `xp setup` has only the programs and the hooks to ask about.

Your yes is for the files at the root of the records as you saw them, the two above and any other that git tracks there, all but the `.gitignore` and an `xp-model` that holds the model of the records (see [Two machines](#two-machines)): a hook in `.pre-commit-config.yaml` is a command that runs on your machine, `.markdownlint-cli2.cjs` is a program, and `.gitleaks.toml`, `.gitleaksignore` or `.gitattributes` may hide a secret. When one is new, changed or gone, by a sync or by hand, `xp` runs no hook and refuses to write until you run `xp setup --only hooks`, which shows what changed in each file and asks again; `git commit` by hand runs the hooks all the same. Reading goes on, and `xp sync` brings what is new and keeps here what you changed by hand. `--accept-hooks` accepts only what `xp setup` already showed. A file that git does not track, as a `.DS_Store` or a `.env`, came from no other machine: `xp` does not ask about it, and the hooks that it runs do not see it.

With them, what `xp` writes is checked before it is written. A write that they refuse changes nothing, and says the file, the line and the rule, never the secret:

```text
/home/ana/.local/share/xp/acme/projects/website/spikes/K004/probe.py:3: this line has a secret (gitleaks, rule github-pat); take it out; ...
```

When the line has no secret, write `gitleaks:allow` in it, as in `<!-- gitleaks:allow -->` in a text. A secret in what you changed by hand stops every write of `xp` in that project, and `xp sync`, until it is out of the file; reading goes on. The correction of the markdown goes in the same commit as the write, and in your own file when the change was yours; what the hooks cannot correct refuses nothing. What arrives from another machine is not checked again. A hook that you add to the file refuses the write when it fails, with what it says, even if it says a secret that the others did not find. No hook sees a secret in a binary file, or in the name of a file or of a project. For rules of your own, commit a `.gitleaks.toml` at the root and accept it: in what `xp` writes, one that is not committed, `GITLEAKS_CONFIG` and `GITLEAKS_CONFIG_TOML` do not count. The same names beside the code of a spike are only code.

When the hooks cannot run, because `pre-commit` is gone or another version of one was not downloaded, nothing is written and `xp` says why. When it says that they took too long, try again: the machine may be busy. `xp setup --only hooks` downloads what is missing, and `xp setup --only hooks --decline-hooks` goes on without them.

### Editing by hand

Edit and create these files with any editor. An item changes iteration with its field `iteration`, and goes to the backlog without it. Its title is the first line below the fields, after `# `, with `<br>` where it breaks. `repositories` lists the repositories that it touches, each with its host, such as `[git.example.com/acme/shop]`; `xp` adds the one where the item starts, and you may add others. `xp` reads what it finds. What it cannot read it shows at the end of the backlog, with the file, the line and what to write, and the other records work as usual:

```text
To correct by hand:

• /home/ana/.local/share/xp/acme/projects/website/stories/S007.md:4: the field "points" is "4"; write 1, 2, 3, 5, 8, 13 or 21
```

You do not need to commit. Before its next write, `xp` commits apart what you changed. It commits only records and the files of `xp setup` at the root, and any other file you put there is yours to commit. It never writes over an `xp-model` that you changed and did not commit.

`xp edit 1` opens the whole file in your editor, the fields on top and the text below, and checks it before it writes. What `xp` itself writes, such as the status and the dates, does not change there, and of a done or discarded item only the text outside its sections does. `xp edit text 1` opens the text alone. What is refused opens again with the reason at the top, in lines that `xp` takes out; close it as it is to leave, and your text is kept in `.drafts/`, at the root of the records of the organization. The editor is the one of the table `[editor]` of the configuration (see [Configuration](#configuration)), or else the one of `VISUAL`, or else the one of `EDITOR`. Name one that waits until the file is closed, such as `EDITOR="codium --wait"`; after one that does not, `xp` waits for you to press Enter.

`xp edit project` opens the folder of the project, and `xp edit iteration 1` a folder with the same places and only the files of that iteration, for an editor with a tree of files, such as `EDITOR=hx` or `EDITOR="codium --wait"`. It is a copy, checked whole and written in one commit, under the rules of `xp edit 1`:

- A new markdown file with a title and the section of its criteria is a new story, such as `stories/sign-up.md`: `---`, `---`, `# A visitor signs up`, `## Acceptance criteria` and the criteria. In `bugs/` it is a new bug, which needs `## Evidence`, and a new folder in `spikes/`, with its `README.md`, is a new spike, with its code. It goes to the iteration of its field `iteration`; with none, to the backlog, or, in `xp edit iteration 1`, to that iteration. `xp` writes the status and the dates, and gives the number when the name has none or one that is taken.
- Another number in the field `iteration`, or none, is the item moved.
- When a file is gone or has another name, `xp` asks whether to delete the item or to bring the file back.
- Any other file is left out, with a warning, and stays in the copy.
- When another process changed meanwhile a file that you changed too, or when the spike or the iteration that you added something to was deleted or has another number now, `xp` names the file, writes nothing and keeps your copy.

`xp edit iteration --title "Sign up" 1` changes only the title of an open iteration, in one commit, with no editor.

### What to back up

`~/.local/share/xp/` and `~/.config/xp/`. Of an organization without a remote, that is the only copy of the records. With one, the drafts and the files that you did not commit are still only here.

## Configuration

`~/.config/xp/config.toml` is yours. `xp` writes only the tables `[programs]` and `[hooks]` there, with what you confirm, and only when you confirm it:

```toml
# Where the records are, each organization in the folder of its name. Without it, ~/.local/share/xp.
folder = "~/records"
# The organization of a command that nothing else tells, as one outside a repository of code.
default-organization = "acme"

# Where the records of each organization are sent. Without it, they stay on this machine.
[organizations.acme]
remote = "git@example.com:acme/records.git"

[organizations.beta]
remote = "git@example.com:beta/records.git"

# The programs that xp calls, as you confirmed them.
[programs]
git = "/usr/bin/git"
ps = "/usr/bin/ps"
# Found later, and not wanted: xp does not ask about them again.
declined = ["/opt/other/bin/git"]

# The editor that xp opens, before VISUAL and EDITOR: the program, by its name in the PATH or by its whole path,
# and the arguments that go before the file.
[editor]
command = "code"
args = ["--wait"]

# Whether you accepted the hooks of the records of each organization on this machine.
[hooks]
"~/records/acme" = true
```

Changing `folder` moves nothing: move the old folder yourself.

`xp` starts the editor itself, with no shell, on Linux, macOS and Windows, with the path of the file after the arguments. Without `[editor]` it takes `VISUAL`, or else `EDITOR`, as git does: its whole value when that is a program, such as `C:\Program Files\Notepad++\notepad++.exe`, and otherwise its words, split at the spaces outside quotes, so that `EDITOR="code --wait"` is `code` with `--wait`, and `EDITOR="'/opt/My Editor/ed' -w"` is the program in quotes with `-w`. Nothing else in it is read as a shell would read it: a `$HOME`, a `~`, a `|` or a `;` stays as it is written, and the message says so when no such program is found; name that editor by its whole path in `[editor]`. On Windows an editor that is a `.cmd` or a `.bat`, as `code` is, can be started only through `cmd.exe`: `xp` writes the line, with the path of the file in the variable `XP_EDITED_FILE`, and refuses an argument that the line cannot carry, one with a `%`, a `"` or a line break, or that ends in `\`, saying which. A `sh` among the `[programs]`, which an older `xp` confirmed to open the editor, is read and no longer used, and `xp` leaves it as it is when it writes that table.

When the `PATH` finds another `git`, `xp` goes on with the one you confirmed, and the next command that writes asks which to use. When yours is gone, it waits for you to confirm another. A script confirms with no question, for one program or more:

```sh
xp edit settings --program git=/usr/bin/git --program ps=/usr/bin/ps
```

The settings of a project are among the records. `xp show settings` shows where its project document, its decisions, its contracts and the code of its spikes live, in which language the records are written, whether the assistant may have several writers at once, each in a git worktree (`used`) or not (`none`), whether who reads the code can open the records too (`private` until you say `public`), when a text for others, such as a commit or a pull request, cites an item (`when_public`, `always` or `never`), the headings of the sections, the programs in use, and the editor that `xp` would open, with where you named it and, when it cannot be started, why; `xp edit settings` changes them, except the editor, which you name as [Configuration](#configuration) says. `xp list documents` lists the project document, the decisions and the contract that are in those places, and `xp show document` prints one, by its name, or a decision by its number; they are read from the checkout where you are. The server reads them from the one where it started, and says its folder and branch. Neither writes them: you and the assistant do.

### Two machines

Every machine that shares the records runs the same version of `xp`: an older one does not keep the rules of a newer one.

1. Create an empty private repository, with no README, where your `git` can push without a question, by an SSH key or a credential helper.

2. On each machine, write its address in `~/.config/xp/config.toml`:

   ```toml
   [organizations.acme]
   remote = "git@example.com:acme/records.git"
   ```

   It gets every project of that organization, those to come included, and nothing of another: each organization has a remote of its own.

3. On the machine that has the records, run `xp sync` in a repository of that organization, or `xp sync -o acme` anywhere. They go to the remote.

4. On the other, clone the repository of your code and run `xp backlog` in it, or `xp setup -o acme` anywhere, which clones the records into `~/.local/share/xp/acme/`. They arrive, and the project is there: do not create it again.

All machines keep the records on the branch that the remote names as its default, or on its only branch when its `HEAD` names none that has commits. A remote with no branch takes the branch of the machine that sends first, which is `main` where `xp` created the records. A machine that meets the remote for the first time, and has its records on a branch of another name, renames its branch to the one of the remote, with what it has, and joins it with what is there: `xp` creates no second branch on the remote. When that machine already has another branch of that name, with other commits, `xp` changes nothing and says to rename it. When the remote has several branches, its `HEAD` names none of them and none has the name of the branch of the machine, `xp` changes nothing either, and names them: give the name of the one that holds the records to the branch of the machine, with `git branch --move`, and run `xp sync`. A machine stays on a branch that it already shares with the remote; to keep the records of a machine on a branch apart, send it once yourself with `git push`.

An `xp` up to 0.12.0 sent the branch of the machine by its own name, and so may have created a second branch on the remote, with the records of that machine alone. That machine stays on it. In the folder of its records, rename its branch to the one of the remote, run `xp sync`, which joins the two, and then delete the second branch:

```sh
git branch --move main master
xp sync
git push origin --delete main
```

From then on, each write is sent after it is made, and a reading brings what is new when the last look at the remote was over a minute ago; `xp sync` does it at once. With no network the work goes on, and the commits wait:

```text
xp: 1 commit waits here to go to the remote: ...
```

- **Both machines had records.** They are joined, also when each had them on a branch of another name. Of two records with one number, the one that is already on the remote keeps it, and `xp` tells the new number of the other:

  ```text
  xp: your story 4 is now 5, because another host created 4 (project website; there: commit ac33da3; here: commit 8a21aa4)
  ```

- **Both changed the same field or section.** Nothing is chosen for you. `xp sync` opens a merge, prints the files and exits with 1. Correct them, with the usual marks of git, and run `xp sync` again, and not `git add -A`: `xp sync` concludes the merge and takes what git ignores to the new place of its spike, while `git add -A` may commit it.

- **An item is in progress on the other machine.** The backlog shows where, and a second start is refused: agree with who has it, or run `xp status --take-over <number> in_progress`.

- **A project was created before the records of the same repository under another host arrived**, as with no network, from a clone by an SSH alias. `xp` names both once, for you to say whether they are one repository, and how to go on.

- **The history of the remote was rewritten.** `xp` neither joins nor sends, and prints the choices.

**Keep one version of `xp` on all machines.** Version 0.2.0 takes the field `code` of a spike for a mistake and says to remove it; removing it there removes it on every machine. Version 0.5.0 does not see the bugs, says nothing of them, and gives their numbers again to new items; it also takes `blocked` for a mistake, as the field `code` above. So update `xp` on every machine before the first bug or the first block is written on any of them. When an old one gave a number again, `xp check` names the two files; give the newer one a number that no item has by renaming its file, as `S004.md` to `S007.md`, and change the `depends_on` that meant it.

**The records say the version of their model**, apart from the releases of `xp` and from how they are numbered, in `xp-model` at the root of those of each organization, `~/.local/share/xp/acme/xp-model`, with the release that raised them to it:

```text
6
xp 0.9.0
```

New records have no such file, and the first write that comes after, or the commit of what you changed by hand, writes it in its own commit, and takes an `xp-model` that you wrote. Installing `xp` writes nothing. An `xp` changes only the records of the model that it writes: of a later one it reads all and says which `xp` to install, so update `xp` on every machine; of an earlier one it reads and writes nothing, and every command says to pass them first ([Records of before](#records-of-before)). `xp --version` and the server say up to which model they write:

```text
xp 0.9.0 (commit 1a2b3c4, built 2026-12-20T10:00:00Z), which writes the records up to model 6
```

An `xp` older than the records only reads them, and says so once; every write, by the command line and by the server, is refused, and so is the join of what waits on that machine with them, which waits for the newer `xp`:

```text
xp status: the records in /home/ana/.local/share/xp/acme are of model 7, and this xp writes only up to model 6, so it reads them and changes nothing; to change them, install xp 0.10.0 or a later release
```

Versions 0.4.0 to 0.8.0 do not read the file, and read and write the records as before. Where you accepted the hooks, they take a new or raised `xp-model` for a file at the root that you did not accept, and write nothing until you run `xp setup` and accept it again.

**The name of the machine goes to the remote** with each item that is started. `XP_HOST` gives another name.

**Codex forwards almost no variable to a server.** With `XDG_CONFIG_HOME` set, the command line and the server in Codex would read different files, and so write in different places. `XP_HOST`, `XP_ORGANIZATION`, `XP_PROJECT`, and `SSH_AUTH_SOCK` for a key held by an agent, do not arrive either. Name them in `~/.codex/config.toml`:

```toml
[mcp_servers.xp]
command = "xp"
args = ["mcp"]
env_vars = ["XDG_CONFIG_HOME", "XP_HOST", "XP_ORGANIZATION", "XP_PROJECT", "SSH_AUTH_SOCK"]
```

### Records of before

Before model 6, all the records were in one repository, at `~/.local/share/xp` itself, with `<organization>/<repository>/<project>/` in it. `xp` has no code that reads them: while that folder has a `.git` or an `xp-model`, every command that opens the records, and every tool of the server, is refused and changes nothing in them. They pass once, on one machine, by two scripts of [this repository](https://github.com/br-arruda/xp-mcp-server/tree/master/scripts), which run with [nushell](https://www.nushell.sh). `scripts/passage.nu` takes records of model 5 and writes them in a new folder, with one folder for each organization; `scripts/check-passage.nu` compares the two, file by file, names each file that lost anything, and counts the items of each project by status. With these steps the history is kept, here for the organization `acme`:

1. On every machine, still with the `xp` of before, run `xp sync` until nothing waits. What stays on a machine after this does not pass. Then update `xp`.

2. On one machine, make the new records and compare them. Go on only when the second script ends with no difference:

   ```sh
   nu scripts/passage.nu ~/.local/share/xp ~/records-of-model-6
   nu scripts/check-passage.nu ~/.local/share/xp ~/records-of-model-6
   ```

3. Move the old folder away, which is the way back, and put the new one in its place. The history comes from a clone of the remote with no files, and all that passed is one commit over it. Commit only when the script ends with no difference:

   ```sh
   mv ~/.local/share/xp ~/records-of-before
   mkdir ~/.local/share/xp
   mv ~/records-of-model-6/acme ~/.local/share/xp/acme
   git clone --no-checkout git@example.com:acme/records.git ~/history
   mv ~/history/.git ~/.local/share/xp/acme/.git
   git -C ~/.local/share/xp/acme add --all
   nu scripts/check-passage.nu staged ~/records-of-before ~/.local/share/xp/acme
   git -C ~/.local/share/xp/acme commit --message "The records pass to model 6"
   ```

   The script names each file that git ignored before and would now send, which may be a secret. The `.gitignore` at the root goes along, but a rule with the path of before, one in the folder of an iteration, and one in `.git/info/exclude` are over the files of a spike no more. Put the rule in the `.gitignore` of the spike, run `git -C ~/.local/share/xp/acme rm -r --cached --quiet .`, and go on again from `add --all`. It also names what git had and a rule now leaves out, which `git add --force` takes.

4. Correct `~/.config/xp/config.toml`: the `remote` at its top becomes the one of the organization.

   ```toml
   default-organization = "acme"

   [organizations.acme]
   remote = "git@example.com:acme/records.git"
   ```

5. Send them, and answer about the hooks again, because the folder is another: `xp sync -o acme` and `xp setup --only hooks -o acme`.

6. Run `xp use <project>` again in each folder that had a default.

7. On every other machine, move the old folder away **before** its `config.toml` names the organization, as in step 4. Then `xp setup -o acme` brings the records, and `xp use` sets each default again.

The old remote has the history of every organization that was in it, so only one of them may keep it. Each of the others takes an empty remote and a repository of its own: `git init` in its folder in the place of the clone, with the rest as above.

Records of a model before 5, or with no `xp-model`, are refused by `xp` in the same way, and by `passage.nu` until the file says 5. Each model up to 5 only added to the one before, so after step 1 write 5 in the file of every folder of records that has no `xp-model` or has a lower number in it: `echo 5 > ~/.local/share/xp/xp-model`, and the same in `~/other-records` below.

A `config.toml` of before may also have tables such as `[projects."acme/site/website"]`, each with a `folder` and a `remote` of its own. Run step 1 in the checkout of each such project too. In step 2, pass each of these folders by the same two scripts, to a new folder of its own.

This model has one remote for each organization, so such a project goes to the remote of its organization, and whoever reads that remote reads it, also later in the history. See first who they are, and do not move the project if they should not see it.

In step 3, before `add --all`, move its projects to the ones of their organization, where no other project may have the same label, each with the rules of the root of its old folder. Before the commit, run the last check for that folder too:

```sh
nu scripts/passage.nu ~/other-records ~/others-of-model-6
nu scripts/check-passage.nu ~/other-records ~/others-of-model-6
mv ~/others-of-model-6/acme/projects/website ~/.local/share/xp/acme/projects/
cat ~/others-of-model-6/acme/.gitignore >> ~/.local/share/xp/acme/projects/website/.gitignore
git -C ~/.local/share/xp/acme add --all
nu scripts/check-passage.nu staged ~/other-records ~/.local/share/xp/acme
```

The other files at the root of such a folder, as `.pre-commit-config.yaml` and `.markdownlint.yaml`, are its settings, and do not go with the project: an organization has one set of them, the one of its main folder, which the project now follows. The last check does not compare them. Before the commit, see what differs with `diff -r --brief ~/others-of-model-6/acme ~/.local/share/xp/acme`, where only files at the root matter, and bring by hand to the files of the organization each rule of the old ones that the project still needs, without writing over what the other projects use.

In step 4, take these tables out of `config.toml`, on every machine: `xp` refuses to read the file while one is there. The history of such a project stays in its old remote.

## Commands

A command puts the verb first and the type of record after it: `xp <verb> [type] [flags] <number>`. For a story, a spike or a bug the type may be left out.

```sh
xp backlog
xp backlog --sort priority
xp backlog --sort status,iteration,priority
xp backlog --type spike
xp check
xp search sign mail
xp search --status all --tag cli mail
xp list projects
xp use website
xp use
xp use --clear
xp backlog -p website
xp backlog -A
xp list iterations --status closed
xp list items
xp list stories --iteration 1 --status done
xp list items --only decisions,result --iteration 1
xp list items --status done --output csv
xp list items --sort iteration,priority
xp list spikes --only findings --closed-since 2026-12-01 --closed-until 2026-12-17
xp list criteria
xp list criteria --client
xp list criteria --iteration 1 3
xp show 1
xp show iteration 1
xp show --output json 1
xp list documents
xp show document contract
xp show document 6
xp edit 1
xp edit --title "Sign in by mail" --priority high 1
xp edit --depends-on 1,2 3
xp edit --blocked "The mail server is not ready" 3
xp list items --status blocked
xp edit --blocked "" 3
xp edit iteration 1
xp edit iteration --title "Sign up and sign in" 1
xp edit project
xp edit text 1
printf '## Notes\n\nThe mail server is the one of the company.\n' > notes.md
xp edit text --append --from notes.md 1
xp edit text iteration --from notes.md 1
xp edit settings --storage local --path docs/ contracts
xp edit settings --mode fixed --language English language
xp edit settings --mode none worktrees
xp edit settings --mode public visibility
xp edit settings --mode never citations
xp create iteration "Sign out"
xp move --iteration 2 3
xp create story "Sign in with a passkey"
xp list items --iteration backlog
xp move --iteration backlog 3
xp edit --needs-refinement 3
xp status --by "ana" 1 in_progress
xp edit --decisions "- No password, because the mail is enough." 1
xp edit --met 1,3 1
xp edit --not-met 3 1
xp list criteria --client
xp edit --met 2,3 --validated-on 2026-12-17 1
xp status --result "A visitor signs in." 1 done
xp show --only decisions,result 1
xp status --findings "It does." --decisions none --result "The mail goes out." --code spike/sign-in@1a2b3c4 2 done
xp create bug --iteration 1 --evidence "The link of the mail answers 404; it should open the page." "The link does not open"
xp list bugs
xp status 4 in_progress
xp edit --findings "- Not the mail: its link is right." 4
xp status --reason "Nobody can make it happen again" 4 discarded
xp status --reason "Not wanted" 3 discarded
xp close iteration --reason "The bug could not be made to happen again" 1
xp show iteration --only notes 1
xp close iteration --reason "Signing out was not wanted" 2
xp delete 1
xp list items --deleted
xp show --deleted 1
xp recover 1 done
xp setup
xp create story  # at a terminal, it asks for each field
```

At a terminal, `xp create story`, `xp create spike` and `xp create bug` with nothing after them ask for each field: first what is needed, then what can be left as it is. With `--interactive` they ask also when something was given, which comes filled in: `xp create story --interactive --iteration 1 "Sign in"`. In a text of several lines Enter is one more line, Tab goes on, and Ctrl+E opens your editor. In the tags, which suggest the ones that the project already has, in alphabetical order, and in the items that it depends on, typing searches and Enter chooses, or takes back what was chosen; a tag that there is not yet is offered as a new one. The item is shown before it is created, to create it, change something or give up. Ctrl+C, Ctrl+D and Esc give up too, after a question when you wrote something: nothing is written, and the exit status is 130. Where there is no terminal nothing is asked. The questions do not work with a screen reader: there, create the item with the flags, and go on in your editor with `xp edit`.

`xp backlog` has a table for each open iteration, in the order in which the items are to be done, and after them the items in no iteration, by priority: the first 20, with how many there are. `xp list items --iteration backlog` has them all. With `--sort` it is one table of all of them, with the iteration in a column, sorted by the columns that you name, in the order given: `--sort priority` has first what is `insane`, whatever its iteration. JSON and YAML stay by iteration and state, and are sorted inside each. The lists of items take `--sort` with the same columns, in every `--output`.

`xp search` lists the items that have all the words given, in the title, the tags, the origin, the code, the reason of a block or of a discard or the text, also as a part of another word and whatever the case and the accents, with the first line where one was found. It looks in what is open, unless `--status` gives another status or `all`, and is narrowed by `--type` and `--tag`; the flags come before the words. With `--status all`, `done` or `discarded` the newest iteration comes first, and otherwise the order is the one of the lists.

`xp show` prints all the text of the file, and `--only` the sections that you name, by their headings. In a list, `--only` prints those sections of each item in place of the table, the first that was done first: the decisions and the results of an iteration, to review its pull request, or the findings of the spikes. The lists are narrowed by `--iteration`, `--status` and the days, both included, of `--created-since`, `--created-until`, `--closed-since` and `--closed-until`, where closed is done or discarded. `--from -` reads the standard input. What `--append` adds to an item starts with a heading of its own, such as `## Notes`. One empty line goes before what is added, except when a list or a table goes on. `--acceptance-criteria` and `--uncertainties` may be given more than once, and each is an item of a list; any other flag is given only once, except `--tag` and `--program`. In `xp edit`, `""` takes away what `--points`, `--priority`, `--depends-on`, `--tags`, `--origin` or `--blocked` gave, as in `xp edit --points "" 1`. `-p <label>`, or `--project <label>`, names the project, of any repository of the organization, and `-o <name>`, or `--organization <name>`, the organization. `--output json` or `yaml` prints the record for a script. `xp --help` lists the commands, and `xp <verb> [type] --help` the flags of one.

`xp show iteration`, `xp list iterations` and `xp backlog` say the points of each iteration: `points`, the sum of those of its stories, `points_done`, of those that are done, and `items_without_estimate`, the stories with no points, which are in no sum. Spikes and bugs, which have no points, and a discarded story are left out.

The records of an organization are apart from the ones of any other. The organization of a command is, in this order: the one of `-o`, or `--organization`; the one of the variable `XP_ORGANIZATION`; the one of the default of the folder; the one that `origin` names; the `default-organization` of `config.toml`; the only one whose records this machine has. With none of these the command is refused, and says them. So a command works also outside a repository of code, as in `xp backlog -o acme -p website`; there `xp use` sets no default, and `xp create project` creates none, for both need a git repository, with or without a remote. In one with no `origin`, `xp create project` takes the organization that the rest of this order gives. `xp create project -o beta web` in a checkout of another organization is refused too, because no command there would find the project again. The server follows the same order, with `organization` in the call first; a call that gives another organization changes nothing for the ones that give none, which stay in the one of the session.

A repository may have several projects. The one of a command is, in this order: the one of `-p`, or `--project`; the one of the variable `XP_PROJECT`; the default of the folder; the only one that has the repository. With none of these the command is refused, and lists them. A project has the repository that its `project.md` names, which is the one of its documents, and the ones that its items name, open, done or discarded, and not the deleted ones; when an item starts, `xp` adds to it the repository where the work starts, unless that one has no `origin`, and so no name. A project created in a repository with no `origin` has none in its `project.md`: its documents are the ones of the checkout whose default it is, also after that checkout gets an `origin`, or in a clone on another machine, once you run `xp use website` there. `xp use website` sets the default of the folder where you are, which is the whole checkout, or the git worktree, and `xp create project` sets it to the project that it creates; it keeps the organization too, so `xp use -o beta support` has the commands of that folder in another one than its `origin` names, and a command that names another organization passes over it. `xp use` alone says which project it is and why, and `xp use --clear` takes the default away. The default of a clone is of its folder and of its repository, by the organization and the name in `origin`: another clone of the same repository in the same place has it too, and one of another repository does not, nor does the same clone once its `origin` is added or names another repository. The default of a worktree is of that worktree alone, told by the second in which git made it: another created later in the same place does not have it. Nor does a worktree where a clone was, or a clone where a worktree was. In each of these `xp` refuses, and says what to run, until you choose again or take the default away. The defaults stay on this machine, in `~/.local/state/xp/defaults/`, one file for each folder, so two worktrees do not change each other's, and nothing is written in your code. Two assistants in the same folder are told apart by the variable. When the variable or the default names a project that is not there, `xp` says what to run, and takes no other. In a repository with more than one project, or when the project is of another repository, the text answer of a write starts with the one where it wrote, as in `In project website:`. On a machine with the records of more than one organization it always does, and names the organization too, as in `In project website of the organization acme:`. The server follows the same order, with the project of the call first, and names the project in each answer of a write, in `project`, or in `label` when `create_project` made it; only the one of `sync_records` names none. Once the server finds the project of a call that names none, the session keeps that project, also when the call is then refused for another reason, or when you set another default or create another project. Until then, each refusal for lack of a project makes it look at the default again, as does a project that it creates.

`-A` shows every project of the organization, whatever their repositories, whatever the default: `xp backlog` in one table, and `xp search` and the lists of iterations, items, stories, spikes, bugs, criteria and documents as they are, with the project in the first column, or beside each item in the criteria. `xp list projects` needs no flag, for it has them all. JSON and YAML have in `projects` what each project answers alone. It goes neither with the number of an iteration nor with `--only`, and a command that writes refuses it.

`--output csv` or `tsv` prints a table for a program: `xp backlog`, one table with the iteration of each item in a column, empty for one in the backlog, the lists of projects, iterations and items, without `--only`, and `xp search`, which adds `line`. The first line has the names of the columns, the ones of the JSON, which are the same also when they are empty; in the backlog `state` is `in_progress`, `ready`, `blocked`, `waiting`, `pending` for one in the backlog that waits for nothing, or `unknown_status` when the status cannot be read. The table of the backlog leaves out `next`, the validations that wait for you and the iterations with no open item, which `--output json` has. The text is UTF-8, each line ends in a line feed, and a cell with the separator, a quote or an end of line is between double quotes, also in TSV. `needs` has its numbers with a space between them, and `needs_refinement` is `true` or empty. What is to correct in the records goes to the error output. **A text goes as it is, also one that starts with `=`, `+`, `-` or `@`, which a spreadsheet may run as a formula:** take care before you open there the records that other people write.

Each acceptance criterion is an item of a list with a box, `- [ ]` or `- [x]`, and a story is done only with all of them met. A bug may have none. Tick them in your editor, or with `--met` and `--not-met`, which take their places from 1; one written with no box gets it. Start with `(client)` one that only you can validate, as in `- (client) The mail arrives`: an assistant cannot mark it without the day on which you did, `--validated-on`. One that will not be met is taken out, with the reason in the decisions. `xp list criteria` prints the criteria not met of the open stories and bugs, with how many of each are met, by iteration and in each first those that hold back the most open items, with how many wait for each; `--client` only the ones that wait for you, which `xp backlog` counts in a line of its own. It takes `--iteration`, `--status` and the number of one item.

A bug in an iteration has its `--evidence`: what was seen (the message, the log or the command, with the secrets taken out), where, and what was expected. While it is open there, it comes before all that is not `insane`, and its start says what it interrupts. Its findings, which `xp edit --findings` writes on the way, say what was ruled out and how, and, under `### Root cause`, what made it happen, apart from the symptom; without that it is not done. When the cause is outside the project there is no commit, and the result says so.

An item that waits for something outside the records, such as a person, another machine or a service, is blocked with `xp edit --blocked <reason>`, or with `blocked: <reason>` among its fields in the editor; what waits for another item has `--depends-on`. It keeps its status, pending or in progress, and `xp` adds since when. The backlog and the lists show it as `blocked`, with the reason below the table, and it is not started until `xp edit --blocked ""` takes the block away. It is still open, so its iteration does not close and what depends on it waits. Its end takes the block away too.

`xp status --agent writer --worktree feature-a --branch feat/a 1 in_progress` says also which agent has the item, and where, when several work at the same time. The three are optional and shown with the machine while the item is in progress; nothing fills them in or lets them expire, and who takes the item over replaces them. The worktree is a name or a path relative to the main checkout: an absolute path is refused, because the records go to other machines.

`--tags cli,docs` gives an item the words to find it by, written in lower case and each once, and `--tag`, given more than once or with commas, narrows the backlog and the lists to the items that have all of them.

An item is done only with its `--result`, what came out, and its `--decisions`, each with its reason, or `none` when there were none. `xp edit` writes both before that, and what is in the file is not asked again. In them, a link to a file or a commit of your repository, or of the one of the records, has to carry the full commit, and a commit of your repository is named by its link. When your project already gives the name `Result`, `Decisions`, `Evidence` or `Root cause` to another section, such as the findings, `xp` says what to write under `sections` in `project.md`.

The files can be edited in any editor. When what is in them cannot be right, such as an open story in a closed iteration, the lists put a `!` beside its number and say below what to correct, in which file. `xp check` lists all of it, closed iterations included, and exits with 1 when there is something. It also says, as `xp show iteration` does, what to think about in the priorities and the dependencies of what is open, such as an item of low priority that one of high priority depends on, a circle, or what may leave an iteration. Those are only proposals: they change nothing, and alone exit with 0. There are none until every file can be read whole.

`xp check decisions <file>...` checks the form of the decisions of the code, its ADRs: the lines at the top and the sections of each file, against the table `| Line | When |` of the one that says how decisions are recorded, as [ADR-013](docs/decisions/ADR-013-recording-decisions.md) does here. It says the line and what to correct, and exits with 1. It writes nothing, and needs no records. The skill tells how to run it before each commit, and how to write the table.

Deleting and recovering are only for a person at the terminal: the server offers neither, and answers only that the number is of a deleted item. `xp delete` removes no file, and `xp recover` brings the item back with the status it had.

## Releases

A release is cut by GitHub Actions, with no manual step, at every push to `master` that changes more than documents and finds a `feat` or a `fix` commit since the last release, once the checks and the Sonar analysis of that push pass. The version follows the commits ([svu](https://github.com/caarlos0/svu)): a `fix` raises the patch and a `feat` the minor. While the project is at 0.x, a breaking change also raises only the minor. A push that raises no version releases nothing.

The version and the notes read the commits by two rules. `svu` also raises the version for a breaking mark on any type (`refactor!:`) and for `feat:` or `fix:` anywhere in a subject, while the lists of the notes have only the subjects that start with `feat` or `fix`. Such a commit alone cuts a release whose lists hold only the pull requests it brings.

Two jobs make a release. `build`, which cannot write to the repository, computes the version and builds the files from the commit that was checked, with GoReleaser and svu at the version and the checksum that [`mise.lock`](mise.lock) names. `release`, the only job that can write, runs no code of the repository: it compares the digest of what `build` handed over, signs the attestation of each file and creates the release with the `gh` of the runner. The runs of the pushes to `master` go one at a time, each in its turn.

The release brings its tag, so a release that fails leaves no tag: the next push to `master` that changes more than documents computes its version from the same tag, the same version or a higher one, and its release contains the commits of the one that failed. When a release fails, run the job `release` again. It publishes what it was handed that has no release yet, and passes over a release of the commit that its run built. When the release of that version is of another commit, published by the run of another push, the job fails and says so: run all the jobs of that run again, and they compute what is left to release.

A tag left with no release is published first by the next run, before its own release, built from the commit of the tag, which a run of a later push did not test. A tag that can never be built, such as one whose own commit has a broken `.goreleaser.yaml`, stops every later run: delete it on GitHub. A job stopped while the files are sent may also leave a draft on GitHub, which only who can write to the repository sees: delete it by hand.

Each release ([GoReleaser](https://goreleaser.com), configured in [`.goreleaser.yaml`](.goreleaser.yaml)) holds one archive of `xp` for Linux, one for macOS and a zip of `xp.exe` for Windows, each on amd64 and arm64, the file of their checksums and the one of their attestation. Its notes start with what each pull request says that changes for who uses `xp`, and with the vulnerabilities of `xp` that the release corrects, when there are any. Below, they list the `feat` and `fix` commits since the release before, under Features and Fixes, the latest first, and below them the pull requests the release brings. `xp --version` answers the version, the commit and the date of the build, and up to which model of the records it writes.

**What goes away is gone at once.** A command, a flag or a tool of the server that goes away is removed with no release in between and no warning, and is then refused like any word that `xp` does not know ([ADR-020](docs/decisions/ADR-020-what-goes-away.md)). A field of the records changes only with a new model of the records ([Two machines](#two-machines)), which loses nothing that a person wrote.

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) says how to report a bug, ask for a change and propose one, and [SECURITY.md](SECURITY.md) how to report a vulnerability.

## Checking the code

With git, Go and [mise](https://mise.jdx.dev) installed:

```sh
mise run check
```

It runs `go vet`, the linter and the tests. The linter also fails on a file that is not formatted, without rewriting it. Its version is pinned in `mise.toml`, and mise installs it on the first run. `mise.lock` keeps the address and the checksum of each tool of `mise.toml`, and what mise installs in GitHub Actions is only what it names: a version changed in `mise.toml` goes with `mise lock golangci-lint goreleaser nu svu`. The jobs of GitHub Actions that do not use mise install nushell by `setup-nu`, at the version of `NUSHELL` in `.github/workflows/ci.yml`: change it together with `nu` in `mise.toml`, for a test fails when they differ.

The scripts of the project are [nushell](https://www.nushell.sh): every task of `mise.toml` runs in it (`shell = "nu -c"`), the same on Linux, macOS and Windows, which has no `sh`, and mise installs `nu` with the other tools, at the version of `mise.toml`. So a task, and any script that the project gains, is written in the syntax of nushell and not of `sh`: no `&&`, no `$HOME`, and its own `mkdir`, which takes no `-p`. Each line of a task that is a list is a nushell of its own, so what shares a variable is one script. nushell reads `...` in a bare word as `../..`, except in a word that starts with `./`: `go vet ./...` stays as it is, and `'-coverpkg=./...'` goes in quotes. The steps of the workflows are nushell too, except the ones of the job that publishes the release, which can write in the repository and installs no tool, and the lines that only end a job.

`mise run fuzz` gives the readers of text, for three minutes, inputs that Go makes, and prints one that breaks them. GitHub Actions does it in a pull request, when a code owner asks for the full CI ([design](docs/design/checks.md#the-inputs-that-go-makes)).

`mise run build` builds the binary into `bin/`, as `xp`, or `xp.exe` on Windows; git ignores the folder.

To try the code of the clone beside the installed `xp`:

```sh
mise run install-dev
```

It builds `xp-dev`, which mise puts in the `PATH` only inside the clone, and gives it a home of its own, with its records, in `bin/dev/`. Whoever calls it, `xp-dev` uses that home and never yours, so it writes neither in your records nor in your configuration. The skill `xp-dev` and its agents go in the `.claude/`, the `.agents/` and the `.codex/` of the clone, and the server `xp-dev` in its `.mcp.json` and its `.codex/config.toml`, beside the servers that you have there, so only a session opened in the clone has them: Claude Code asks you once to approve the server, and Codex reads its `.codex/` only when you trust the repository. git ignores all of it. Run it again after a change of the code; the records of trial stay. `mise run remove-dev` takes everything away, those records too. Each worktree has its own place of trial ([design](docs/design/checks.md#the-place-of-trial)).

```sh
mise run release-check
```

It validates the GoReleaser configuration and builds the release of the six platforms into `dist/`, which git ignores, without publishing anything. GitHub Actions runs it on every pull request and every push to `master` that changes more than documents, so a broken release configuration, or a library with no licence, shows before the merge.

Commit messages follow [Conventional Commits](https://www.conventionalcommits.org), with the types listed in the Convention section of [`docs/contract.md`](docs/contract.md). With [pre-commit](https://pre-commit.com) installed, install the hooks once in each clone so that git refuses a message that breaks the rule:

```sh
pre-commit install
```

The same hooks refuse a commit that adds a conflict mark or a secret, or that leaves the Go code failing formatting, `go vet` or the linter, or an ADR out of the form of [ADR-013](docs/decisions/ADR-013-recording-decisions.md).

One of them, [rumdl](https://rumdl.dev), joins the lines of each paragraph in the markdown of the commit, and refuses what breaks the rules of [`.markdownlint.yaml`](.markdownlint.yaml), which an editor with markdownlint reads too, and a few things more that the editor does not show. When it corrected a file, add it and commit again.

GitHub Actions runs the same `mise run check` on every pull request and on every push to `master` that changes more than documents ([`.github/workflows/ci.yml`](.github/workflows/ci.yml)), and hands the coverage the tests wrote to [SonarQube Cloud](https://sonarqube.us/dashboard?id=br-arruda_xp-mcp-server), which runs no test itself. On `master`, and on a pull request once a code owner asks by the comment `run full CI`, the tests also run on Windows and on macOS, there on arm64 alone, in parts that run side by side; on Windows `mise run lint` runs too, and on arm64 one part runs only the tests that ask something of the system, chosen by the words of their names. One job for each of the two systems, `Windows` and `macOS`, fails when a part failed or when the tests that were skipped there are not the ones that Linux skipped, and the coverage of both goes to the same analysis; before that, a pull request is analysed with the coverage of Linux alone. When the two systems run on a pull request, the job `fuzz` runs too, and the pull request is not held when it fails; it does not run on `master`. The tests at a terminal get a pseudo-terminal from the system, on Linux, macOS and Windows, and need no program for it. A failing check, a failing job on Windows or on macOS, a failing `fuzz` or a failing Quality Gate fails the run, and only the last two come with an analysis: when the check or the tests of a system fail, the job of the analysis fails without one. GitHub gives a pull request from a fork no identity to sign in with, so its analysis cannot run; its check does.

A change of documents alone, in the markdown and the pictures of `docs/` or in the markdown at the root or under `.github/`, runs none of this, on a pull request or on `master`: only rumdl, `xp check decisions` and, on a pull request, Gitleaks run, and they give the answers that `master` requires ([design](docs/design/checks.md#a-change-of-documents-alone)).

The job `check` also fails when rumdl refuses a markdown file. On a pull request it fails too when a dependency that it brings has a known vulnerability, or a licence that GitHub knows and that is not in the list of the workflow, and when [Gitleaks](https://github.com/gitleaks/gitleaks) finds a secret in one of its commits, also one that a later commit took out.

## License

xp is under the GNU General Public License, version 3 only (`GPL-3.0-only`): see [LICENSE](LICENSE). The releases up to 0.16.1 keep the version 2, with which they went out.

The licences and the notices of the libraries inside `xp`, and of Go, are in the folder `licences` of each archive of a release, from the first one after 0.19.0, beside the binary: one folder for each library, named by its path and its version, such as `licences/go.yaml.in/yaml/v4@v4.0.0`. For an `xp` that mise installed, `mise which xp` says where the binary is.
