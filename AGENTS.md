# Agent instructions

Humhive is a private, safe home for the apps people build with AI. A first running skeleton exists; read `README.md`, `BRAINSTORM.md` and `plans/first-workflow-skeleton.md` for the idea, the design and the plan.

## Rules

- The primary agent coordinates and delegates every repository change (code, docs, configuration, anything else) to sub-agents, rather than making it itself.
- A sub-agent that didn't implement a change reviews it. The work isn't done until every review finding is addressed.
- Give every new business behaviour a godog scenario in `features/`, in the store's own language and run through the GraphQL API (see "Testing levels" in `BRAINSTORM.md`), alongside its unit tests (and Flutter or Playwright tests where the change reaches the page).
- Keep pull request titles and descriptions simple and high level. Add a Mermaid diagram where it helps explain the change.
- When deciding what an MCP tool returns, read and follow `docs/conventions/mcp_output.md`.
- Write project tooling scripts (checks, git hooks, CI steps, dev helpers) as Ruby Rake tasks (`rakelib/*.rake`, listed by `rake -T`), with the logic in classes under `rakelib/lib/humhive/` and minitest specs for them in `rakelib/test/` (`rake test`). A git hook or CI step that just runs one tool, like `gofmt` or `go vet` in `lefthook.yml`, can call it directly. Use bash only for bootstrap steps that run before mise has installed Ruby, and for host-side scripts like `.sandbox/start.sh`. This doesn't cover code that is part of an experiment, like the Node scripts in `spikes/`.
