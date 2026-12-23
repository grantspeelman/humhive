# 31. Inline scripts are served as same-origin files

Date: 20 Dec 2026

## Status

Accepted

It supersedes [ADR 0009](0009-hash-based-script-src-for-inline-scripts.md).

## Context

ADR 0009 allowed an app's inline scripts by their hashes: `script-src 'self' 'sha256-…'`, one hash per inline `<script>` ([hash-based script-src](../spike-findings.md#hash-based-script-src)). Under CSP3, a hash source also allows a `<script src>` to any address whose `integrity` attribute names that hash. So an app could add a script with an outside `src` carrying its data in the URL and an `integrity` of `sha256-<hash of one of its own inline scripts>` (an empty `<script></script>` gives the hash of ""). The request reaches the outside server even when the bytes don't match, and with matching bytes and CORS the outside script runs. The security review of the family plan's S6 found it, and confirmed it in Chromium 158. The sandboxed frame ([ADR 0008](0008-separate-wrapper-and-frame-origins.md)) doesn't close it: the request comes from the app's own document, under its own CSP.

## Decision

The store sends no hash sources. When it serves an app's page, it moves each inline `<script>` that runs (a classic script or a module, without `src`) into a file of its own next to the page, `__inline/<hex sha256 of its text>.js`, and puts `<script src="__inline/….js">` in its place. Every app's page gets the same CSP, with `script-src 'self'` only. The rewrite changes only those script elements, and it is checked against an HTML parser, so the page the browser builds is the one the app wrote, with those scripts loaded from files. Data blocks, import maps and anything the store can't move safely stay inline, where the CSP blocks any that would run.

**Chosen over:** keeping hash sources and accepting the leak, written up as a known gap; Trusted Types, which guard what a script puts into the page, not where a `<script src>` loads from.

## Consequences

The CSP is `script-src 'self'` for every app, so no `integrity` can let a script in from elsewhere. The Playwright hostile app tries the bypass, with the hash of one of its own inline scripts and of an empty one, and the outside server gets nothing.

The store rewrites the served document at serve time, from the stored page, and serves the files from the same page, so they always match. The served page differs from the upload only at those scripts. A classic script's `async` and `defer` are dropped, since the browser ignores them inline; a module keeps `async`. A script in a `<template>` runs once its file loads, not the moment it's added to the page. Import maps can't be files, so an app imports by full path.

Inline `on*=` handlers and `javascript:` URLs are still blocked, as under ADR 0009, and so is any inline script an app adds from code.

Each inline script now costs the page one more same-origin request, sent `no-cache` like the page. An externalised script's `document.currentScript` is the external element: its `.src` is the `__inline/` URL and its `.textContent` is empty.

Apps can't register workers. The CSP has `worker-src 'none'`: without it a worker falls back to `script-src 'self'`, and an app could register one of its own `__inline/` files as a service worker, then navigate into its scope to pages the worker makes up, with no CSP. As a second guard, `__inline/` answers 404 to any request with a `Service-Worker` header, which browsers send when they fetch a worker's script, so no file an app controls can become a worker even from a page without this CSP. The Playwright hostile app tries it, with and without the CSP.

When offline arrives ([ADR 0011](0011-offline-cache-first-then-refresh.md)), the frame's service worker must precache the page's `__inline/` files with the page. That worker is the store's own: it is served from a store-controlled path that `worker-src` names exactly, never from `__inline/`. When the offline slice needs the `__inline/` names for the precache list, `externalise` moves into core as a pure function, next to `injectHomeScreenTags`, and web calls it, so dependencies keep pointing inwards.

## Source

Family plan [D17](../../plans/family-security-layers.md#decisions), decided by the user after the S6 security review.
