# ADR-005 — Record language as a project setting

**Date:** 2026-12-13

**Status:** Accepted. Last revised on 2026-12-23 ([revisions](#revisions)).

## Context

An assistant writes most of the records of the work: titles, acceptance criteria, reports, and also the decisions and the contract of the project. The skills that guide it wrote all of that in Portuguese, the language of who made them. This repository is public and in English, and other projects have their own language. A person speaks with the assistant in one language and may publish in another.

The question is: **in what language are the records written?**

## Alternatives considered

**One language, fixed by the method.** Nobody has to choose or to configure anything, and every project reads the same. Rejected: projects differ in their language.

**The language of the program for what is code, and the one of the person for the records.** Each would write in the language in which they think. Rejected by the owner, who wanted the document of this project, its decisions, its contract and its backlog in English too. As a rule for all, it is again one language fixed by the method.

**The one that each project says.** **Chosen,** because only the project knows who reads it.

## Decision

The language of the records is a setting of the project, kept among its records (ADR-002), so every assistant on every machine asks the same source. It is the predominant language of the repository, unless the person names another or says that it is their own.

**xp keeps the answer, and the assistant applies it.** xp detects no language, checks none and translates nothing. Finding the predominant one takes reading the instructions of the project, its documentation and its comments, which is the work of an assistant.

**What xp itself says is in English,** whatever the setting: its messages, its tools, the names of the fields and the values of the status, for they are part of the program. The headings of the sections in a file are of the person who reads it, so they may be in the language of the records.

## Consequences

- The setting governs what is written from then on; what already exists stays as it is.
- The headings can be changed only while no record has the old ones, since xp finds the sections by them.
- Two assistants may read "predominant" in two ways in a repository of mixed languages. Naming the language settles it.
- The records of this project are in English.

## Revisions

- **2026-12-15:** the server keeps and answers the setting, and the assistant finds the predominant language.
- **2026-12-16:** the headings of the sections may be in that language too.
- **2026-12-23:** the text is led by the question that it answers.
