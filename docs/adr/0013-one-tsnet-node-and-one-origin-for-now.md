# 13. Apps are reached through one tsnet node and one origin, for now

Date: 13 Dec 2026

## Status

Superseded by [0028](0028-each-app-is-served-on-its-future-frame-port.md)

This is a "for now" decision. ADR 0023 (each app served on its future frame name) will supersede it, and ADR 0025 will settle how per-app names work.

## Context

The first build needs apps to open on the laptop and the phone over the tailnet. The design gives each app its own HTTPS names (ADR 0002 and [ADR 0008](0008-separate-wrapper-and-frame-origins.md)), but how to get them on a real tailnet is not proven yet.

## Decision

tsnet as **one** tailnet node, with apps at `https://humhive.<tailnet>.ts.net/apps/<slug>/` and a real `ts.net` certificate. All apps share one origin for now ([D3](../../plans/first-workflow-skeleton.md#decisions)).

Replies carry the `localhost` link before the first plan's S4. From S4, they carry only the `ts.net` link; the laptop opens it through its own Tailscale app, which this user has ([D13](../../plans/first-workflow-skeleton.md#decisions)).

**Chosen over:** the host's `tailscale serve` or one tailnet node per app (D3); both links in every reply (D13).

## Consequences

Accepted risk until per-app origins: apps share `localStorage`, and any app's script can call `/graphql` to deploy or remove apps.

## Source

[The first workflow plan](../../plans/first-workflow-skeleton.md#decisions), D3 and D13; BRAINSTORM.md, decisions table, row "How apps are reached, for now".
