# The folders and the file of a host

Supports [ADR-002](../decisions/ADR-002-storage-configuration.md), [ADR-006](../decisions/ADR-006-finding-the-repository.md).

## The folder of the user

`~` is the folder of the user ([ADR-006](../decisions/ADR-006-finding-the-repository.md)). One function answers it for
all of xp: the configuration, the records, the skill and the agents, and what is read of the assistants.

## The keys of hooks

In the file of the host, a key of the table `[hooks]` is the folder of a repository of records
([ADR-002](../decisions/ADR-002-storage-configuration.md)). A key that xp wrote is read back as the same key, whatever
its marks, so an answer given again changes that key and adds none.

## The checkout as an assistant keeps it

What xp reads of an assistant about the checkout is found by its path
([ADR-006](../decisions/ADR-006-finding-the-repository.md)). Claude Code keeps a project on Windows by its path with
forward slashes and its drive, and there a path is the same in any case of its letters (ADR-002).
