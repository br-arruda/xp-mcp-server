# The folders and the file of a host

Supports [ADR-002](../decisions/ADR-002-storage-configuration.md).

## The keys of hooks

In the file of the host, a key of the table `[hooks]` is the folder of a repository of records
([ADR-002](../decisions/ADR-002-storage-configuration.md)). A key that xp wrote is read back as the same key, whatever
its marks, so an answer given again changes that key and adds none.
