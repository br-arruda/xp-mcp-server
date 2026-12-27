# For an assistant that works in this repository

The rules are in [docs/contract.md](docs/contract.md), and the vision and the architecture in [docs/project.md](docs/project.md). Read both before the code.

## The backlog and the place of trial

- The backlog of this project is in the records of xp, kept by the released `xp`: its command line, its server and its skill. Never keep it by `xp-dev`.
- `xp-dev` is the code of this clone, with a home, records, a skill, agents and a server of trial, all inside the clone, in what git ignores. It never reaches the real records, whatever home the session has.
- Make it when you want to see a change working, or when the person asks: `mise run install-dev`, and again after each change of the code. Then `xp-dev create project sample` starts its records. Where the `PATH` does not find it, it is `bin/dev/xp-dev`.
- Some messages of `xp-dev` say to run `xp`: run `xp-dev` in its place. The task has already installed its skill, so `xp-dev setup` is not needed.
- Nothing in it has to be kept: `mise run remove-dev` throws it away, with its records.
- Each worktree has its own: run the task in the one where you work, or `xp-dev` may be the code of another.

## The checks

- While you work: `go test -run '<the tests of the subject>' ./<package>/`.
- Before a commit: `mise run lint`.
- All of them, which takes many minutes: `mise run check`.
