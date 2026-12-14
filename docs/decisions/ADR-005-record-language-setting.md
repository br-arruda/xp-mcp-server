# ADR-005 — Record language as a project setting

**Date:** 2026-12-13
**Status:** Accepted

## Context
The skills write the records of every project in Portuguese today. This repository is public and
is written in English, and other projects have their own language. The language in which records
are written cannot be fixed by the methodology.

## Decision
- The language of the records is a project setting, kept and served by the server next to the
  storage configuration (ADR-002). The skills ask the server which language to write in.
- The setting has three modes: the predominant language of the repository being worked on, the
  language of the user, or a fixed language named in the setting.
- The default is the predominant language of the repository.
- The program's own text (names, messages, tool descriptions, status values) is English whatever
  the setting says.
- For the construction of this project, the language is English.

## Alternatives considered
- Program text in English and records in Portuguese — rejected by the owner: the project
  document, the decisions, the contract and the backlog of this project are in English too.
- A single language fixed by the methodology — rejected because projects differ.

## Consequences
- The setting governs what is written from then on; the server does not translate what already
  exists.
- How the predominant language of a repository is determined is still open and is refined
  together with the storage configuration.
- The content the user records (titles, acceptance criteria, texts) is stored as written.
