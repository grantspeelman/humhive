# Vision

## Overview

Humhive is a private, safe home for the apps you build with AI. Ask your assistant to put an app on it, open it on your phone, and only your devices can reach it.

Building your own software is now cheap; a personal tool takes an afternoon with an agent. What still puts people off is hosting it safely. Putting apps on a private network (a Tailscale tailnet) instead of the public internet removes the largest class of risk: drive-by scanning and attacks from strangers.

**Who it's for:** people with little technical skill who already build apps with an AI assistant, such as Claude, ChatGPT or Grok. They already talk to the assistant, so the assistant deploys the app for them. The store checks the app the same way whichever assistant built it. They should never need to know what GitHub, Docker or a terminal is. More technical users get a second tier for apps with a backend. The first build starts narrower: Claude Code on Linux (see [What runs today](architecture.md#what-runs-today)).

**Who owns a store:** one store per household; other households run their own and share apps across.

**v1 scope:** static HTML apps only; backend apps in Docker sbx come in a later version.

**Design goal:** every protection is on by default and invisible. The user asks their assistant and sees one link, one QR code and, at most, one plain-English question.

**Guiding principle:** when a choice trades our effort against the user's, we take on the work. A harder build is acceptable if it removes a step, a setting or a concept from the user's path.

## Prior art and building blocks

No existing product combines tailnet-only access, sandboxed runtimes, a supply-chain gate and a non-technical upload flow; the pieces exist separately.

| Project | What it does | What we take from it |
| --- | --- | --- |
| [TSLink](https://mcpservers.org/servers/tslink-md) | Private per-app addresses on a tailnet, a portal, CLI and MCP for agents | Closest match; access layer only, no install or isolation |
| [Ambit](https://www.skills.sh/toxicpine/ambit-skills/ambit-mcp) | Agent deploys to private networks on Fly.io | The "private by construction" rule: no option to go public |
| [Tailscale Services](https://tailscale.com/blog/services-ga) | Stable name and virtual IP per service, generally available since Feb 2026 | One name per app, independent of the host |
| [TSDProxy](https://almeidapaulopt.github.io/tsdproxy/docs/faq/) | Puts labelled Docker containers on a tailnet | A lighter option for plain containers |
| [Headscale](https://github.com/juanfont/headscale) | Open-source, self-hosted Tailscale coordination server | A later option for users who run everything themselves |
| [Tailscale skill](https://tailscale.com/docs/features/tailscale-skill) | Reference material for coding agents (alpha) | Useful context for the deploy skill; gives no access itself |
| [Docker Sandboxes](https://docs.docker.com/ai/sandboxes/security/isolation/) | MicroVM per sandbox, deny-by-default egress, private Docker engine | Runtime for backend apps |
| Umbrel, Runtipi, CasaOS, Cosmos | Home-server app stores for existing open-source apps | The home-screen and app-store feel |
| Coolify, Dokploy | Self-hosted Heroku-style PaaS | Deploy ergonomics; not built for agents or isolation |

Related write-up: [self-hosting agent-built apps on a Mac mini](https://metedata.substack.com/p/016-my-personal-software-journey).
