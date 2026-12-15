# Spike: another AI assistant as the reviewer of the pair

Time box: 2 hours, on 2026-12-14; about 40 minutes were used. Nothing here is code to promote:
`request.md` and `verdict.schema.json` are the whole experiment (the request of run 1 ended by
asking for a report of at most 20 lines instead of the shape).

## Question

After the writer returns, can the navigator call the command-line program of another assistant,
without interaction, to review a range of commits and bring back a verdict it can check? What
does it take to configure, how long does it take, and can the call be kept read-only?

## Answer

Yes. Codex reviewed a range of this repository twice, without interaction, in about four and a
half minutes each time, kept the working tree untouched in both, and answered once as text and
once in a JSON shape given to it. What it needs from a configuration is small: the command, the
model, the effort, the sandbox mode and a time limit.

The open problem is not the call. It is the verdict: both runs failed a delivery whose only
real defect was one stale sentence in the skill, and the two runs agreed on only part of their
findings. A verdict from this reviewer cannot be taken as it comes.

## What was proven

Versions: Codex 0.171.0, model `gpt-6.2-sol`, Linux. The range was `ce60046..daaba2c` of the
branch of Iteration 3: six commits the pair's own reviewer had not seen. The request was the
one the navigator writes for its reviewer: what the range claims, the rules and commands of the
repository, what to check, and the form of the report.

| | Run 1 | Run 2 |
|---|---|---|
| Command | `codex exec -m gpt-6.2-sol -c model_reasoning_effort='"medium"' -s read-only --ephemeral --json -o <file> - < request.md` | `codex exec -m gpt-6.2-sol -c model_reasoning_effort='"low"' --approve-for-me --ephemeral --json --output-schema verdict.schema.json -o <file> - < request.md` |
| Where it ran | the working tree | a separate `git worktree` of the same commit |
| Time | 274 s | 277 s |
| Tokens, as the call reported | 1.46 M in (1.39 M cached), 8.8 k out | 1.89 M in (1.81 M cached), 5.8 k out |
| Shell commands it ran | 23 | 23 |
| Working tree afterwards | clean | clean |
| Verdict | FAILED, 5 findings | FAILED, 5 findings, 4 marked as preventing delivery |

1. **The non-interactive command is `codex exec`.** The request goes in on standard input, the
   last message comes out in the file given to `-o`, and `--json` prints the events, which carry
   the commands it ran and the token usage. `--search`, `--no-daemon` and `--no-alt-screen`
   belong to the interactive program and are not accepted by `codex exec`.
2. **Read-only holds, and does not stop it from running the tests.** With `-s read-only` the
   first `go test` failed on a read-only file system; Codex then exported `HEAD` with
   `git archive` into a folder under `/dev/shm`, pointed `HOME` and the Go caches there, and ran
   `go test`, `mise run check` and `mise run build` on that copy. It left those folders behind.
3. **`--approve-for-me` did not make it edit.** Asked to edit nothing, it edited nothing in the
   separate worktree either, and again worked on a snapshot outside it.
4. **A JSON shape works.** `--output-schema` took a schema with `verdict`, `defects` (each with
   `file`, `line`, `met_in_a_real_run`, `prevents_delivery` and the claim or rule it breaks,
   quoted), `notes`, `ran` and `not_evaluated`, and the answer parsed. Asking each defect to
   quote what it breaks made every finding checkable against the request in one read.
5. **Low and medium effort cost the same here.** Time and tokens were about equal; almost all
   input was cached.
6. **It loads what the user has installed for it.** Run 1 opened by reading a review skill
   installed in the user's Codex, without being asked.

## What the findings were worth

Checked one by one by the navigator, against the request and the code:

| Finding | Runs | Navigator's reading |
|---|---|---|
| A sentence of the skill still told to break a story at 8 points | both | Real. Fixed. |
| Points given as text are refused without listing the scale | both | Real and small: the request said "a refusal that lists the scale". Fixed. |
| A test wrote its fixture through a connection without the busy timeout the contract asks of the product, and its update also reached the iteration of the same label | both | True; test only. The update was narrowed. |
| `--points 1.00000000000000001` is rounded to 1 and accepted | run 1 | Not applicable: nobody estimates so. |
| The description of `close_iteration` does not mention deleted items | run 1 | A wish, not a claim of the range. |
| "A closed iteration receives no story or spike" is false, since a done item can be recovered into one | run 2 | True to the letter; a note. |

So one finding in six was a defect of the delivery, two more were small and true, and three
were the reviewer reading a sentence more strictly than its author, or asking for more than the
range claimed. With the plain-text report every finding weighed the same; with the JSON shape
it still marked four of five as preventing delivery.

## What was not checked

- The cost in money: the call reports tokens, and the session used a subscription login.
- Any assistant other than Codex, and any model other than `gpt-6.2-sol`.
- A range with a serious defect in it, to see whether this reviewer finds what the pair's
  reviewer finds.
- Whether a sharper request (for instance, the acceptance criteria as a numbered list the
  reviewer must answer one by one) lowers the false rejections. That is the subject of the
  refinement that follows this spike.
- A run cut by a time limit, and a run without network.

## What it suggests for the settings

A reviewer entry needs: the command line as a list of arguments, the model, the effort, the
sandbox mode, a time limit, and whether the answer is text or a JSON shape. The request itself
stays with the skill. The navigator still has to check each finding before it counts, and a
second rejection should go to the person, with the reviewer's reasoning, instead of to another
round of corrections.
