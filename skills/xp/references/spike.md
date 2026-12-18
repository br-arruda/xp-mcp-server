# Spike

Use it when a technical doubt stands before the implementation: nobody knows whether it can
be done, how, or what it costs. A spike is an item of the iteration, next to the stories, with
its own record in the server.

1. **State the uncertainties** the spike answers, one sentence each. A spike without them is
   exploration without an end.
2. **Fix the time box before starting** ("we explore for 30 minutes"). At its end the user
   decides with what was learned; it is not extended without an explicit decision.
3. **Record it:** `create_spike`, with the uncertainties and the time box, before the work
   starts, in the iteration [records.md](records.md) says. Set it to `in_progress` when it
   starts.
4. **Isolate it:** no spike in production code. Its report stays in its folder among the records
   (`K074/`), and its code where the setting `spikes` says ([records.md](records.md)); what it creates
   to run goes in a disposable place. **Before the first file of code beside the report,** the writer writes in
   that folder a `.gitignore` for the language in use: its binaries, dependencies, caches and outputs. Put no number
   of a spike or of an iteration in its patterns, because the server may renumber both. The records leave out
   the usual names of secrets by themselves, but put no secret in the code or in the report at all: read it
   from the environment.
5. **Delegate the experiments** to the writer subagent (`xp-escritor`), as a story
   ([navigator.md](navigator.md)): the request carries the uncertainties, the time box, the
   limits and the folder of the code. You record the spike and check its report; you do not
   run the experiments in the main conversation.
6. **The code is disposable.** The goal is learning. Never promote spike code to production.
7. **What comes out:** the answer to each uncertainty, what was proven, what was left
   **unchecked** (for lack of access, an account or real data) and what this changes in the
   stories. **First look at what will be sent,** for secrets and for what was generated:
   `git ls-files --cached --others --exclude-standard` in the folder of the code lists it, and
   `git status --ignored --short .` shows with `!!` what was left out, in case the spike needs one of those files.
   Take out what does not belong; a secret that a write already sent has to be changed where it is used: tell the user. Then write the
   report in the text of the spike.
8. **Push the code, then conclude.** Beside the report, the write of step 7 commits and sends it:
   `remote.waiting` in the answer says that it did not go. In the repository of the code, commit it in
   its branch and, when there is a remote, push it with the user's authorization. When it could not be
   pushed, say so to the user and in the findings.
9. **Conclude it:** set it to `done` with `findings`, the answers with the detail they need,
   including what was left unchecked, with the `result`, what came of them, and with `code`, the branch and the commit, when the code is in
   the repository of the code. Add `:<folder>` when the commit has it under an old number or path, and
   check the folder in the answer: a done spike never changes. What was left unchecked becomes an acceptance
   criterion of the story that depends on it. A story that was waiting for the spike is
   created only now, with that criterion. A story that already exists, as when a TDD cycle
   stopped for the spike, goes back to `pending` with the spike in its `depends_on`, and gets
   the criterion with `change_item`.
10. **Then implement from scratch, with TDD.** The learning guides; the code of the
    experiment does not.

The findings go back to whoever asked for the spike (a refinement, the architecture, the
planning game or a TDD cycle that stopped), which resumes the decision or the estimate with
what was learned. Do not go on implementing from the spike. If it produced a decision, record
it ([decisions.md](decisions.md)).
