# Project contract

> Active rules every agent must follow.

## Business
- **Never guess the project: with more than one project open and no label given, refuse and list
  the open ones.**
  _Source: ADR-007-projects-inside-a-repository_
- **Only the pilot project is modified by the migration; the other projects used as reference are
  read-only.**
  _Source: owner's decision 2026-12-13_

- **Every tool that changes a story or a spike requires the version the caller read, and with a
  stale one changes nothing and answers the current item; a command that edits, reorders or
  changes the status follows the same rule, reading the version itself. Deleting and recovering
  take no version.**
  _Source: owner's decision 2026-12-14; ADR-004-sqlite-per-project-with-json-document_

## Infra
- **Never create a version tag by hand: the release job creates it on `master` from the commits
  since the last one, and publishes the release.**
  _Source: owner's decision 2026-12-15; ADR-010-checks-releases-and-installation_

## Integrations
- **The server never opens a network connection; the projection in issues is published by the
  skill, with the body the server hands over.**
  _Source: ADR-002-storage-configuration, ADR-003-single-local-program-in-go_

## Architecture
- **Structure lives in the database and prose lives in files: the server never interprets the
  content of a text file and never stores long text or code in the database.**
  _Source: ADR-001-record-split_
- **The server never reads or writes files of the repository; for a destination inside the
  repository it returns a path relative to the repository root.**
  _Source: ADR-006-finding-the-repository_
- **Open every write connection to a database with WAL, a busy timeout and immediate
  transactions.**
  _Source: ADR-007-projects-inside-a-repository_

## Convention
- **Write everything in this repository in English: code, names, messages, tool descriptions,
  comments, documentation, records and commit messages.**
  _Source: owner's decision 2026-12-13; ADR-005-record-language-setting_
- **Do not write a comment that explains what the code does or how it does it; comment only the
  reason, and only when it cannot be easily derived from the code.**
  _Source: owner's decision 2026-12-13_
- **Write every commit message and every pull request title as a Conventional Commit,
  `<type>[(scope)]: <description>`, with one of the types `build`, `chore`, `ci`, `docs`, `feat`,
  `fix`, `perf`, `refactor`, `revert`, `style`, `test` or `spike`. The scope is optional, and the
  description states the intent of the change. A merge commit keeps the message git or GitHub
  gives it, and a `fixup!`, `squash!` or `amend!` commit is squashed before the push.**
  _Source: owner's decision 2026-12-14: merges are made without squash, so every commit of a
  branch lands on `master` as it is_

## Quality
- **A change reaches `master` only through a pull request whose check passed in GitHub Actions:
  `mise run check` and the Quality Gate of SonarQube Cloud.**
  _Source: owner's decision 2026-12-15; ADR-010-checks-releases-and-installation_

## Security
- **Never cite the name, a link or a path of a private project in anything that goes to git or
  GitHub (files, tests, sample data, commit messages, PRs); use neutral terms and numbers only.**
  _Source: owner's decision 2026-12-13; this repository is public_
- **Never write a token, or the address of the owner's own Sonar server, in a versioned file; they
  come from `SONAR_TOKEN` and `SONAR_HOST_URL`, in the environment or in the local `.env`.**
  _Source: owner's decision 2026-12-14: the repository is public and the server is his own_

- **In a workflow, pin every action by the full commit of a released version, give each job only
  the permission it needs, and hand a secret to the one step that uses it. Never run the code of
  a pull request with secrets or with permission to write.**
  _Source: ADR-010-checks-releases-and-installation: the workflows sign in to Sonar and write
  releases, in a public repository_

- **`xp install skill` replaces only a real folder that holds its own mark; anything else at the
  destination or at the link is refused, and nothing is written.**
  _Source: owner's decision 2026-12-15: it must never conflict with a skill the person already
  has; ADR-010-checks-releases-and-installation_

- **No tool of the MCP server deletes or recovers a record, nor answers the content of a deleted
  one; only the command line does.**
  _Source: owner's decision 2026-12-14: an assistant must not be able to take a record out of
  sight; ADR-004-sqlite-per-project-with-json-document_

## Revoked
