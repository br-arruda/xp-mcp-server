# Frontend conventions

This does not choose a technology (the architecture does): it defines **how to use** the
framework already chosen. Read the architecture and adapt the questions and the examples to
the framework. If that choice is still open and affects the work, settle it first. One
section at a time; present options and let the user choose. "Leave the default" means the
most common convention of the framework. What is already in the contract is not questioned:
state it and follow it. For a simple project (a landing page, an internal panel), say so and
skip what does not apply.

## Sections

1. **Folder structure.** By type (`components/ pages/ hooks/ services/ utils/ types/`, good
   for a small project); by feature (`features/<x>/{components,hooks,services,types}` plus
   `shared/`, scales better); or hybrid (`features/` for the domain, `components/` for
   generic interface, `lib/` for integrations). Ask whether a specific folder is missing.
2. **Components.** Naming (suggestion: file in PascalCase, directory in kebab-case); when to
   extract (more than about 150 lines, reuse in two or more places, a double
   responsibility); tests next to the component or centralized; how props are typed.
3. **State.** Local (one component uses it); shared and light (two or more components, to
   avoid passing props down: theme, sign-in, preferences); server state in a cache library
   and complex global state in a store.
4. **API integration.** One central HTTP client in a single file, with the authentication
   interceptors; services as plain functions over the API; data hooks on top; errors handled
   centrally or per call; loading and error through the cache library or by hand.
5. **Style.** Utility-first: inline for simple variations, variants for the complex ones,
   and the limit at which a component is extracted. CSS Modules: a naming convention.
   CSS-in-JS: style in the same file or apart.
6. **Forms.** Validation schema apart from the component; validation in the client, in the
   backend or in both; errors while typing or on submit.
7. **Minimum accessibility (WCAG AA).** An accessible label on buttons and links; `alt` on
   images; a `<label>` tied to each field; visible focus; contrast of 4.5:1. A lint plugin
   for accessibility?
8. **Translation.** Now (a library and a key pattern such as `feature.component.key`); maybe
   later (strings in constants, not scattered in the markup); or out of scope (record it).

## Template

```markdown
# Frontend conventions
> Framework: <from the architecture>

## Folder structure
## Components
- Naming: · Extraction: · Tests: · Props:
## State
- Local: · Shared: · Server state:
## API integration
- Central client: · Services: · Hooks: · Errors:
## Style
## Forms
## Accessibility
## Translation
```

Write it next to the project document (path in [records.md](records.md)), and add "Conventions: see `<file>`" to the frontend layer of the architecture. The conventions are rules, and live in that file. Record a decision ([decisions.md](decisions.md)), which links it, only for a question that was really in dispute and shapes the rest, such as folders by type or by feature; with none in dispute, there is no decision to record.
