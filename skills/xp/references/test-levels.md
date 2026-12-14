# Test levels

Choose the level **before** writing the test: the lowest one that validates the behaviour
with confidence.

| Level | When | Required? |
|---|---|---|
| Unit | Isolated logic: functions, classes, pure business rules | Always, for all business logic |
| Integration | Boundaries between components: database, API, queue, cache, file system, module A with module B | Whenever there is a boundary |
| End to end | A complete journey of the user | When the story is a journey |

## Mocks

- Mock what you do not control (a third-party API, the clock, the external network).
- Test for real what you control (your database, your queue, your module). Do not replace a
  real integration with excessive mocks.

## End to end

- End to end covers journeys, not details; a detail is a unit test.
- When implementing a complete flow, point out that a story `[E2E] <parent story>` is
  missing from the backlog, with the whole flow as its acceptance and its own estimate, even
  if it is not done now.

## Signs

- A slow suite: excessive coupling, or unit mixed with integration. Point it out before going
  on.
- Separate the runs: the local cycle runs fast unit tests; integration and end to end may run
  in CI, as the project defines.
