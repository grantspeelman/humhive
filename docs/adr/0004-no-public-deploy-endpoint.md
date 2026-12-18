# 4. No public deploy endpoint

Date: 3 Dec 2026

## Status

Accepted

## Context

The tailnet stops strangers reaching the store and its apps. Apps can reach the store several ways: from an assistant, a drag-and-drop page, a git repo, or a public endpoint. Users already build apps with an assistant, so it can deploy for them.

## Decision

Every way into the store is a pull or happens inside the tailnet, so the store never needs a public endpoint. The assistant is the main path; drag and drop is deferred.

**Chosen over:** a public deploy endpoint: an authenticated endpoint exposed with Tailscale Funnel.

## Consequences

Undoing it needs sign-in for callers off the tailnet and reopens the risks [ADR 0007](0007-flag-the-leaks-the-csp-and-sandbox-cant-block.md), [ADR 0010](0010-accept-tailnet-wide-cookies-with-mitigations.md) and [ADR 0013](0013-one-tsnet-node-and-one-origin-for-now.md) accept.

Whether ChatGPT, Grok, Gemini and claude.ai can call a local tool, or would need a public deploy endpoint, is still to find out.

Whatever the path, the same checks run on the receiving side. The store does not trust where code came from; it checks what arrived.

## Source

BRAINSTORM.md, decisions table, row "Deploy paths"; BRAINSTORM.md, "Deploy paths" section (now in [Architecture](../architecture.md#deploy-paths)).
