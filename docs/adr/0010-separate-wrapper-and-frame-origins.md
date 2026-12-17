# 10. Separate wrapper and frame origins per app (setup b)

Date: 9 Dec 2026

## Status

Accepted

## Context

Each app runs in a sandboxed frame inside a wrapper page that the store serves. The packaging spike tried two setups: (a), where the frame has an opaque origin, and (b), where it has an origin of its own. In setup (a) `localStorage` throws, so 12 of 15 sample apps lost or could not save data ([Q2 results](../spike-findings.md#do-the-apps-still-work-q2)).

## Decision

Setup (b), decided 9 Dec 2026: each app gets its own wrapper origin and a separate frame origin (for example `budget` and `budget-app`), with `allow-same-origin` on the frame.

**Chosen over:** the opaque-origin setup (a), which is dropped.

## Consequences

That each app can get its own names with HTTPS on a real tailnet is still to be proven in the per-app address spike (step 6).

On iPhone, the frame's data does not survive closing Safari or the app as built, so this setup needs one of the options in the [storage finding](../spike-findings.md#storage-on-iphone).

## Source

BRAINSTORM.md, decisions table, row "App frame setup".
