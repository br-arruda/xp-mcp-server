# ADR-021 — Machines with different versions of xp

**Date:** 2026-12-20

**Status:** Accepted — extends ADR-011. Last revised on 2026-12-30 ([revisions](#revisions)).

## Context

The same records are used on several machines (ADR-011), and each has its own copy of xp, updated on its own day (ADR-003). What a record may hold grows with xp: the bugs, the tags and the mark of an item that is blocked did not exist at first. An older xp that meets a field it does not know takes it for a mistake, or, worse, goes on writing by the old rules, and may conclude a story with criteria that nobody met. No machine can tell the others to update.

The question is: **how do machines with different versions of xp work on the same records?**

## Alternatives considered

**The older one refuses only the items that have something it does not know.** It goes on working on the rest. Rejected: it would have to know what it does not know. A new rule may change the meaning of a field that it takes for known.

**The records say the lowest version of xp that may write.** It is one number, which already exists. Rejected: most releases change nothing in the records, and each one would stop the machines that were not updated yet. It would also tie the records to how the releases are numbered.

**The records have a version of their own, raised when the new xp is installed.** Rejected: the first machine to be updated would stop all the others, before anything new had been written.

**The records have a version of their own, raised when something new is first written.** **Chosen,** because machines of different versions go on together for as long as nothing separates them.

## Decision

The records have a model, a number at their root that says what they may hold. It is apart from the versions of xp, and grows only when the records can hold something that they could not before. Each xp knows the last model that it can write. Each organization is a repository of records of its own (ADR-002), so it has its own model, and what raises the one of an organization does not raise the one of another.

**The first write that uses something new raises it,** in the same commit, and says which release of xp did it. Until then nobody notices that the machines differ. The exception is a model that changes how every record is written, such as one that moves their files. xp reads and writes only the form of its model, and has no code that reads the one of before, so no write of xp raises such a model, and records of an earlier one are refused whole, for every read and every write, with what passes them to the model of this xp.

**An older xp only reads.** When the records are of a later model than it knows, it refuses every write, and says which release to install. It still receives what the others wrote, and shows what it can find in it: when the new model changes where the records are, it finds little or nothing, and its warning is what tells why. Refusing all is more than needed at times, and is the only answer that does not depend on what it does not know.

## Consequences

- One use of something new, on one machine, stops the writes of every machine that is behind, until they are updated.
- What an older machine wrote before it saw the new model is kept there, and goes to the remote that the machines share only after the update.
- Each change of what a record holds needs its own number, and a way to tell whether a record uses it.

## Revisions

- **2026-12-23:** a decision of its own, taken out of ADR-011.
- **2026-12-29:** what an older xp shows of the records of a later model.
- **2026-12-30:** each organization has its own records, and so its own model. No write of xp raises a model that changes how every record is written, for xp reads only the form of its own.
- **2026-12-31:** records of an earlier model that changes how every record is written are refused whole.
