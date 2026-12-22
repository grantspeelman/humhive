# Agent instructions

Humhive is a private, safe home for the apps people build with AI. A first running skeleton exists; read `README.md` for the idea, `docs/README.md` for the design (vision, architecture, UX, threat model, code design, ADRs), `ROADMAP.md` for what comes next, and `plans/` for the plans.

## Rules

- The primary agent coordinates and delegates every repository change (code, docs, configuration, anything else) to sub-agents, rather than making it itself.
- Review every change with the reviewers `rake review:reviewers` lists (never the sub-agent that implemented or fixed it), following [the review process](docs/review-process.md).
- Give every new business behaviour a godog scenario in `features/`, in the store's own language and run through the GraphQL API (see [Testing levels](docs/code-design.md#testing-levels)), alongside its unit tests (and Flutter or Playwright tests where the change reaches the page). Once the quality suite exists (see `ROADMAP.md`), give every new quality requirement (security, privacy, performance, reliability) a godog scenario in `quality/`, which may drive the served app, a browser, the binary or a static check directly ([ADR 0030](docs/adr/0030-quality-requirements-are-godog-scenarios-in-their-own-suite.md)); until then, state it in an ADR, a test or a doc.
- Keep pull request titles and descriptions simple and high level. Add a Mermaid diagram where it helps explain the change.
- When deciding what an MCP tool returns, read and follow `docs/conventions/mcp_output.md`.
- Record architecture decisions that pass the checks in [`docs/adr/README.md`](docs/adr/README.md) as ADRs in `docs/adr/`, following `docs/conventions/adr.md`.
- Make use of open source: before writing our own implementation of something, research well-known open-source tools or libraries that already do it and suggest them first; build our own only when none fits.
- Write project tooling scripts (checks, git hooks, CI steps, dev helpers) as Ruby Rake tasks (`rakelib/*.rake`, listed by `rake -T`), with the logic in classes under `rakelib/lib/humhive/` and minitest specs for them in `rakelib/test/` (`rake test`). A git hook or CI step that just runs one tool, like `gofmt` or `go vet` in `lefthook.yml`, can call it directly. Use bash only for bootstrap steps that run before mise has installed Ruby, for the Grok Build cloud setup in `.cursor/`, and for host-side scripts like `.sandbox/start.sh`. This doesn't cover throwaway code written for a spike.
- Before writing a file, a Grok Build agent runs `agent-apropos match <file>`, then reads each listed `docs/conventions/` file. Grok Build does not run the Claude Code hooks in `.claude/settings.json`.

## Grok Build cloud instructions

Grok Build cloud agents get the toolchain from `.cursor/environment.json`. A first boot with no successful Build may lack the toolchain. Then run `bash .cursor/install.sh`. If mise says the config is untrusted, run `mise trust`. If `rake`, tests or builds pick the wrong tool because PATH is wrong, run them through mise. For example, `mise exec -- rake test`. `.claude/hooks/session-start.sh` is for Claude Code cloud sessions. It is not for Grok Build.

Do not use `humhive install`, systemd or Tailscale as the way to develop this repo in the cloud VM.
