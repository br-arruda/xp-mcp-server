# ADR-011 — The exchange of the records between hosts

**Date:** 2026-12-16

**Status:** Accepted — extends ADR-002, ADR-004 and ADR-008. Last revised on 2026-12-23 ([revisions](#revisions)).

## Context

The records of the work are files in a repository of git on each machine (ADR-004), and the same backlog is used on more than one, by a person and by assistants, sometimes with no network. Git carries the commits from one to the other. Alone, it leaves open what matters here. Two machines give the same number to two records, start the same item, or change the same file in ways that lines cannot join. And an assistant that waits for a network that is not there stops working.

The question is: **how does what two machines wrote apart become one backlog?**

## Alternatives considered

**There is no apart: each write waits for the remote.** The numbers would be reserved there, and nobody would start what another has. Rejected: with no network the work would stop.

**Git joins.** It is ready, and the person knows it. Rejected: it joins lines, and does not know what they mean. It takes files that are alike for the same one, joins two fields of different meaning because their lines are apart, and stops at the date of the last change, which is always different.

**The last change wins.** There is never a conflict to solve. Rejected: it loses the other change in silence, and trusts that the clocks of the machines agree.

**xp joins, by what each thing is.** It costs a join of our own, to write and to maintain. **Chosen,** because only xp knows what a record is, and so what can be joined alone and what needs a person.

## Decision

Each machine works alone and is joined later. A write is made here, and then goes to the remote when it can. Of the changes to an item, only its start asks the remote first, so that two machines seldom start the same one. Neither fails because of the network, and the answer says what still waits to be sent. A reading brings what is new, now and then. No lock of the records is held meanwhile, and the network has a limit of time. There is no process in the background (ADR-003): the exchange is done inside the commands.

**What only one side changed is taken.** Items are paired by their type and number, and each field and each section is joined by itself, a section by its lines. What makes sense only together goes together, as the status and its dates, so that no item says what nobody wrote.

**What both changed differently, in a field or in the same lines of a section, is for a person to solve.** Nothing arrives and nothing is sent until they ask for it. `xp sync` then opens an ordinary merge of git, with the usual marks in the files. xp settles by itself only what has an answer that needs no person: the tags, which keep what either side added; the dates that it writes; and where the work on an item stands, for which a conclusion is worth more than a start, and a start more than none.

**Between equals, what was already sent has the right of way.** Of two records with the same number, the one on the remote keeps it and the other takes the next. Of two starts of the same item, the one on the remote stays. An item that another machine has in progress is not started here, unless the person says to take it over. In all of these the person is told. Random names would need no renumbering, but nobody says them aloud.

**Nothing is forced on the remote.** When its history was rewritten, xp neither joins nor sends, and says what the person can choose. The machines share the default branch of the remote, whatever each one had called its own, because two names would be two backlogs that never meet. When xp cannot tell which branch of the remote holds the records, it refuses and names them, and does not choose.

**It goes by the git of the person,** with their configuration and credentials. A credential in an address is taken out of all that xp shows. Nobody is there to answer a question, so everything that could ask one is told not to: on Windows an ssh that asked would wait at a console that nobody sees.

## Consequences

- Two machines with no network may work on the same item, and know it only when they meet.
- While a conflict waits, this machine still reads and writes, but receives and sends nothing. Once `xp sync` has opened the merge, it writes nothing until the merge is concluded.
- A number written in prose, in a commit or in the code does not follow a record whose number changed.
- The name of the machine goes to the remote at each start of an item. `XP_HOST` gives another.
- The join is tested with machines that write at random and are interrupted, for it is where a mistake loses the work of somebody.
- A remote that changes its default branch later is not followed.

## Revisions

- **2026-12-20:** the limit of time counts only the wait for the remote.
- **2026-12-22 and 2026-12-23:** an ssh asks nothing on Windows; the machines share the default branch of the remote. Before 0.13.0 each sent its own, so a remote may have a second one, whose records have to be joined before it is deleted ([how](../../README.md#two-machines)).
- **2026-12-23:** the text is led by the question that it answers; machines with different versions of xp went to ADR-021.
