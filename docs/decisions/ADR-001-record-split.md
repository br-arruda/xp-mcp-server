# ADR-001 — Split between the repository of the code and the repository of the records

**Date:** 2026-12-13

**Status:** Accepted. Not all that is here is built ([what is](#consequences)). Last revised on 2026-12-30 ([revisions](#revisions)).

## Context

A person and an AI assistant that work by Extreme Programming (XP) write down a lot: the stories, the spikes and the bugs, the decisions, the rules that every agent follows, the vision and the architecture. The method, first designed as a couple of skills, kept all of it in markdown files inside the repository of the code. With an AI assistant writing, that grew out of measure: the backlog changed in two out of every three commits, the history of the closed iterations passed 1 MB in one of the projects measured, and the structure, written as tables of text, decayed, with the column of the status in more than a dozen different shapes. On the other hand, the code cites decisions by their identifier, so whoever changes the code needs some of these texts at hand.

The question is: **what of the work is kept in the repository of the code, and what outside it?**

## Alternatives considered

**Everything beside the code.** It is how the method worked in early versions of the XP skill. One clone has all (XP documents and code), and one history tells all. Rejected: the volume and the noise fall on the history of the code, and on every person who clones it. Exporting the history of an iteration to the repository of the code only when it closes keeps the volume there too.

**Everything outside the code, in a database of xp.** The texts would be written in a web editor of its own. The repository of the code would be left clean. Rejected: it means building an editor, the code of a spike does not fit in a database, and the user of the skill probably wants to go on using their own editor, or to let the AI edit the files for them, and to use a versioning tool such as git to control the changes and roll them back.

**Each thing with who needs it.** What someone with only the clone needs in order to change the code without breaking a decision stays with the code. The progress of the work stays out of it, along with the documents that the XP process writes, such as the stories and the spikes. **Chosen,** because it is the only one that serves both readers: who changes the code, and who conducts the work.

## Decision

The line is drawn by one test: would someone with only the clone, and nothing else, break something for not having this text?

**What passes the test stays beside the code,** in markdown files: the decisions, the contract with the rules, the conventions of the interface, and one document of the project, with the vision and the architecture. They are ordinary files, which the user and the AI assistant write directly, and xp does not (ADR-006).

**All the rest is in the records,** in a repository of their own (ADR-004): the iterations, the stories, the spikes and the bugs, each with what was written about it on the way, from the acceptance criteria to the result. The report of a spike and its code stay together there, since both are of the experiment and not of the product. It is so in every project, whatever repositories of code it has (ADR-002).

## Consequences

- On 2026-12-30 the split is built. That the code of a spike is always in the records is decided and not built: until it is, a project may still say that the code of its spikes is beside its own code, and the record then keeps the branch and the commit where it is.
- The history of the code tells only of the code. Closing an iteration is a change of status, and no text is cut from one file and pasted in another.
- The records may be private while the code is public.
- Who reads the code cannot open the records (unless they have access to the repository of the records), so a decision that was born in a spike or in a story carries its reasons written in it.
- What was learned in an iteration and must last becomes a decision or a rule of the contract, or stays only in the records.
- Nothing prevents an accepted decision from being edited, since it is a file: the history of git is what protects it.

## Revisions

- **2026-12-14:** a spike is an item of an iteration, with a record of its own.
- **2026-12-16:** the records left the database of version 0.1.0, which had the prose in files beside it, for files in a repository of git (ADR-004).
- **2026-12-17:** a bug is an item too.
- **2026-12-23:** the text is led by the question that it answers; what xp reads in a record went to ADR-004.
- **2026-12-30:** the code of a spike is always in the records; before, a project could keep it beside its own code.
