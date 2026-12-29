# 35. The store notices a join by comparing the tailnet's devices

Date: 23 Dec 2026

## Status

Accepted

## Context

The family plan's "Let someone in" walkthrough (D19, S8) shows the store page's QR code once the new person's device joins the tailnet, and names who joined, since the store can't know whom the owner expects ([ADR 0032](0032-family-use-a-standard-tailnet.md)). The plan keeps Tailscale API credentials off the laptop. The store's node is untagged and owned by the owner, under Tailscale's default policy.

The [letting someone in check](../spike-findings.md#letting-someone-in-check) found that such a node sees every device on the tailnet and its owner's login and display name through the LocalAPI (tsnet's `LocalClient.Status`), with no credential, and that `LocalClient.QueryFeature("serve")` gives Tailscale's link to turn on HTTPS certificates when they're off. Invited users wait for the owner's approval before they can reach any device ([ADR 0036](0036-invited-family-wait-for-the-owners-approval.md)). The store page already asks the store again every few seconds while it waits for the first login (the first plan's D39), and the store has no websockets.

## Decision

When the admin starts letting someone in, the store saves, in memory, the set of devices on the tailnet. While the walkthrough waits, the store page asks the store every few seconds, and the store compares the node's current devices (`LocalClient.Status`, a local call) with that set. The first new device that belongs to a login is the joiner, named by its owner's display name, falling back to the login, and the device's name on the tailnet (the first label of its MagicDNS name, as the admin console shows it), as plain text.

The `Tailnet` port gains separate methods, next to S5's, for listing the devices and for the HTTPS link. The HTTPS link from `QueryFeature("serve")` is offered only if it is an `https` URL on `login.tailscale.com` or `console.tailscale.com`. The links to invite, approve and remove someone are the fixed Users page of the admin console (and the Machines page, to remove a device), so no display name or ID goes into a URL.

**Chosen over:** watching the IPN bus (`WatchIPNBus` with `NotifyPeerChanges`), a background watcher that is no faster, since the page must ask anyway; a GraphQL subscription over a websocket, a new transport for one screen; a Tailscale API credential, which the plan rules out; and an "I'm on Tailscale now" button, which isn't needed, since the store can see devices.

## Consequences

- The store sees joins only while the walkthrough is open, and only once the owner has approved the user. That last part rests on Tailscale's docs (an unapproved user "cannot connect to other devices in the tailnet"): the check didn't watch a live join to confirm that an unapproved user's device is absent from `Status.Peer`. A leaked invite link used later isn't noticed by the store, but the stranger still waits for the owner's approval.
- It names only the first new device; further devices that person signs in on join silently while device approval is off.
- The store refuses to start the walkthrough until its node is on the tailnet, and the store page hides "Let someone in" while the store waits for its first Tailscale login.
- Reopening the walkthrough carries on an unfinished wait with the same saved set; only "Start over" takes a new one.
- The saved set is forgotten when the store restarts; the page notices the restart, says so and offers Start over.
- A device that leaves and rejoins with a new ID counts as a join.
- The same HTTPS link serves `humhive serve` itself: when certificates are off it no longer exits (the first plan's D24) but prints the link once, or the admin console's DNS page if the link fails the check above, and carries on serving once certificates are on.

## Source

[The family security plan](../../plans/family-security-layers.md#decisions), D23, after the [letting someone in check](../spike-findings.md#letting-someone-in-check).
