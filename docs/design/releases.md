# The releases

Supports [ADR-010](../decisions/ADR-010-releases.md).

## What the job release runs

The job `release` has no clone, and runs no code of the repository and no tool that the repository names ([ADR-010](../decisions/ADR-010-releases.md)), only `actions/download-artifact` and `actions/attest`, pinned by commit, and the shell, `sha256sum`, `tar` and `gh` of the image of the runner, which are trusted as GitHub's.

## What the job build takes

The job `build` clones the commit that `check` tested in the same run ([ADR-010](../decisions/ADR-010-releases.md)). It takes nothing from a cache, which another job saves after it ran the tests and the linter, and which would be used as it is: the modules are downloaded on every run, and Go compares each with `go.sum`; GoReleaser, svu and nushell are downloaded on every run, and mise compares each with `mise.lock`; every package is compiled again.

## The licences of the libraries

After GoReleaser builds the binary of a system, it runs `scripts/licences.nu`, which asks `go list -deps` for the packages that go into that binary and leaves in `dist/` the licences and the notices of each library and of Go; the archive of that system takes them as its folder `licences` ([ADR-010](../decisions/ADR-010-releases.md)). They differ by system. A text is looked for by the name of its file in the folder of each package and in the ones above it, up to the one of the library: a part of a library may have a licence of its own, and one of a part that is not compiled, such as the data of a test, is left out. A licence that is only in the comments of a source file is not seen.

A package with no file of a licence, its own or of its library, stops the build; a notice alone is not enough. The job `check` builds the release of every system on each pull request that changes more than documents, so it stops there first. GoReleaser says nothing when a pattern of an archive finds no file, so a test compares the folder that the script writes with the one that the archives take. `go-licenses`, of Google, was left out: it would bring its own libraries to the job that builds, and it also judges which licence each text is, which the review of the dependencies already does.

## The files that build hands over

The job `build` hands over to `release` every file that the checksums name, so that a tag from before the zip, built later, is published with the files that its own configuration made.

## The attestation of the files

The job `release` attests every file that it was handed, the one of the checksums too, before it creates the release, so that nobody downloads a file that has no attestation yet. It signs, and not `build`, because the tools that `build` runs could otherwise sign a file of their own as one of the project. The attestation says the commit of the run: for a tag left with no release and built by a later run, that is the later commit, and `xp --version` says the one that the binary was built from. The job run again attests the same files once more, which changes nothing for who checks them.

The attestation also goes up as a file of the release, `xp-mcp-server_<version>.intoto.jsonl`, copied beside the others before the release is created, so a copy that fails leaves no release and no tag. It is what `actions/attest` wrote, signed once for all the files that the job was handed, so with two versions in one run each release has the same one, which names the files of both. OpenSSF Scorecard knows the provenance of a release only by a file with that ending, and does not ask GitHub for its attestations.

## The job release run again

A release that fails leaves no tag ([ADR-010](../decisions/ADR-010-releases.md)). The job `release` run again does one of three things with each version that it was handed. With no release of that version, it publishes the files that it was handed. With a release of the commit that its run built, it passes over it and goes on to the next. With a release of another commit, which the run of another push published, it fails and says to run all the jobs of the run again; those compute what is left to release, a later version or nothing. It reads the commit of the tag on GitHub, and not the target that the release says, which is `master` for the releases made at first.

## A tag left with no release

A tag left with no release some other way is still published first: the next run of the job `build`, with all the jobs of the same run again or with a later push, builds the latest tag, when it has no release, before the new version, from the commit of the tag, which a later push did not test. It reads the configuration of that tag, so one that can never be built stops every later run until the owner deletes it on GitHub: a [ruleset](https://github.com/br-arruda/xp-mcp-server/rules/30645230) lets nobody else change or delete a tag `v*`, and asks that its commit is signed. To create one is free, because the job `release` does it, and GitHub lets no exception be made for its robot in this repository. A draft does not count as a release: `gh` deletes its own when the sending fails, a job stopped in the middle may leave one, the next run publishes a new release beside it, and the draft is deleted by hand.

## The runs of the pushes to master

The runs of the pushes to `master` share one group of the workflow ([ADR-010](../decisions/ADR-010-releases.md)). None is cancelled while it waits, up to a hundred (`queue: max`); without it GitHub keeps one waiting and cancels it when a later one arrives. GitHub does not promise the order in which the runs that wait start, and nothing here depends on it: a run computes its version from the tags that exist when it runs, and one that starts after the run of a later commit finds its commits released, and releases nothing. The run of a pull request has a group of its own and waits for none.
