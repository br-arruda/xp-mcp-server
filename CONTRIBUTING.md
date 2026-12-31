# Contributing

## Report a bug or ask for a change

Open an [issue](https://github.com/br-arruda/xp-mcp-server/issues/new/choose), in English, after a search among the ones that are there, closed ones too. There is a form for what does not work and one for an idea, and each asks for what is needed. The issues are public: take out of the text any secret, and what is private in your records.

A vulnerability is told in private, as [SECURITY.md](SECURITY.md) says, and not in an issue.

## Propose a change

Open a pull request to `master`; its description starts with the questions to answer. What it says under "What changes for who uses xp" is copied to the notes of the release, so write it for a person who decides whether to update, and end it with what they have to do before, or that there is nothing to do. It may have only paragraphs, lists with `- ` and code inside a line; with anything else it is left out of the notes. Outside code inside a line, it may have only letters, digits, spaces and the signs `. , ; : ' " ( ) / % + = * _ ? ! #` and the hyphen, with the long dashes, the curved quotes and the ellipsis: any other sign, such as `& $ @ ~ ^ | \ [ ] { } < > ×` or an emoji, goes in code inside a line. A paragraph or an item starts with a letter, a digit, a parenthesis, a straight double quote or code, in bold or not; an item goes at most one level below another, by two spaces; and an emoji made of several joined ones is not accepted even in code. What it needs to enter:

- **The rules of the project,** in [docs/contract.md](docs/contract.md): among them, everything is written in English, and each commit message, and the title of the pull request, is a [Conventional Commit](https://www.conventionalcommits.org).
- **Tests.** What changes in what `xp` does comes with the tests of Go that prove it, in the same pull request.
- **The checks.** `mise run check` runs the lint and the tests on your machine, and [Checking the code](README.md#checking-the-code) says what to install first. On a pull request GitHub Actions runs them again on Linux, with an analysis by SonarQube that is named `SonarQube, Linux alone`; for who is from outside the project, only after the maintainer approves it. `Windows`, `macOS` and `SonarQube` show as `Expected`, neither passed nor failed, until a code owner asks for them, when the change is ready, by a comment that is only `run full CI`; a later commit needs another one. A change of documents alone, in the markdown and the pictures of `docs/` or in the markdown at the root or under `.github/`, needs no comment: xp is neither built nor tested, and only the form of the markdown and of the decisions is checked, and its commits for secrets. [ADR-017](docs/decisions/ADR-017-what-a-change-passes.md) says all that has to pass.
- **Signed commits.** The [rules of `master`](https://github.com/br-arruda/xp-mcp-server/rules/30644899) take no other.

A pull request from a fork cannot be merged as it is, unless it is of documents alone: GitHub gives it no identity for the analysis by SonarQube, so that check fails. Its commits enter by a pull request from a branch of this repository.
