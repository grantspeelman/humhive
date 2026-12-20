# 25. Each app gets its own port on the store's one node

Date: 20 Dec 2026

## Status

Accepted, after the family plan's Spike S4.

It supersedes [ADR 0002](0002-each-app-has-its-own-https-names.md), which chose names over ports.

## Context

The browser isolates storage by origin, so each app needs an origin of its own: in the target, one for its wrapper and one for its frame ([ADR 0008](0008-separate-wrapper-and-frame-origins.md)). ADR 0002 chose two HTTPS names per app over one name with a port per app, because cookies ignore ports ([storage isolation](../spike-findings.md#storage-isolation)), and left how to get the names on a real tailnet to a spike.

The [per-app names spike](../spike-findings.md#per-app-names-spike) found that names cost a credential or a step per app. A node per app needs an OAuth client secret on the laptop, an auth key that expires, or a login link per app. Tailscale Services need each Service defined in the admin console or through the API, and tagged hosts. Ports need none of that, and the family plan keeps Tailscale API credentials off the laptop unless the owner agrees to one.

## Decision

Each app is served on its own port of the store's one tsnet node, for example `https://humhive.<tailnet>.ts.net:8401/`. A different port is a different origin, so `localStorage` and the API stay apart. Once the wrapper arrives, an app has two ports, one for its wrapper and one for its frame. The owner chose this knowing it replaces the `budget-app` names of [ADR 0023](0023-each-app-is-served-on-its-future-frame-name.md) and that the store then sets no cookies.

**Chosen over:** one tsnet node per app, which needs a credential or a login link per app, fetches a certificate per app and publishes every app's name in Certificate Transparency logs; Tailscale Services, which need each Service defined ahead and tagged hosts, hand tsnet the caller as headers on a socket any local process can reach rather than through WhoIs, and can't run under `testcontrol`.

## Consequences

No Tailscale credential on the laptop and no setup per app. One `ts.net` certificate covers every port, WhoIs works as before, and the tailnet adapter stays testable under `testcontrol`. Apps get a port rather than a readable name.

The store must follow the [per-app port rules](../spike-findings.md#per-app-ports): each app gets a port from a fixed range, stored with the app in SQLite; a port is retired when its app is removed and is never given to a later app, even one with the same slug, because a reused port would hand the old app's saved data to a new one. The range is fixed because the family grant names it. The wrapper later needs a second port per app. The store's page and `/graphql` stay on 443 only. Callers are still identified by listener and WhoIs ([ADR 0024](0024-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md)).

Cookies are shared between ports (Safari showed it), so an app could read or overwrite any cookie the store set, `__Host-` ones included. The store sets no cookies at all (the family plan's S7), and apps share host-only cookies with each other: [ADR 0029](0029-the-store-sets-no-cookies-and-apps-share-host-only-cookies-across-ports.md) supersedes ADR 0010 for this.

With Tailscale's default policy the owner sets up nothing. With a restricted policy, the one grant from `autogroup:member` to the store's node allows `tcp:443` and the app port range (for example `tcp:8400-8999`), set once.

Still to check: that the one grant alone lets family in, with the allow-all rule off. The spike kept the default policy, so the family plan's S8 checks it by hand.

Two stores on one tailnet would ask for the same name, so the code must use the name Tailscale gives, as it does today.

## Source

[The family security plan](../../plans/family-security-layers.md#decisions), D11.
