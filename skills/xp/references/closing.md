# Discarding an item, and the end of an iteration

## An item that will not be done

Set it to `discarded`, with `reason`: why it will not be done, in one or two sentences. The
server records the date. It is never marked as done. If another item inherits its question,
say so in the text of both ([records.md](records.md)): what will not be done, and why, keeps
the idea from coming back by distraction or being rediscovered from scratch.

An item whose content is wrong is not discarded: correct it with `change_item`.

## An iteration with nothing left open

Only when **no** item is still pending or in progress: all are done or discarded. Each blocked one
needs the answer of the client first ([review.md](review.md), "The end of the iteration"). An
iteration with code delivers its report first ([review.md](review.md)). The iteration
`Exploration` ([records.md](records.md)) is never closed: it receives the next spike.

1. Set the last item to `done` or `discarded`.
2. Call `read_iteration` and check that it has no open item, and that what is done and what is
   discarded is what you expect.
3. Write the closing in the text of the iteration (`change_text` with `type: iteration`;
   [records.md](records.md)):
   - **Finished** when every item is done; **ended** when at least one was discarded, with
     "Ended on <date>, by the owner's decision", the reason and what still stands.
   - **What was learned, whole:** what almost went wrong, and what is of no single item, whose
     decisions and result are not repeated. Summarizing it throws away what the git log does not have.
   - The commit that integrated the iteration, once there is one.
4. Call `close_iteration` with the number of the iteration. When an item was discarded, the
   server asks for `reason`: what was not delivered and why, in a sentence or two, or which
   item replaced the discarded one. The answer says whether the iteration finished or ended.
   From then on `read_backlog` no longer lists it, nothing is created in it or moved to it,
   and it is never reopened.
5. Tell the user that the iteration is finished or ended.

## Unit

The iteration is the unit. Do not close a part of it (a wave, a theme) while another part is
pending.

## After the end

Nothing closed is reopened. A story that appears after the end goes into a new iteration
whose title says that it extends the earlier one.
