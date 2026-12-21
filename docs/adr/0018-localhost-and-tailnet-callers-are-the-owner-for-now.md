# 18. `localhost` and tailnet callers are the owner, for now

Date: 13 Dec 2026

## Status

Superseded by [0024](0024-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md)

This is a "for now" decision. ADR 0024 (callers identified by listener and WhoIs, with the store enforcing sharing) will supersede it.

## Context

In the design, every request is identified by the caller's tailnet identity (Tailscale WhoIs); there are no passwords or tokens. The skeleton leaves out the security layers, caller identity included. The MCP server reaches the store on `localhost` ([ADR 0012](0012-one-binary-store-and-local-mcp-server-for-now.md)), and so does the laptop's own browser until the store serves on the tailnet.

## Decision

The MCP server reaches the store on `localhost`, and so does the laptop's own browser before the first plan's S4; both are treated as the owner. From S4, the laptop's browser is a tailnet caller ([D13](../../plans/first-workflow-skeleton.md#decisions), A4). In the skeleton, tailnet callers are trusted like `localhost` callers; identifying them with Tailscale WhoIs comes later, with sharing ([D10](../../plans/first-workflow-skeleton.md#decisions)).

**Chosen over:** sending every call through the tailnet (D10).

## Consequences

The local API is still guarded against forged cross-site requests and DNS rebinding: the store checks the `Host` header and needs a custom request header (`X-Humhive: 1`) on every GraphQL call, uploads included.

Every app shares one origin for now ([ADR 0013](0013-one-tsnet-node-and-one-origin-for-now.md)), so any app's script can call `/graphql` and deploy or remove apps, since a same-origin script can send the custom header. So, for now, Humhive is for apps the user trusts.

Before the owner's first Tailscale login, the store page with the login link is reachable only on `localhost`. Web pages can't read it, but other OS users on the same machine can reach `localhost`, and whoever logs in through the link first claims the node for their tailnet. Accepted: it's the same trust the store already gives `localhost` callers, who can deploy apps.

## Source

[The first workflow plan](../../plans/first-workflow-skeleton.md#decisions), D10; BRAINSTORM.md, decisions table, row "Who callers are".
