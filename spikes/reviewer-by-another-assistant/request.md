You are the reviewer of a pair. Review the range `ce60046..HEAD` of this repository (6 commits on the branch `feat/editing-with-reconciliation`). You only read, compare and run the project's commands; edit nothing, commit nothing, push nothing.

What the range claims to deliver:
- `b29bc6d`: texts completed after an earlier review (the description of the tool `close_iteration`, the skill, the README, ADR-004).
- `061eba9`, `21085bf`, `682f702`: the points of a story are one of 1, 2, 3, 5, 8, 13 or 21, refused otherwise at the creation and at the edit, through the MCP tools and the command line, with a refusal that lists the scale; a story holding other points from before the rule is still read, listed and started, and edited only with points of the scale; the skill (`skills/xp/`) recommends breaking a story at 13.
- `ad7a83f`: the command-line tests call the command inside the test process (`runXP`), so that the coverage profile counts the commands; only what needs a real process stays on the built binary (`runBuiltXP`).
- `daaba2c`: the project flag and the label argument named once (`projectFlag`, `labelArgument`).

Rules: `docs/contract.md` (every active rule). Decisions: `docs/decisions/`. Commands: `mise run check` (vet, lint, tests); `mise run build` writes `bin/xp`; `go test ./... -count=1`. For anything you drive by hand use a temporary `HOME`; never touch `~/.local/share/xp/`. Do not read `.env`. Do not run `mise run sonar`.

Check: each change does what it says and has a test that would fail without it; nothing next to it broke; the documentation and the skill say nothing false about the code at `HEAD`; the contract is followed (English, comments only for reasons, Conventional Commits in the 6 messages, nothing private, no leftovers).

Judge only what the range claims and what the rules of the repository require. Do not fail the delivery for something neither asks for: write such a thing as a note.

Answer in the shape asked: a defect names the claim of the range or the rule of the repository it breaks, quoted; something that breaks neither is a note, not a defect; the verdict is FAILED only when a defect prevents delivery.
