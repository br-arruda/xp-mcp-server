# ADR-003 — Single local program in Go

**Date:** 2026-12-13

**Status:** Accepted. Last revised on 2026-12-23 ([revisions](#revisions)).

## Context

The records of the work (ADR-001) are used by AI assistants, which speak MCP, the protocol by which an assistant calls the tools of a server. The user also wants to look at the backlog, and to change it, without an assistant. Both happen on several machines, with Linux and macOS, and later Windows too, and sometimes with no network. The owner of this project knows Go and Python, and in an earlier project had already chosen Go for the program that runs on every machine.

The question is: **what kind of program serves the assistants and the user, on every machine of theirs?**

## Alternatives considered

**A service that the machines share.** All would see the same at once, with nothing to synchronize. Rejected: somebody has to keep it running, with its certificates and its authentication, and with no network there is no work. ADR-004 tells what was tried.

**A web application.** The records would be read and written in the browser, on any machine. Rejected: it amounts to building an editor for the records, when the user already has one.

**A local program in Python or in TypeScript.** Both have an official library for MCP, and most of the examples are in them. Python would run through `uv`. Rejected: each machine needs an interpreter and the dependencies of the program, which weighs even more on a program that is also a command line. The owner does not use TypeScript.

**A local program in Go, in a single binary.** Nothing has to be installed for it to run, and one build makes the binary of every system. There are fewer servers in Go to learn from, but the official library covers what is used here, typed tools over the standard input and output, as was verified before choosing. **Chosen,** because it is the one that costs least on each machine, which is where the program lives.

## Decision

xp is one binary with two ways in. The assistant starts it as an MCP server, over the standard input and output, and the user calls it at the command line. Both go through the same core, so both see the same records under the same rules.

**It lives as long as what called it.** There is no service, no port, no authentication and no process of xp that stays in the background. Whatever xp has to do is done inside a command, or waits for the next one.

**It uses the machine as the user has it.** The records are files in a git repository (ADR-004). xp keeps them with the `git` that is installed there, and exchanges them with the other machines through a remote, with the same `git`, the configuration and the credentials that already work for the user. xp opens no connection of its own. Which programs it may start is a decision of its own, ADR-014.

**What the user sees at the terminal comes inside the binary.** The forms that ask for the fields of an item, and the style of the text, are libraries compiled into it, chosen over code of our own ([design](../design/command-line.md#what-the-libraries-cost)).

## Consequences

- `git` has to be installed.
- Each machine has its own copy of the program, so there may be machines with different versions over the same records (ADR-021), and an update is made on each.
- The records are on each machine too, and have to be brought together (ADR-011).
- The libraries of the terminal more than double the binary, and make every command take a little longer to start.
- There is no web interface.

## Revisions

- **2026-12-16:** the program runs the `git` of the machine, also for the network, and no longer has the database of version 0.1.0 (ADR-004).
- **2026-12-17:** the libraries of the terminal.
- **2026-12-23:** the text is led by the question that it answers; who chooses the programs that xp starts went to ADR-014, and how the editor is started to `docs/design/`.
