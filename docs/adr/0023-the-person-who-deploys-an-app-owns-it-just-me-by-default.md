# 23. The person who deploys an app owns it; Just me by default

Date: 16 Dec 2026

## Status

Accepted

## Context

Family members open apps and also deploy their own (D1 of [the family plan](../../plans/family-security-layers.md#decisions)). In the skeleton every caller is treated as the owner ([ADR 0018](0018-localhost-and-tailnet-callers-are-the-owner-for-now.md)), so anyone on the tailnet can open and change everything ([the family plan's real problem](../../plans/family-security-layers.md#outcome)). Every protection should be on by default.

## Decision

The person who deployed an app owns it; only they can update it, remove it or change its sharing. The admin can do all of that on any app (D5).

Default sharing is Just me; the owner switches an app to Family (D10).

**Chosen over:** anyone can change any app; only the admin changes apps (D5). Family by default (D10).

## Consequences

The store records an owner for every app; apps deployed before this go to the admin. Who the admin is, and how the store knows who is calling, is [ADR 0025](0025-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md).

A new app is seen only by its owner and the admin until its owner shares it. Sharing is one toggle on the store page ([UX principles](../ux.md#ux-principles)).

Until family members have a way to deploy (D2, an open question), only the admin deploys in practice; the ownership rules are ready for when they do.

## Source

[The family security plan](../../plans/family-security-layers.md#decisions), D5 and D10.
