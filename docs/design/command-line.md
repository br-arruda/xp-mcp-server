# What the command line asks and prints

Supports [ADR-003](../decisions/ADR-003-single-local-program-in-go.md).

## What the libraries cost

`glamour` adds 13 ms to the start of every command, `xp mcp` too, on the machine where it was measured
([ADR-003](../decisions/ADR-003-single-local-program-in-go.md)): from 5 to 18 ms for `xp --version`, and from 26 to 38
ms for `xp mcp` until its first answer. Of these, 11 ms are of `chroma`, which colors code and reads all its languages
and styles as the program starts, whether they are used or not; no version of it up to 2.27.0 does otherwise.
`go-runewidth`, which cost more than that in other versions, builds its table only when it is needed since the one that
the forms already brought, and so is not pinned.
