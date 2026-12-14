# ADR-003 — Single local program in Go

**Date:** 2026-12-13
**Status:** Accepted

## Context
The server is used by assistants on several machines of the owner, running Linux and macOS, and
the owner also wants to look at the backlog without the assistant. He has experience with Go and
with Python and, in an earlier project, already chose Go for the program that runs on every
machine, because it is a single binary.

## Decision
- The system is a single local program with no network service and two modes: an MCP server over
  standard input and output, started by the assistant, and a command line that lists the backlog
  and changes status.
- The language is Go, with the official MCP SDK, distributed as a single binary.
- There is no web interface.

## Alternatives considered
- Python with the official SDK, run through `uv` — rejected because it needs an interpreter and
  dependencies on every machine; the program also being a command line weighed heavily.
- TypeScript — rejected for the same installation cost and because the owner does not use it.
- A web interface over a CRUD API — rejected because it amounts to building an editor.

## Consequences
- With no network service there is no port, no authentication and no long-running process.
- The same core serves the MCP tools and the command line.
- The binaries come from cross-compilation, which calls for a cgo-free database driver (ADR-004).
- There are fewer MCP servers written in Go than in TypeScript or Python, so fewer ready-made
  examples. Verified on 2026-12-13: the official SDK is at version 1.9.1 and covers what this
  project uses, typed tools over standard input and output.
