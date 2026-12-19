# 24. Callers are identified by listener and WhoIs, and the store enforces sharing

Date: 16 Dec 2026

## Status

Accepted

It will supersede [ADR 0018](0018-localhost-and-tailnet-callers-are-the-owner-for-now.md), which is marked Superseded when the family plan's slice S3 ("Just me / Family") merges: by then S1 identifies callers, S2 limits changes to an app's owner and the admin, and S3 enforces sharing.

## Context

The skeleton treats every caller, on `localhost` or the tailnet, as the owner ([ADR 0018](0018-localhost-and-tailnet-callers-are-the-owner-for-now.md)). Once family join the owner's tailnet ([ADR 0022](0022-family-join-the-owners-tailnet.md)), the store must know who each caller is to apply ownership and sharing ([the family plan's D5 and D10](../../plans/family-security-layers.md#decisions)) on every request, apps and API alike.

## Decision

D8: each person signs in to Tailscale with their own account; the store identifies them with WhoIs and enforces sharing and ownership itself. Family reach the store's nodes through one fixed grant.

D9: the admin is the tailnet login that joined the store, recorded in SQLite at first join, so the store still knows the admin once its node, or the per-app nodes, are tagged and no longer belong to that login. `localhost` callers count as the admin: a `localhost` caller is a request that arrived on the loopback listener. Callers are identified by the listener they arrived on and WhoIs, never by the `Host` header or the remote address (the e2e fake tailnet also serves on 127.0.0.1, and `allowedHost` accepts `Host: localhost` on the tailnet listener).

**Chosen over:** everyone on the owner's account; the store editing Tailscale grants through the API; both (D8).

## Consequences

The store is the only gate for sharing and ownership, so a bug in a check exposes an app. Every check gets a godog scenario, and the end-to-end suite runs a hostile app and two identities.

Just me / Family no longer maps to Tailscale grants: the store enforces it. The [UX principles](../ux.md#ux-principles) and the [threat table](../threat-model.md#threat-table) are updated in the family plan's S8.

No Tailscale API credentials are needed for sharing, since the grant is fixed.

Other OS users on the laptop can reach `localhost` and so count as the admin; accepted, as in ADR 0018 (the family plan's A3).

That invited users show up in WhoIs as their own login, and that the one grant lets them reach every node the store runs, is still to check on a real tailnet, in the family plan's Spike S4 (its A2).

## Source

[The family security plan](../../plans/family-security-layers.md#decisions), D8 and D9.
