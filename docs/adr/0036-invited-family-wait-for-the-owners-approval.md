# 36. Invited family wait for the owner's approval

Date: 23 Dec 2026

## Status

Accepted

It supersedes the "one click per person" of [ADR 0032](0032-family-use-a-standard-tailnet.md): letting someone in is now two clicks per person. The rest of ADR 0032 stands.

## Context

[ADR 0032](0032-family-use-a-standard-tailnet.md) has family invited to the owner's tailnet with one click per person, on the admin-console page Humhive opens, and accepts that whoever first uses an invite link that leaked before it was used gets every family member's reach. The family plan's requirements allowed at most one click on a Tailscale admin-console page.

The [letting someone in check](../spike-findings.md#letting-someone-in-check) found User Approval on in the owner's tailnet, though the owner never turned it on: Tailscale turns it on by default for tailnets created on or after 22 May 2025, and an invited user must then be approved before they can reach any device on the tailnet. So the owner already has a second click per person: Approve, on the Users page, once the person has signed up.

## Decision

Keep User Approval on, as Tailscale sets it. Letting someone in costs the owner two clicks per person: "Copy invite link", with the role left as Member, in the invite dialog on the admin console's Users page, then "Approve" on that page once the person has signed up. The "Let someone in" walkthrough guides both.

**Chosen over:** turning User Approval off once, which keeps one click per person but lets whoever uses an invite link in at once.

## Consequences

- While User Approval is on, a stranger who gets hold of an invite link no longer gets in silently: they wait until the owner approves them. This closes most of the leaked-invite-link risk ADR 0032 accepts, but only while the setting stays on. The owner must still look at whom they approve; the walkthrough names who joined once they're approved.
- One more click per person, and one more step in the walkthrough. The click to turn on HTTPS certificates, once per tailnet, is unchanged.
- Device approval stays off, so further devices an approved person signs in on join silently with the same reach.
- If User Approval is off (turned off by the owner, or a tailnet created before 22 May 2025), whoever uses a leaked invite link gets in at once, as ADR 0032 accepted. Humhive doesn't check the setting, but the walkthrough's invite step tells the owner where to check it (the admin console's User management settings, "Manually approve new users").

## Source

[The family security plan](../../plans/family-security-layers.md#decisions), D22.
