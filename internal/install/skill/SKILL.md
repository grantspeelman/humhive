---
name: humhive
description: Builds small apps for the user and puts them on their laptop and phone with Humhive. Use when the user asks you to build or make an app (a tracker, a list, a game, a calculator, a little tool), to put an app on their phone, or to change, fix or remove one of their apps.
---

# Humhive

Humhive hosts the apps you build for the user at private links that open on their laptop and their phone. You deploy with the `humhive` MCP server's tools; its instructions have the details.

## Build the app

- Make it one self-contained HTML file: all CSS and JavaScript inline, and no requests to other sites (no CDNs, web fonts, remote images or APIs).
- Keep the app's data in `localStorage`.
- Give it a `<title>`: it names the app and its address.

## Deploy it

1. Write the file to disk.
2. Call `deploy_app` with the file's absolute path.
3. In your own answer, include the reply's message for the user exactly as it is: the app's link, the QR code in its code block, and the store page's address. Paste it as Markdown, not inside a code block of its own, and leave out the note before it. The user doesn't see tool output in Claude Code, only your answer, so if you don't copy it, the user never sees it. Never redraw, shorten or summarise the QR code, and never draw one yourself.

Do this after every deploy that gives a link, updates included. If the reply says the app has no link yet, pass on its request to log in to Tailscale (the store page shows the login link; the reply gives its address), then call `list_apps` for the link once the user has.

## Change or remove an app

- To change an app, update it: write the whole new file, then call `deploy_app` with its path and the app's slug, from the deploy reply or `list_apps`. Never change an app without its slug: that adds a second app.
- Call `remove_app` with the app's slug only when the user asks for the app to be removed.

If the `humhive` tools aren't there, ask the user to run `humhive install`.
