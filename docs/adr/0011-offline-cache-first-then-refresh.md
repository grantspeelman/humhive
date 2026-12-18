# 11. Offline: cache first, then refresh

Date: 9 Dec 2026

## Status

Accepted

## Context

Many users will run the store on a laptop that sleeps, and an app on the phone's home screen should still open while it does. The service worker must not wait on the network: in Q3 plain network first took 90 seconds to open an app against a host that accepts connections and never answers (a stand-in for an asleep one), and with a 3-second timeout it took 9 seconds ([Q3 results](../spike-findings.md#install-and-offline-q3)).

## Decision

Cache first, then refresh, decided 9 Dec 2026: vendored files and icons are cache first; documents (wrapper and app) open from the cache straight away and refresh in the background (stale-while-revalidate), so a change shows on the next open. Both service workers precache everything at install, the list generated at upload.

**Chosen over:** plain network first; network first with a 3-second timeout.

## Consequences

This strategy itself was not tested in Q3; only network first and a 3-second timeout were ([Q3 results](../spike-findings.md#install-and-offline-q3)).

If the network answers with an error, the cached copy is kept, so a deleted app keeps opening from the cache for good unless the store retires it, for example a 410 that deletes the origin's caches and unregisters the worker. The 410 arrives with the background refresh, so the app still opens once more ([service workers](../spike-findings.md#service-workers)).

## Source

BRAINSTORM.md, decisions table, row "Offline caching".
