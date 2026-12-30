# ADR-011 — The exchange of the records between hosts

**Date:** 2026-12-16

**Status:** Accepted — extends ADR-002, ADR-004 and ADR-008. Not all that is here is built ([what is](#consequences)). Last revised on 2026-12-30 ([revisions](#revisions)).

## Context

The records of the work, which xp keeps, are files in a repository of git on each machine (ADR-004), and the same backlog is used on more than one, by a person and by AI assistants, sometimes with no network. Git carries the commits from one to the other. Alone, it leaves open what matters here. Two machines give the same number to two records, start the same item, or change the same file in ways that lines cannot join. And an assistant that waits for a network that is not there stops working.

The question is: **how does what two machines wrote apart become one backlog?**

## Alternatives considered

**There is no apart: each write waits for the remote.** The numbers would be reserved there, and nobody would start what another has. Rejected: with no network the work would stop.

**Git joins.** It is ready, and the user knows it. Rejected: it joins lines, and does not know what they mean. It takes files that are alike for the same one, joins two fields of different meaning because their lines are apart, and stops at the date of the last change, a field that every record has and that is always different.

**The last change wins.** There is never a conflict to solve. Rejected: it loses the other change in silence, and trusts that the clocks of the machines agree.

**xp joins, by what each thing is.** It costs a join of our own, to write and to maintain. **Chosen,** because only xp knows what a record is, and so what can be joined alone and what needs a person.

## Decision

Each machine works alone and is joined later. Each organization is a repository of records of its own, with its remote (ADR-002), and is exchanged by itself. A write is made here, and then goes to the remote when it can. Two changes ask the remote first: the start of an item, so that two machines seldom start the same one, and the creation of a project, so that the same code does not get a second backlog. With no network, or when the remote does not answer in time, every change is made all the same, and the answer says what still waits to be sent; a project created so may turn out to be a second backlog, to be joined by hand. When what is in the way is only another command of xp on this machine, at work with the records or with the remote, the project is not created: that command ends soon, and the person tries again. A reading also brings what is new on the remote, when the last time was more than a minute ago and no other xp is writing in the records. No lock of the records is held while the network is used, which has a limit of time; the join of what arrived takes the lock, as a write does (ADR-008). There is no process in the background (ADR-003): the exchange is done inside the commands.

**What only one side changed is taken.** Items are paired by their type and number, and each field and each section is joined by itself, a section by its lines. What makes sense only together goes together, as the status and its dates, so that no item says what nobody wrote.

**What both changed differently, in a field or in the same lines of a section, is for a person to solve.** Nothing arrives and nothing is sent until they call `xp sync`, which opens an ordinary merge of git, with the usual marks in the files. xp settles by itself only what has an answer that needs no person: the tags, which keep what either side added; the dates that it writes; and where the work on an item stands, for which a conclusion is worth more than a start, and a start more than none.

**An item concluded on one machine and taken to another iteration on the other is a conflict too.** Joined field by field, it would be done in an iteration where nobody did it. So the iteration goes together with the conclusion, and a person chooses. xp could keep the iteration where the item was concluded, and tell it, but would then undo by itself what somebody planned.

**Two projects created apart with the same label, in one organization, are a conflict too.** They would share a folder, `projects/<project>/` (ADR-004), and joined file by file they would become one backlog that nobody made. So the exchange stops, and a person renames one of them. For a project xp gives no new name by itself, as it gives a new number to a record: the label was chosen by a person. It is done with `xp edit project --label <new>` (ADR-007). How xp tells two such projects from one that both machines have is not decided.

**Between equals, what was already sent has the right of way.** Of two records created apart with the same number, the one on the remote keeps it and the other takes the next. What this machine wrote about the one that changed follows it: the dependencies on an item and the links to it, also in other projects (ADR-022), and, of an iteration, the field of its items, which are in the folders of their types, and the links to its file, `iterations/<number>.md` (ADR-004). This is done before anything is compared: first the new numbers, then what follows them in the files of this machine, and only then each field and each section. Compared before, an item of the iteration 7 made here would be taken for one of the iteration 7 made there. Of two starts of the same item, the one on the remote stays, and who works on the other machine is told who has the item, so that they stop: the machine and, when the start said them, the person, the AI agent, the worktree and the branch. An item that another machine has in progress is not started here, unless the user says to take it over. In all of these the user is told. Random identifiers in place of the numbers would need no renumbering, but nobody says them aloud.

**Nothing is forced on the remote.** When its history was rewritten, xp neither joins nor sends, and says what the user can choose. The machines share the default branch of the remote, whatever each one had called its own, because two names would be two backlogs that never meet. When xp cannot tell which branch of the remote holds the records, it refuses and names them, and does not choose.

**It goes by the git of the user,** with their configuration and credentials. A credential in an address is taken out of all that xp shows. Nobody may be there to answer a question, since it is often an AI assistant that calls xp, so git and all that it starts are told to ask none: on Windows an ssh that asked for a password would wait at a console that nobody sees.

## Consequences

- On 2026-12-30 the exchange is built, but for the repository of records of each organization (ADR-002), the conflict of two projects with one label, what depends on the iteration being a field of the item (ADR-004) and the references between projects (ADR-022). Until these are, all the organizations go to one remote, unless the file of the machine gives a project its own, and the iteration is the folder where the item is. An item concluded on one machine and moved to another iteration on the other is joined with no conflict, and is done in the iteration to which it was moved. One that each machine moved to another iteration is already a conflict. When a number changes, the dependencies on the item inside its project follow it, and the items of an iteration go with its folder; no link is corrected.
- Two machines with no network may work on the same item, and know it only when they meet.
- While a conflict waits, this machine still reads and writes, but receives and sends nothing. Once `xp sync` has opened the merge, it writes nothing until the merge is concluded.
- A number written in prose with no link, in a commit or in the code does not follow a record whose number changed.
- Two machines that took the same item to two iterations changed one field differently, so a person chooses.
- The start of an item says on which machine it was, so the name of the machine goes to the remote. Who does not want that gives another name in the variable `XP_HOST`.
- The join is tested with machines that write at random and are interrupted, for it is where a mistake loses the work of somebody.
- A remote that changes its default branch later is not followed: the machines stay on the branch that they already share.

## Revisions

- **2026-12-20:** the limit of time counts only the wait for the remote.
- **2026-12-22 and 2026-12-23:** an ssh asks nothing on Windows; the machines share the default branch of the remote. Before 0.13.0 each sent its own, so a remote may have a second one, whose records have to be joined before it is deleted ([how](../../README.md#two-machines)).
- **2026-12-23:** the text is led by the question that it answers; machines with different versions of xp went to ADR-021.
- **2026-12-25:** a reading leaves the remote for the next command while another xp writes in the records (ADR-008); the creation of a project asks the remote first; the start of an item may also say the agent, the worktree and the branch that have it.
- **2026-12-29:** the field of the iteration and the links follow a number that changes, since an item is no longer in the folder of its iteration, and before anything is compared. An item concluded on one machine and moved on another is for a person to solve, which was left open.
- **2026-12-30:** two projects created apart with the same label, in one organization, stop the exchange as a conflict, and a person renames one, by `xp edit project --label`. Each organization has its own remote, and is exchanged by itself. The links to an iteration follow its number too, since its file is named after it in `iterations/`.
