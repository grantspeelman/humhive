# 37. The store keeps Go's default 1 MiB header limit

Date: 23 Dec 2026

## Status

Accepted

It supersedes [ADR 0029](0029-the-store-sets-no-cookies-and-apps-share-host-only-cookies-across-ports.md)'s mitigation that the store tolerates oversized `Cookie` headers up to a browser's full jar.

## Context

Cookies ignore ports, so every app on the store's node shares the store's cookies, and an app can fill the browser's cookie jar for the site; every request to the store and to every app then carries it ([ADR 0029](0029-the-store-sets-no-cookies-and-apps-share-host-only-cookies-across-ports.md)). ADR 0029 says the store tolerates oversized `Cookie` headers, tested up to a browser's full jar (the family plan's S7). A Go server turns away request headers bigger than its limit with 431; by default that's 1 MiB (`http.DefaultMaxHeaderBytes`).

Building S7 measured how big the jar gets:

- Chromium keeps at most 180 cookies per site (Firefox's default cap is the same), each a name and value of up to 4 KiB, so a full jar makes a `Cookie` header of about 720 KiB, which fits.
- Playwright's WebKit on Linux (libsoup) kept every one of 3000 cookies of 4 KiB. 250 made a header of about 1001 KiB, which the store answered; 400, about 1.56 MiB, got 431; 3000 got the connection reset.
- Whether the iPhone's Safari (CFNetwork) caps the jar is unconfirmed; Apple publishes no limit.

## Decision

The store's servers, on the loopback listener and on the tailnet, keep Go's default 1 MiB header limit. It holds a full Chromium or Firefox jar, and about 250 WebKit cookies of 4 KiB. An app that sets more in WebKit makes every request to the store and to every app on the node fail with 431 in that browser, until the person clears the site's data. Accepted: no finite limit stops a hostile app that keeps adding cookies, and a higher one would cost memory per request without closing the risk.

**Chosen over:** raising the limit, for example to 8 MiB, which holds more WebKit cookies but is still finite, so a hostile app can still outgrow it.

## Consequences

The store sets no limit of its own, so there's nothing to keep in step across its servers; tests check that a full Chromium jar fits under `http.DefaultMaxHeaderBytes` and that a default server answers it.

New accepted risk: in a browser with no per-site cookie cap, WebKit as measured, an app can flood the jar past 1 MiB and lock the person out of the store and every app on the node in that browser until they clear the site's data. The build skill's no-cookies rule and the upload check's advisory cookie flag are the only mitigations. A Playwright test (`e2e/tests/cookies.spec.ts`) shows both sides in WebKit: a jar under the limit still works, and one past it gets 431.

If the iPhone's Safari turns out to keep as many cookies as Playwright's WebKit, this risk reaches the family's phones; that's still unconfirmed.

## Source

[The family security plan](../../plans/family-security-layers.md#decisions), D24, the owner's choice while S7 was built.
