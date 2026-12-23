---
name: humhive
description: Builds small single-page web apps (one self-contained HTML file) for the user and hosts them privately with Humhive, so they open on the user's laptop and phone. Use when the user asks for a small app for themselves (a tracker, a list, a game, a calculator), asks to put an app on their phone, or asks to change, fix or remove an app they have in Humhive. Not for work on an existing codebase or project.
---

# Humhive

Humhive hosts the apps you build for the user at private links that open on their laptop and their phone. You deploy with the `humhive` MCP server's tools, `mcp__humhive__deploy_app`, `mcp__humhive__list_apps` and `mcp__humhive__remove_app` (below by their short names); its instructions have the details.

## Build the app

- Make it one self-contained HTML file: all CSS and JavaScript inline, and no requests to other sites (no CDNs, web fonts, remote images or APIs).
- Keep the app's data in `localStorage`.
- Give it a `<title>`: it names the app.

## Deploy it

1. Write the file to disk.
2. Call `deploy_app` with the file's absolute path.
3. After every deploy that gives a link, updates included, include the reply's message for the user in your own answer exactly as it is: the app's link, the QR code in its code block, and the store page's address. Paste it as Markdown, not inside a code block of its own, and leave out the note to you that comes before it. The user doesn't see tool output in Claude Code, only your answer, so if you don't copy it, the user never sees it. Never redraw, shorten or summarise the QR code, and never draw one yourself. For example: one short line of your own, such as `Here's your tracker:`, then the message pasted whole, line for line.
4. If the deploy's reply says the app has no link yet, pass on what it asks: open the store page (the reply gives its address) and follow the link at the top, "Log in to Tailscale" or "Turn on HTTPS". Once the user has done that, call `list_apps` and give the user the app's link and the store page's address from its reply; the store page has the QR code to scan, as `list_apps` gives none. If `list_apps` still says no link yet, pass on its request the same way.

## Change or remove an app

- To change or fix an app, update it: write the whole new file, then call `deploy_app` with its path and the app's slug, from the deploy reply or `list_apps`. Never change an app without its slug: that adds a second app.
- Call `remove_app` with the app's slug only when the user asks for the app to be removed.

If no `mcp__humhive__*` tools are available, even after searching your tools, ask the user to run `humhive install` and then start a new Claude Code session.
