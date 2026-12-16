# MCP tool output

An MCP tool's result can carry the same answer in two forms, text `content` and `structuredContent`. This is how Humhive's tools choose between them.

## The rule

If a tool returns both forms, both must carry the same data. A client may pass either one to the model, and Claude Code passes only `structuredContent`.

If one form can't carry the data well, drop that form entirely. Don't return it with part of the data missing. For example, a terminal QR code inside a JSON string, with its newlines escaped, can't be pasted reliably, so Humhive's tools reply with text only.

## In Go

With the go-sdk, `mcp.AddTool` adds an output schema and `structuredContent` whenever a handler has a typed output. For text only, give the handler the output type `any` and return nil for it (`mcp.ToolHandlerFor[In, any]`). The tool then has no `outputSchema` and its results have no `structuredContent`. The handlers in `internal/mcpserver/server.go` work this way.

If a tool does need structured output, its text must carry the same data. The go-sdk's default, the output serialized as JSON, does that.

## How it's checked

`TestToolsReplyWithTextOnly` in `internal/mcpserver/server_test.go` fails if any tool in the listing has an output schema, or if any tool's result has `structuredContent` or no text.

## Why

The tools used to reply with text (a note to Claude, a ready-to-paste message with the link, a QR code and the store page's address) and also with `structuredContent` holding the slug, name and link. In a real run, Claude Code gave the model only the `structuredContent`, so Claude never saw the QR code or the store page and called another tool to look for the store page. The MCP spec treats `structuredContent` as the result and the text as a copy for older clients, so a client may pass only one of them. D38 in [plans/first-workflow-skeleton.md](../../plans/first-workflow-skeleton.md) made the tools reply with text only.
