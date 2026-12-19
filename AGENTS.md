# Agent instructions

Humhive is a private, safe home for the apps people build with AI. A first running skeleton exists; read `README.md`, `BRAINSTORM.md` and `plans/first-workflow-skeleton.md` for the idea, the design and the plan.

## Rules

- The primary agent coordinates and delegates every repository change (code, docs, configuration, anything else) to sub-agents, rather than making it itself.
- Review every change with the reviewer sub-agents in `.claude/agents/`: every one `rake review:reviewers` lists, plus any you add with a reason, never the sub-agent that implemented it. The work isn't done until each passes and every minor finding is fixed or declined with a reason; follow [the review process](docs/review-process.md), and summarise its outcome for the user as it says.
- Give every new business behaviour a godog scenario in `features/`, in the store's own language and run through the GraphQL API (see [Testing levels](docs/code-design.md#testing-levels)), alongside its unit tests (and Flutter or Playwright tests where the change reaches the page).
- Keep pull request titles and descriptions simple and high level. Add a Mermaid diagram where it helps explain the change.
- When deciding what an MCP tool returns, read and follow `docs/conventions/mcp_output.md`.
- Record architecture decisions that pass the checks in [`docs/adr/README.md`](docs/adr/README.md) as ADRs in `docs/adr/`, following `docs/conventions/adr.md`.
- Make use of open source: before writing our own implementation of something, research well-known open-source tools or libraries that already do it and suggest them first; build our own only when none fits.
- Write project tooling scripts (checks, git hooks, CI steps, dev helpers) as Ruby Rake tasks (`rakelib/*.rake`, listed by `rake -T`), with the logic in classes under `rakelib/lib/humhive/` and minitest specs for them in `rakelib/test/` (`rake test`). A git hook or CI step that just runs one tool, like `gofmt` or `go vet` in `lefthook.yml`, can call it directly. Use bash only for bootstrap steps that run before mise has installed Ruby, and for host-side scripts like `.sandbox/start.sh`. This doesn't cover throwaway code written for a spike.
