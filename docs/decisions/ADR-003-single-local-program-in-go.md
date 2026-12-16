# ADR-003 — Single local program in Go

**Date:** 2026-12-13
**Status:** Accepted — revised in place on 2026-12-16: the program runs the `git` of the machine, also
for the network; no database driver

## Context
The server is used by assistants on several machines of the owner, running Linux and macOS, and
the owner also wants to look at the backlog without the assistant. They have experience with Go and
with Python and, in an earlier project, already chose Go for the program that runs on every
machine, because it is a single binary.

## Decision
- The system is a single local program with no network service and two modes: an MCP server over
  standard input and output, started by the assistant, and a command line over the same records.
- The language is Go, with the official MCP SDK, distributed as a single binary.
- The program runs the `git` of the machine, for the records and for their remote (ADR-011). It opens no
  connection of its own.
- There is no web interface.

## Alternatives considered
- Python with the official SDK, run through `uv` — rejected because it needs an interpreter and
  dependencies on every machine; the program also being a command line weighed heavily.
- TypeScript — rejected for the same installation cost and because the owner does not use it.
- A web interface over a CRUD API — rejected because it amounts to building an editor.
- A service that the hosts share — rejected: see ADR-004.

## Consequences
- With no network service there is no port, no authentication and no long-running process.
- The same core serves the MCP tools and the command line.
- `git` has to be installed. The way to the remote and its credentials are the ones the person already
  has in it.
- The binaries come from cross-compilation, with no cgo.
- There are fewer MCP servers written in Go than in TypeScript or Python, so fewer ready-made
  examples. Verified on 2026-12-13: the official SDK is at version 1.9.1 and covers what this
  project uses, typed tools over standard input and output.
