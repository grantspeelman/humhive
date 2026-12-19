# 12. One binary: the store and a local MCP server, on the Claude Code machine, for now

Date: 13 Dec 2026

## Status

Accepted

This is a "for now" decision. No ADR is planned yet to supersede it; the always-on host in the design (BRAINSTORM.md, Architecture; now the [architecture doc's Target](../architecture.md#target)) is the target.

## Context

In the design, one always-on host runs the whole store, and the only way to reach it is over the tailnet. The first build is Claude Code on Linux (first plan D1), and the assistant is the main deploy path: users already build apps with one, so it deploys for them.

## Decision

The store runs on the same machine as Claude Code, for now. One `humhive` binary does both jobs: `humhive serve` runs the store, and `humhive mcp` is a stdio MCP server that Claude Code starts ([D2](../../plans/first-workflow-skeleton.md#decisions)). The MCP server is a client of the store's API on `localhost`.

`deploy_app` takes a **path** to the HTML file Claude wrote; the MCP server is local, so it reads the file and uploads it to the store on `localhost` ([D11](../../plans/first-workflow-skeleton.md#decisions)).

**Chosen over:** a separate host on the tailnet (D2); the HTML inline in the tool call (D11).

## Consequences

The MCP server reaches the store on `localhost`, and `localhost` callers are treated as the owner (ADR 0018).

The Claude desktop app, a later deploy path, would start the same `humhive mcp`. It will need the HTML inline as well as by path, since the desktop app can't write files out of the box, and the laptop must be on.

Whether ChatGPT, Grok, Gemini and claude.ai can call a local tool, or would need a public deploy endpoint, is still to find out ([ADR 0004](0004-no-public-deploy-endpoint.md)).

## Source

[The first workflow plan](../../plans/first-workflow-skeleton.md#decisions), D2 and D11; BRAINSTORM.md, decisions table, rows "Where the store runs" and "How the assistant deploys" (its D11 part).
