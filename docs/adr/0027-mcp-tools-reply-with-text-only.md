# 27. MCP tools reply with text only

Date: 16 Dec 2026

## Status

Accepted

## Context

`deploy_app`'s reply is two text blocks: a note to Claude, then a ready-to-paste message for the user with the link, the QR code and the store page's address (D37). The tools also returned `structuredContent` holding the structured `App` and `AppList` results.

In the owner's Claude Code run, Claude Code passed only the `structuredContent` to the model, so it never saw the text blocks with the note, the QR code and the store page's address, said the reply had none, and called another tool to look for the store page. Lesson: check the raw tool output before blaming the wording.

## Decision

`deploy_app`, `list_apps` and `remove_app` reply with text content only: no output schema in the tool listing and no `structuredContent` in their results, which drops the structured `App` and `AppList` results (D37 kept the structured `App`). With the go-sdk, each handler's output type is `any` and it returns nil for it, so `mcp.AddTool` sets no output schema and adds no structured content. The text replies are unchanged, and a test checks the listing and every tool's results so this can't come back (D38).

With a link, the reply is two text blocks. The first is a note to Claude: "Deployed" or "Updated", the app's name and slug, and that the user can't see tool output, only Claude's answer, so the answer must include the message below exactly as it is: copied whole, with the QR code in its code block, without redrawing, shortening or summarising it, pasted as Markdown rather than inside a code block of its own (where the QR code's fence would close it early), and without the note. The second is that message, ready to paste as Markdown: the app's name in bold, with Markdown characters escaped, and its link ("is on Humhive. Open it on your laptop or phone: <link>", or for an update "is updated, at the same link: <link>"), the QR code in a fenced code block (D25's drawing, which never has a backtick), then "The store page lists every app with a QR code to scan: <address>". This replaces D25's "second text block" of a bare QR code and D33's update wording; the no-link reply (D23) and `remove_app`'s reply are unchanged (D38 later dropped the structured `App` result), and `list_apps` still has no QR codes, giving the store page in the same words. In the server instructions, the old step 5 (give the user the link) is gone, with its slug advice moved into step 4; step 5 is now the rule that after every `deploy_app` with a link, the answer must include that message exactly as given; and step 6 says `list_apps` and `remove_app` replies have no QR code, and to pass on the store page's address when they give it. `deploy_app`'s description and the skill's deploy step say the same. Why: in the owner's Claude Code run, Claude paraphrased the old prose reply and dropped the QR code and the store page; a finished message after a plain instruction makes copying it the easy thing, and the block boundary shows where the paste starts and ends. D38 later found that Claude Code gave the model only the structured result, so this text never reached it; the split reply still stands, because it makes the paste easy once the text arrives (D37).

**Chosen over:** putting the message for the user and the QR code into structured fields (a QR code inside a JSON string, with its newlines escaped, is hard for the model to paste as it is; D38). One prose block plus a bare QR block (as before); the QR code as its own third block; marker lines around the message, which Claude might paste too (D37).

## Consequences

The general rule, for any tool that returns both forms, is in the [MCP output convention](../conventions/mcp_output.md). `TestToolsReplyWithTextOnly` in `internal/mcpserver/server_test.go` fails if a tool gets an output schema or a result gets `structuredContent`.

## Source

[The first workflow plan](../../plans/first-workflow-skeleton.md#decisions), D38 and D37; BRAINSTORM.md, decisions table, row "MCP replies".
