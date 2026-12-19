# 26. How per-app names work

Date: 16 Dec 2026

## Status

Proposed

The family plan's Spike S4 decides between the candidates below; this ADR is then Accepted with the chosen one.

## Context

Each app is served on a name of its own ([ADR 0024](0024-each-app-is-served-on-its-future-frame-name.md); in the target, two names per app, [ADR 0002](0002-each-app-has-its-own-https-names.md)). How to get them with HTTPS on a real tailnet is not proven yet ([step 6](../architecture.md#the-original-target-drop-an-html-file)); the skeleton runs one tsnet node ([ADR 0013](0013-one-tsnet-node-and-one-origin-for-now.md), [tsnet results](../spike-findings.md#tsnet-spike)). No Tailscale API credentials are stored on the laptop, unless the spike picks an option that needs one and the owner agrees to it.

## Decision

Not decided yet. The candidates:

- One tsnet node per app, with auth keys from an OAuth client.
- Tailscale Services.
- The fallback: one node with a port per app. A different port is a different origin, so `localStorage` and the API stay apart, though host-only cookies, `__Host-` ones included, are shared between ports ([storage isolation](../spike-findings.md#storage-isolation)), so an app could read or overwrite the store's cookies.

**Chosen over:** none chosen yet; the spike weighs the candidates above.

## Consequences

Two stores on one tailnet would ask for the same names, so the code must use the name Tailscale gives, as the store's own name does today.

Per-app names may need a credential (an OAuth client to mint auth keys) on the laptop; the port-per-app fallback needs none. Under the fallback the store sets no cookies at all (the family plan's S7).

The spike also checks that an invited user reaches the app's name through the one grant, and that WhoIs still identifies them there ([ADR 0025](0025-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md)).

## Source

[The family security plan](../../plans/family-security-layers.md#decisions), D11.
