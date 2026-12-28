# Discarding an item, and the end of an iteration

## An item that will not be done

Set it to `discarded`, with `reason`: why it will not be done, in one or two sentences. If another item inherits its question, say so in the text of both ([records.md](records.md)): what will not be done, and why.

One whose content is wrong is corrected instead, and one still wanted, but not now, goes to `backlog`.

## An iteration with nothing left open

Only when **no** item is still pending or in progress, in the whole iteration and not in a part of it (a wave, a tag). Each blocked one needs the answer of the client first ([review.md](review.md), "The end of the iteration"). An iteration with code delivers its report first ([review.md](review.md)).

1. Call `read_iteration` and check that what is done and what is discarded is what you expect.
2. Write the closing in the text of the iteration (`change_text` with `type: iteration`; [records.md](records.md)):
   - **Finished** when every item is done; **ended** when at least one was discarded, with `Ended on <date>, by the owner's decision`, the reason and what still stands.
   - **What was learned, whole:** what almost went wrong, and what is of no single item, whose decisions and result are not repeated. Summarizing it throws away what the git log does not have.
   - The commit that integrated the iteration, once there is one.
3. Call `close_iteration` with the number of the iteration. When an item was discarded, the server asks for `reason`: what was not delivered and why, in a sentence or two, or which item replaced the discarded one. The answer says whether the iteration finished or ended. Tell the user.
