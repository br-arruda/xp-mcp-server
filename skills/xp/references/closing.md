# Discarding an item, and the end of an iteration

## A story or a spike that will not be done

Set it to `discarded`, with `reason`: why it will not be done, in one or two sentences. The
server records the date. It is never marked as done. If another item inherits its question,
say so in the text of both, in the file of the iteration: what will not be done, and why,
keeps the idea from coming back by distraction or being rediscovered from scratch.

## An iteration with nothing left open

Only when **no** item is still pending or in progress: all are done or discarded. An
iteration with code goes through its review first ([review.md](review.md)). The iteration
`discovery` ([records.md](records.md)) is never closed: it receives the next spike.

1. Set the last item to `done` or `discarded`.
2. Call `read_backlog` and check that the iteration shows no open item, and that its count of
   done and discarded items is the one you expect.
3. Write the closing in the file of the iteration ([records.md](records.md)):
   - **Finished** when every item is done; **ended** when at least one was discarded and not
     replaced, with "Ended on <date>, by the owner's decision", the reason and what still
     stands. An item discarded only to be created again with its content corrected, its reason
     naming the label that replaces it, does not end the iteration.
   - **What was learned, whole:** why each decision was that one, what almost went wrong. This
     is what makes the record worth more than the git log. Summarizing it throws away exactly
     that part.
   - The commit that integrated the iteration, once there is one.
4. Tell the user that the iteration is finished or ended. The server cannot close an
   iteration yet, so it stays listed, with no open item.

## Unit

The iteration is the unit. Do not close a part of it (a wave, a theme) while another part is
pending.

## After the end

Nothing closed is reopened. A story that appears after the end goes into a new iteration
whose title says that it extends the earlier one.
