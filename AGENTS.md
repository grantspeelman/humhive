# Agent instructions

Snugcubby is a private, safe home for the apps people build with AI. It is in the idea phase with no code yet; read `README.md` and `BRAINSTORM.md` for the idea and plan.

## Rules

- The primary agent coordinates and delegates every repository change (code, docs, configuration, anything else) to sub-agents, rather than making it itself.
- A sub-agent that didn't implement a change reviews it. The work isn't done until every review finding is addressed.
- Keep pull request titles and descriptions simple and high level. Add a Mermaid diagram where it helps explain the change.
