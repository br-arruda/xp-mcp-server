# ADR-021 — Machines with different versions of xp

**Date:** 2026-12-20

**Status:** Accepted — extends ADR-011, where it was written until 2026-12-23. Not all that is here is built ([what is](#consequences)). Last revised on 2026-12-30 ([revisions](#revisions)).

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

**The first write that uses something new raises it,** in the same commit, and says which release of xp did it. Until then nobody notices that the machines differ. The exception is a model that changes how every record is written, as the one of the places of the files (ADR-004). Any write would use it, so the first one would stop the other machines on the day of the update. That one is raised by a commit of its own, after a yes of the user.

**An older xp only reads.** When the records are of a later model than it knows, it refuses every write, and says which release to install. It still receives what the others wrote, and shows what it can find in it: when the new model changes where the records are, it finds little or nothing, and its warning is what tells why (ADR-004). Refusing all is more than needed at times, and is the only answer that does not depend on what it does not know.

## Consequences

- On 2026-12-30 the model is built. The exception, a model raised by a commit of its own after a yes, is not, nor is the repository of each organization: both come with model 6 (ADR-004). Until then the rule of the [contract](../contract.md) holds with no exception, and the model is raised only in the commit of the write that first uses what came with it.
- One use of something new, on one machine, stops the writes of every machine that is behind, until they are updated.
- What an older machine wrote before it saw the new model is kept there, and goes to the remote that the machines share only after the update.
- With a model that changes how every record is written, a machine that was updated writes nothing until its user says yes, and after it the other machines write nothing until they are updated.
- Each change of what a record holds needs its own number, and a way to tell whether a record uses it.
- The versions before 0.9.0, the first that knows the model, do not see it, and go on writing.

## Revisions

- **2026-12-23:** a decision of its own, taken out of ADR-011.
- **2026-12-29:** a model that changes how every record is written waits for a yes of the user; what an older xp shows after it.
- **2026-12-30:** each organization has its own records, and so its own model.
