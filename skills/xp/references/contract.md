# Project contract

The active rules every agent and every session must respect. Read it at the start of the work in the project. Its rules take precedence over general practices and are not questioned without explicit context from the user.

A rule is one sentence in the imperative, readable by an agent with no context, with a category and a source, and no story of what happened. It takes one line. A vague rule: ask for specificity. One that duplicates or conflicts with another: point it out before writing. The path is in [records.md](records.md).

## Structure (create it like this when it does not exist)

```markdown
# Project contract

> Active rules every agent must follow.

## Business
## Infra
## Integrations
## Architecture
## Convention
## Quality
## Security
## Revoked
```

## Format of each rule

```markdown
- **<direct rule in the imperative>** _Source: <ADR-NNN / owner's decision YYYY-MM-DD / incident YYYY-MM-DD>_
```

Examples:

```markdown
## Business
- **A cancelled order cannot be reactivated.** _Source: ADR-003-order-life-cycle_

## Infra
- **Never connect directly to the production database; use the read replica.** _Source: incident 2024-03-15_
```

## Revoking

After confirming with the user, move the rule to `## Revoked`, keeping its text, and add `_Revoked on YYYY-MM-DD: <reason>_`. Never delete it.
