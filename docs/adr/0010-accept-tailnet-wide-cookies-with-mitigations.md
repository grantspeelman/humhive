# 10. Accept tailnet-wide cookies, with mitigations

Date: 9 Dec 2026

## Status

Superseded by [0029](0029-the-store-sets-no-cookies-and-apps-share-host-only-cookies-across-ports.md)

## Context

Every host on a tailnet is one site (`ts.net` is on the Public Suffix List), so cookies set for the whole tailnet are shared with every app, the store and other tailnet services ([Q2 results](../spike-findings.md#storage-isolation)). An app cannot read another app's host-only cookies, but it can set cookies for the whole tailnet (`Domain=`) that every other app can read and that the store and other tailnet services receive, and it can fill the cookie jar. `SameSite` doesn't help: apps and the store are same-site.

## Decision

Accepted, decided 9 Dec 2026, with the mitigations and remaining risks in the [threat table](../threat-model.md#threat-table):

- the store's cookies must be `__Host-` (a plain host-only cookie can be shadowed by a same-named `Domain=` cookie);
- it does not depend on cookies for sign-in or sessions;
- it tolerates oversized `Cookie` headers;
- the build skill says no cookies;
- the upload check's cookie flag is advisory.

**Chosen over:** plain host-only cookies for the store; sign-in or sessions that depend on cookies; relying on `SameSite`, which doesn't help.

## Consequences

`__Host-` cookies stop apps reading or overwriting the store's cookies, but neither they nor anything else here stops eviction.

Still accepted risk: apps exchanging data through tailnet-wide cookies, an app planting tailnet-wide cookies that other tailnet services receive, and jar flooding that breaks requests to other tailnet services that do not tolerate oversized `Cookie` headers. Humhive's own server tolerates them; that should be tested up to the browser's full jar size when the store's cookie rules are built.

Cookies ignore ports, so a port-per-app fallback would share even host-only and `__Host-` cookies ([storage isolation](../spike-findings.md#storage-isolation)).

## Source

BRAINSTORM.md, decisions table, row "Cookies".
