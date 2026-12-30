`xp setup`, at a terminal, shows the path that it found for `git` and for `ps`. Enter confirms it, and another path takes its place. `later` confirms nothing, and xp asks when the first project is created. An assistant that runs setup has no terminal, so nothing is confirmed there: setup prints the command, `xp edit settings --program git=<path> --program ps=<path>`, to be run only with the yes of the person. What was confirmed before is not asked again.

The eight defects:

- These no longer end the program: a record whose lines end in two carriage returns, a field written as `? name` with no value, and a file that is not UTF-8 given to `xp check decisions`.
- A text that is not UTF-8, given to xp for a field of a record, is refused.
- When xp merges the changes of two machines, a file with no newline at its end stays without it.
- An acceptance criterion indented by many spaces gets one checkbox, and not one more at each change.
- A checkbox alone in its line starts a criterion, and is no longer joined with the line after it.
- In the YAML header of a record, a comment that a person wrote below a field of several lines stays when xp changes that field.

The skills:

- The main one proposes to break a story only at 21 points, the largest size.
- `xp-backlog` adds to an item a short section, `## Notes`, only when there is something that no field says.

For who develops xp: a job `fuzz` of the CI gives new inputs to that code for three minutes, on `master`, where a release waits for it. On a pull request it runs only when a code owner comments `run full CI`, and does not block the merge, because what it finds depends on chance. `mise run fuzz` does the same locally.
