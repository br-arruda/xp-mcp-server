# Installing the skill and its agents

Supports [ADR-010](../decisions/ADR-010-checks-releases-and-installation.md).

## A skill that another program has open

A skill folder with a file that another program has open on Windows, or an agent file open there, is waited for and then
named ([ADR-010](../decisions/ADR-010-checks-releases-and-installation.md)); the message says what was written before
it, as the agents that go first, and that the same command finishes the install once it is closed. A copy of before that
stays open after an update is said, and the next run takes it away.

The folder that xp has just written is waited for too, before it takes the place of the skill. Past the limit the skill of before is put back, also with the wait, and where that fails the message says where its copy is.

A command that only looks whether the skill is of an earlier release does not look into a folder that starts with a dot. No skill has such a name, but the folder that another run is writing does, and on Windows a file open in it, also for a moment, keeps that run from putting it in its place.

## The skill of the backlog

The small skill `<name>-backlog` loads little ([ADR-010](../decisions/ADR-010-checks-releases-and-installation.md)): it
points to the references of the skill beside it, and names the server as the program was started (`xp`, or `xp-dev` for
the development build), which is the name `xp setup` gives to register it, whatever the name of the skill.

## The skill follows the program

The skill and its agents follow the program ([ADR-010](../decisions/ADR-010-checks-releases-and-installation.md)). A
skill whose link xp did not make is left, and the line says why and how to install it. With no skill installed nothing
is installed. A run with nothing to do reads the folder of the skills and the `SKILL.md` of each that xp marked.
