# Architecture — layers, technologies and how they talk

Goal: record the layers, the technologies and how they communicate, so that no story is
planned without considering every part of the system.

## Context

Read the vision to understand the domain. Use the architecture and the decisions that exist,
telling proposals apart from confirmed choices. When revising, show what changes and which
decisions are affected, and ask only what is missing. If a gap in the vision prevents the
technical decision, solve that first; otherwise record the absence and go on.

## Questions (one layer at a time)

1. **Type of system:** full-stack web, an API, mobile with a backend, a command line or a
   script, a library, another. The answer defines the layers.
2. **For each layer that exists:**
   - Frontend: technology; where it runs (browser, server rendering, static).
   - Backend: language, framework.
   - Database: which; an ORM or a query builder.
   - Mobile: native or cross-platform, which.
   - Command line or library: language and runtime; does it depend on an external service?
3. **External integrations:** email, payment, sign-in, storage, queues, third-party APIs. For
   each: the service, the purpose, how it connects.

Assume no technology; "I do not know yet" becomes `To be defined`. Point out
incompatibilities at once.

## Assumptions before deciding

For each relevant choice, separate what was verified (an earlier use by you or the user,
documentation read, a test made) from what is an assumption: "library X supports Y", "the API
holds Z requests", "it runs in environment W". If the choice depends on an unverified
assumption that the documentation does not settle, propose a spike ([spike.md](spike.md))
before recording the decision. A choice made without a spike records the assumption as a risk
in its decision. Fit the size to the system: a command line does not need a five-layer
diagram.

## Diagram

Generate a simple Mermaid diagram of the layers and show it before writing.

## Template

Second part of the project document (path in [records.md](records.md)).

```markdown
# Architecture

## System type

## Layers
### <Layer>
- **Technology:**
- **Runs on:**
- **Responsibility:**
- **Talks to:**

## External integrations
| Service | Purpose | How it connects |
|---------|---------|-----------------|

## Diagram

## Recorded decisions
| Decision | Subject |
|----------|---------|
```

## After writing

Each relevant choice (language, database, main framework, deploy platform) deserves a recorded decision ([decisions.md](decisions.md)). A smaller one goes with its reason in its layer above, or in the design document of the decision that it follows from, without a decision per library. If the next story needs frontend conventions, go to [frontend.md](frontend.md); otherwise go to the planning game or resume the work.
