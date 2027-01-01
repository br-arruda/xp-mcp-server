# ADR-010 — Releases

**Date:** 2026-12-15

**Status:** Accepted. Last revised on 2026-12-31 ([revisions](#revisions)).

## Context

At first xp was installed only from a clone, by who had Go. The owner wanted it installed on any machine from a published version, with a list of what changed. The repository is public. The work goes straight to `master` in pull requests, which are joined by a merge commit, so every commit of a branch arrives there as it was written, and every one says in its first words what it is, as `feat` or `fix` (Conventional Commits).

The question is: **when does a new version come out, and who decides it?**

## Alternatives considered

**A pull request of release, kept by a tool.** The tool gathers the changes in a pull request of its own, with a file of changes in the repository, and joining it publishes the version. The owner chooses the moment and reads the list before. Rejected by the owner: it adds a merge to every release.

**A tag pushed by hand.** It is the simplest to build, and the version is what the owner says. Rejected by the owner: it is a manual step.

**Every push to `master` that brings something to who uses xp.** The commits already say whether they bring a feature or a fix, so they say the version too. **Chosen,** because the decision was already taken when the pull request was joined.

## Decision

Joining a pull request is what releases. When its checks pass on `master` (ADR-017), the commits since the last version are read: a `fix` raises the last number, a `feat` the middle one, and a push with neither releases nothing, unless a commit is marked as breaking something. While xp is at 0.x a change that breaks something also raises only the middle one. Nobody creates a tag by hand, since the release brings its own.

**Each version comes with notes, which tell what changed for who uses it.** They start with what each pull request of the version says, in its own description, to who uses xp: what they have to do, first before updating, what works in another way, and why update, in few words. The details stay in the description. Then come the vulnerabilities of xp that the version corrects, when there are any, with the identifiers that the security advisories of the repository on GitHub give them. Below are the lists: the features and the fixes, and the pull requests.

The lists alone are the titles of commits, which do not help a person to decide whether to update. A summary written by an AI at the release was rejected by the owner: nobody would read it before it is published, it could say something that the change does not do, and it needs a key and a service that may fail. The description of a pull request is read before the change enters, and the release only copies it.

No version is lost for its notes. When GitHub does not give the descriptions or the advisories, the version comes out with the lists alone, the log says so, and the notes can be written again later ([design](../design/checks.md#the-notes-of-a-release)).

Two other lists were rejected. The one of every commit, with those of the documentation and of the tests, passed a hundred lines in one release. The one that GitHub makes by itself has one line for each pull request, which may hold the work of days.

**Who builds does not publish.** The build runs tools and libraries written by others, and one of them that was tampered with could change the repository, and so every version after it. So the job that compiles, with the tools and the configuration of the repository, cannot write in it, and the job that can write runs no code of the repository: it publishes the files that it was handed, after checking that they are the ones that the first job said it made ([design](../design/releases.md)).

**A release holds one binary for each system where xp is used:** Linux, macOS and Windows, each on the two processors that their machines have, amd64 and arm64. mise, a program that installs tools, takes it from there, and it can also be downloaded by hand. The binary says its version, its commit and its date.

**Each binary comes with the licences of the libraries inside it.** Almost all of them ask that their text goes with every copy, and the binary holds the code of about fifty. The build takes the texts from the very code that it compiles, for each system, and nothing of it is kept in the repository, where a list would grow old with each update of a library ([design](../design/releases.md#the-licences-of-the-libraries)).

## Consequences

- Whoever can join a pull request can publish, and there is no moment to look at a version before it goes out: what is on `master` is taken as ready.
- Whoever wrote a pull request can still change its description after it was joined, and the notes would then say what nobody reviewed. This is accepted: the release follows the join by minutes, only who can write in the repository joins a change, and the text goes to the notes alone, never to a file of the release. Nor can it hide another part of the notes or pass for one, because only plain text is copied: paragraphs, lists and code inside a line. A description with anything else in that section, as a heading, a block of code or HTML, is left out, with a warning in the log.
- A pull request whose description says nothing for who uses xp is only in the lists.
- The type of a commit is no longer only a word: a wrong one releases too much, or nothing.
- A release that fails leaves no tag, and its commits go out in the next one.
- Each push to `master` may publish a version, so they are handled one at a time, and each waits for the one before.
- What publishes runs only on `master`. The checks of a pull request build the binaries of every system, and prove nothing of the publishing.
- The binaries of macOS are built on Linux. The tests run on macOS (ADR-017), but the project never ran there the binaries that it releases.
- A library with no text of a licence stops the release, and before that the checks of the pull request that brings it. Whether a licence may enter is not judged here, only that its text goes along.
- The file of a release for Windows on arm64 is not run on such a machine before it goes out: the checks build xp there by themselves, from the same code, start it and run only a part of the tests (ADR-017). What fails there outside of them is found by who uses it.

## Revisions

- **2026-12-21:** the job that builds and the one that publishes are apart.
- **2026-12-22:** a file for Windows.
- **2026-12-23:** another title and file name. What it also decided is now in ADR-017 to ADR-020; the text is led by the question that it answers.
- **2026-12-25:** the tests run on macOS.
- **2026-12-26:** each binary comes with the licences of the libraries inside it. Until then a release held only the one of xp.
- **2026-12-27:** a binary for Windows on arm64. Until then there was none, because xp had never been tested there, and now the checks build it on such a machine, start it and run a part of its tests.
- **2026-12-29:** the notes start with what each pull request says for who uses xp, and name the vulnerabilities corrected. Until then they were only the lists.
- **2026-12-31:** what a pull request says in the notes answers three questions of who updates.
