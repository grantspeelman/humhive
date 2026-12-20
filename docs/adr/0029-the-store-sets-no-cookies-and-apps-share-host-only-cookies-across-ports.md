# 29. The store sets no cookies, and apps share host-only cookies across ports

Date: 20 Dec 2026

## Status

Accepted

It supersedes [ADR 0010](0010-accept-tailnet-wide-cookies-with-mitigations.md).

## Context

ADR 0010 accepted tailnet-wide cookies with mitigations, the first being that the store's cookies must be `__Host-`, so apps can't read or overwrite them. That relied on each app having its own hostname. Under [ADR 0025](0025-each-app-gets-its-own-port.md) every app is a port of the store's one node, and cookies ignore ports, so host-only cookies, `__Host-` ones included, are shared by every app and the store. Safari showed it in the [per-app names spike](../spike-findings.md#per-app-names-spike) ([storage isolation](../spike-findings.md#storage-isolation)).

## Decision

Accepted, with these mitigations:

- the store sets no cookies at all;
- it does not depend on cookies for sign-in or sessions;
- it tolerates oversized `Cookie` headers, tested up to a browser's full jar (the family plan's S7);
- the build skill says no cookies;
- the upload check's cookie flag is advisory.

**Chosen over:** keeping `__Host-` cookies for the store, which no longer protect them when apps share the store's host.

## Consequences

Still accepted risk, as in ADR 0010: apps exchanging data through tailnet-wide (`Domain=`) cookies, an app planting tailnet-wide cookies that other tailnet services receive, and jar flooding that breaks requests to other tailnet services that do not tolerate oversized `Cookie` headers.

New accepted risk: every app on the store's node, and the store, share host-only cookies, so apps can read and overwrite each other's host-only cookies. The build skill's no-cookies rule and the upload check's advisory flag are the only mitigations; `localStorage` stays per app.

With no cookies of its own, the store has nothing for an app to read, overwrite or evict.

## Source

[The family security plan](../../plans/family-security-layers.md#decisions), D11, after Spike S4; ADR 0010's source, BRAINSTORM.md, decisions table, row "Cookies".
