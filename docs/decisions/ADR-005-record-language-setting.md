# ADR-005 — Record language as a project setting

**Date:** 2026-12-13
**Status:** Accepted — revised in place on 2026-12-15: the server keeps and answers the setting,
and the assistant finds the predominant language.
Revised in place on 2026-12-16: the headings of the sections can be in that language too.
Revised in place on 2026-12-17: the evidence of a bug and the heading of its root cause

## Context
The skills write the records of every project in Portuguese today. This repository is public and
is written in English, and other projects have their own language. The language in which records
are written cannot be fixed by the methodology.

## Decision
- The language of the records is a project setting, kept in its `project.md` and served by the server
  next to the places of the artifacts (ADR-002). The skills ask the server which language to write in.
- The setting has three modes: the predominant language of the repository being worked on, the
  language of the user, or a fixed language named in the setting.
- The default is the predominant language of the repository.
- The program's own text (names, messages, tool descriptions, status values) is English whatever
  the setting says.
- The names of the fields in a file are English. The headings of the sections that xp reads (acceptance
  criteria, evidence, uncertainties, findings, decisions, result), and the one of the root cause inside the findings of a
  bug, are a setting of the project, changed only while no record has the old one.
- For the construction of this project, the language is English.

## Alternatives considered
- Program text in English and records in Portuguese — rejected by the owner: the project
  document, the decisions, the contract and the backlog of this project are in English too.
- A single language fixed by the methodology — rejected because projects differ.

## Consequences
- The setting governs what is written from then on; the server does not translate what already
  exists.
- The server only keeps and answers the setting (`read_settings`, `change_settings`): it never
  detects a language, never checks what is written and never translates.
- The predominant language of a repository is found by the assistant, as the skill says: the
  one the project's instructions or its contract set; without that, the predominant one in the
  READMEs and the documentation, then in the code comments, and English when it is unclear.
- The content the user records (titles, acceptance criteria, texts) is stored as written.
