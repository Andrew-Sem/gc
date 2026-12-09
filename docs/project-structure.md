# Approximate project structure

This is an approximate layout, not a mandatory template.

```text
cmd/gc/               Application startup
docs/                 Project documentation
framework/            Reusable across projects
  journal/            In-memory fact journal
  spec/               Scenario runner and HTTP, HTML, and fact assertions
internal/             Application implementation
  domain/             Business logic
  store/              The journal in a SQLite file
  web/                HTTP handlers, templates, and static files
specs/                Project requirements and executable scenarios
  contract/           Fact types and dependency interfaces
  extensions/         Project-specific scenario methods, fakes, and app wiring
ui/                   Shared interface platform: htmx, its configuration, page head and shell,
                      the kit (shadcn/ui look over native elements and ui-sdk), Tailwind styles
  styles/             Tailwind source: shadcn theme, @source on the templates
  static/             Served as is: htmx, ui-sdk browser build, the built app.css
```

The project uses the framework; the framework knows nothing about the project.

For a new project, reuse `framework`. For a rebuild, retain `framework`, `specs`, and `ui`,
and reimplement `internal` and `cmd/gc`.
