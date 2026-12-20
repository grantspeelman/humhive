# 22. Family join the owner's tailnet

Date: 16 Dec 2026

## Status

Superseded by [0032](0032-family-use-a-standard-tailnet.md)

## Context

The owner wants to let their family use Humhive: each family member opens the apps shared with them on their phone, and the store keeps each person's apps and data apart ([the family plan's outcome](../../plans/family-security-layers.md#outcome)). Apps are only reachable on the tailnet ([ADR 0001](0001-tailscale-built-into-the-store-with-tsnet.md)), so family need a way onto it. The architecture doc's [Family and friends](../architecture.md#family-and-friends) table lists the Tailscale options and made sharing the store host the default.

## Decision

Family are invited to the owner's tailnet, with Tailscale on their phones.

**Chosen over:** sharing the store machine with their own tailnets; leaving it to the spike.

## Consequences

Each family member signs in to Tailscale with their own account, so the store can tell them apart ([ADR 0024](0024-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md)). They reach the store's nodes through one fixed grant in the owner's policy file, and the store's nodes are tagged so they can't start connections to family devices; the docs for this come with the family plan's S8.

That invited users show up in WhoIs as their own login, and that the one grant lets them reach every node the store runs, is still to check on a real tailnet, in the family plan's Spike S4 (its A2).

The architecture doc's Family and friends section, which makes sharing the host the default, is updated in the family plan's S8.

## Source

[The family security plan](../../plans/family-security-layers.md#decisions), D4.
