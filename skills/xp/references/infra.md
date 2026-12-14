# TDD cycle for infrastructure

It applies to CI and deploy pipelines, container images, cluster manifests, infrastructure as
code, environment configuration and deploy scripts.

| Phase | In code | In infrastructure |
|---|---|---|
| Red | A failing test | Prove that the current state **does not meet the need**: a failing pipeline, a container that does not start, a broken deploy, a missing setting |
| Green | Minimum implementation | The minimum configuration that meets it, without optimizing |
| Refactor | Clean code | Parameterize, remove duplication between configurations, extract variables, make the manifest easier to read |

Examples of Red:

- "The container does not start because the database address is not passed to it."
- "The pipeline fails at the test step because the runtime is not installed."
- "The deploy fails because the image does not exist in the registry."

The Red of infrastructure needs **observable evidence** (command output, the status of a
resource, a log), not a reading of the manifest. Keep the output of the command that proves
the Red and the Green when it is part of the definition of done.

Prefer validations that do not change state (a plan, a diff, a dry run, a template, a
validate) for the Red; apply only in the Green, and only with authorization when the target
is shared.

Commit: say what was configured, following the commit convention of the project when it has
one.
