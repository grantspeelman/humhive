# 28. Each app is served on its future frame port

Date: 20 Dec 2026

## Status

Accepted

It supersedes [ADR 0023](0023-each-app-is-served-on-its-future-frame-name.md). It will also supersede [ADR 0013](0013-one-tsnet-node-and-one-origin-for-now.md), which is marked Superseded when the family plan's S5 ("Each app on its own origin"), which builds this, merges.

## Context

The skeleton serves every app on one origin ([ADR 0013](0013-one-tsnet-node-and-one-origin-for-now.md)), so any app can read every other app's saved data, and any app's script can deploy or remove apps through `/graphql`. ADR 0023 fixed that by serving each app on its future frame name (`budget-app`), so its saved data never has to move when the wrapper arrives. The per-app names spike then chose ports over names ([ADR 0025](0025-each-app-gets-its-own-port.md)), so the same idea now applies to ports.

## Decision

Each app is served on the port that will be its frame's origin once the wrapper arrives, and links and QR codes point there. When the wrapper arrives it gets a port of its own and links move to it, while saved data stays on the frame port.

**Chosen over:** one port now and a data migration later; both ports now.

## Consequences

Apps no longer share `localStorage`, and since `/graphql` and the store page answer only on 443, an app's script can't reach the store's API. That closes the two risks ADR 0013 accepts once the family plan's S5 lands, and S5 marks 0013 Superseded by 0028.

Apps already deployed lose their saved data when they move off the shared origin; only the owner's test apps are affected. The old `/apps/<slug>/` links redirect to the new ones (the family plan's A1).

A Home Screen icon added on the frame port opens the app without the wrapper once the wrapper arrives. That is for the later frame work to handle, for example with a redirect from the frame port when it's opened as the top page.

## Source

[The family security plan](../../plans/family-security-layers.md#decisions), D15, which replaces D7.
