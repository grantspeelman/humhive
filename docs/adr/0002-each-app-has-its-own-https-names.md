# 2. Each app has its own HTTPS names

Date: 3 Dec 2026

## Status

Superseded by [0025](0025-each-app-gets-its-own-port.md)

## Context

A static app runs in the user's browser, and the browser isolates storage (`localStorage` and the like) by origin. If apps shared an origin, one app could read another app's saved data. In setup (b) ([ADR 0008](0008-separate-wrapper-and-frame-origins.md)) each app runs in a frame on an origin of its own, inside a wrapper page on another.

## Decision

Two HTTPS names per app (wrapper and `-app` frame, for example `budget` and `budget-app`, for setup (b)). How, for example two tailnet nodes or Tailscale Services, is for [step 6](../architecture.md#the-original-target-drop-an-html-file) and ADR 0025.

**Chosen over:** every app as a path on one origin, where apps share `localStorage` (the skeleton does this for now, [ADR 0013](0013-one-tsnet-node-and-one-origin-for-now.md)); one name with a port per app, where even host-only cookies are shared between ports ([storage isolation](../spike-findings.md#storage-isolation)).

## Consequences

That each app can get two HTTPS names on a real tailnet is still to prove, in the per-app address spike ([step 6](../architecture.md#the-original-target-drop-an-html-file)). The packaging spike used `.test` names from its own resolver and CA ([known gaps](../spike-findings.md#known-gaps-of-the-packaging-spike)).

Separate names isolate storage, but not fully for cookies: every host on a tailnet is one site, so cookies set for the whole tailnet are shared ([ADR 0010](0010-accept-tailnet-wide-cookies-with-mitigations.md)).

## Source

BRAINSTORM.md, decisions table, row "App addresses".
