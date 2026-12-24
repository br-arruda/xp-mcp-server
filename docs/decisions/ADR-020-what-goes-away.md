# ADR-020 — What goes away from xp

**Date:** 2026-12-20

**Status:** Accepted — it was in ADR-010 until 2026-12-23. Last revised on 2026-12-23 ([revisions](#revisions)).

## Context

The commands and the flags of xp, and the tools that its server gives to an AI assistant, change as it is used, and some go away: `xp show text` did, and `xp install skill` gave its place to `xp setup`. Who still uses the old one may be a person by habit, a script, or an assistant with a skill of another version. While xp is at 0.x a new version promises nothing about what it keeps. For now, the owner of the project says, xp has no other user than them.

The question is: **what happens to who uses something that goes away?**

## Alternatives considered

**It works for one more release, with a warning.** The warning says what takes its place and which release removes it, so nobody is surprised. It was chosen on 2026-12-20, for fear that an assistant or a script would fail with no word of what to use. It lost three days later: each thing removed stays longer in the code, with its tests and its warning in each format in which xp prints an answer, such as text, JSON or CSV, and `xp install skill`, whose removal was announced for 0.10.0, was still there in 0.13.1. It was a care for users that xp does not have.

**It goes, and the notes of the release tell.** It costs nothing. Rejected as an answer in itself: nobody reads the notes before the command fails.

**It goes at once.** What was removed is refused, and nothing goes on working in its place. **Chosen** by the owner, because it keeps the program small, and because the skill, which is what an assistant follows, comes with the program (ADR-018).

## Decision

A command, a flag or a tool that goes away is removed in the same change that decides it, with no version in between and no warning. The care goes to what cannot be taken back.

**No change loses what a person wrote.** A field of the records does not go away like a flag. It changes with a new model of the records, the number that says what they may hold (ADR-021), and the change takes what the field had to where it now belongs, before the field is gone.

## Consequences

- Who uses an old command learns at the refusal that it is gone, and looks for the new one in the help.
- A script that calls xp may break at any update, and a version fixed by its author is what protects it.
- When others come to use xp, this is the decision to look at again.

## Revisions

- **2026-12-23:** what goes away is removed at once, and no longer works for one more release; a decision of its own, taken out of ADR-010.
