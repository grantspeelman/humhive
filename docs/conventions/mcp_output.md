---
paths: ["internal/mcpserver/**"]
---

# MCP tool output

An MCP tool's result can carry the same answer in two forms, text `content` and `structuredContent`. This is how Humhive's tools choose between them.

## The rule

If a tool returns both forms, both must carry the same data. A client may pass either one to the model; in a real run, Claude Code passed only the `structuredContent` when a result had it.

If one form can't carry the data well, drop that form entirely. Don't return it with part of the data missing. For example, a terminal QR code inside a JSON string, with its newlines escaped, can't be pasted reliably, so Humhive's tools reply with text only.

## In Go

With the go-sdk, `mcp.AddTool` adds an output schema and `structuredContent` whenever a handler has a typed output. For text only, give the handler the output type `any` and return nil for it (`mcp.ToolHandlerFor[In, any]`). The tool then has no `outputSchema` and its results have no `structuredContent`. The handlers in `internal/mcpserver/server.go` work this way.

If a tool does need structured output, its text must carry the same data. The simplest way is to return no `Content` (a nil `*mcp.CallToolResult`): the go-sdk then fills it with the output serialized as JSON. If the handler writes its own text, that text must carry everything the structured output does.

## How it's checked

`TestToolsReplyWithTextOnly` in `internal/mcpserver/server_test.go` fails if any tool in the listing has an output schema, or if any tool's result has `structuredContent` or no text.

## Why

The tools used to reply with text (a note to Claude, a ready-to-paste message with the link, a QR code and the store page's address) and also with `structuredContent` holding the slug, name and link. In a real run, Claude Code gave the model only the `structuredContent`, so Claude never saw the QR code or the store page and called another tool to look for the store page. The MCP spec (2025-06-18, Tools, Structured Content) says a tool that returns structured content SHOULD also return the serialized JSON in a text block, for backwards compatibility, so a client may treat either one as the result and pass only that one on. D38 in [plans/first-workflow-skeleton.md](../../plans/first-workflow-skeleton.md) made the tools reply with text only.
