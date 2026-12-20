# 23. Each app is served on its future frame name

Date: 16 Dec 2026

## Status

Superseded by [0028](0028-each-app-is-served-on-its-future-frame-port.md)

It will supersede [ADR 0013](0013-one-tsnet-node-and-one-origin-for-now.md). ADR 0013 is marked Superseded when the family plan's S5 ("Each app on its own origin"), which builds this, merges.

## Context

The skeleton serves every app on one origin ([ADR 0013](0013-one-tsnet-node-and-one-origin-for-now.md)), so any app can read every other app's saved data, and any app's script can deploy or remove apps through `/graphql` ([the family plan's real problem](../../plans/family-security-layers.md#outcome)). In the target, each app has a wrapper name and a separate frame name, for example `budget` and `budget-app` ([ADR 0002](0002-each-app-has-its-own-https-names.md), [ADR 0008](0008-separate-wrapper-and-frame-origins.md)), and its saved data lives on the frame's origin. The family plan adds per-app origins before the sandboxed frame and wrapper.

## Decision

Each app is served on its future frame name (for example `budget-app`), and links point there. When the wrapper arrives it takes `budget` and links move to it, while saved data stays on `budget-app`.

**Chosen over:** one name now and a data migration later; both names now.

## Consequences

Apps no longer share `localStorage`, and since `/graphql` and the store page answer only on the store's own name ([the family plan's Interfaces](../../plans/family-security-layers.md#interfaces)), an app's script can't reach the store's API. That closes the two risks ADR 0013 accepts.

How each app gets its name on a real tailnet is [ADR 0025](0025-each-app-gets-its-own-port.md), decided by the family plan's Spike S4.

Apps already deployed lose their saved data when they move off the shared origin; only the owner's test apps are affected. The old `/apps/<slug>/` links redirect to the new ones (the family plan's A1).

A Home Screen icon added on the `-app` name opens the app without the wrapper once the wrapper arrives. That is for the later frame work to handle, for example with a redirect from the frame name when it's opened as the top page.

## Source

[The family security plan](../../plans/family-security-layers.md#decisions), D7.
