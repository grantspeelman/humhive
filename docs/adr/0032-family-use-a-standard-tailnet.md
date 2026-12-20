# 32. Family use a standard tailnet: invited with one click, no policy change

Date: 20 Dec 2026

## Status

Accepted

Supersedes [ADR 0022](0022-family-join-the-owners-tailnet.md), and the restricted-policy grant in [ADR 0025](0025-each-app-gets-its-own-port.md)'s consequences.

## Context

[ADR 0022](0022-family-join-the-owners-tailnet.md) has family invited to the owner's tailnet, and expects the store's node to be tagged and family to reach it through one fixed grant the owner adds to their policy file ([ADR 0024](0024-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md)). [ADR 0025](0025-each-app-gets-its-own-port.md) says that, with a restricted policy, that grant allows `tcp:443` and the app port range, and leaves the check that the grant alone lets family in to the family plan's S8. That asks the owner to edit Tailscale's access controls, and tags must be declared in the policy file before they can be used ([Tailscale: tags](https://tailscale.com/kb/1068/tags)).

Humhive's owners and family are not technical. Ease of use is a major goal and weighs heavily against perfect security ([the family plan's requirements](../../plans/family-security-layers.md#requirements-and-constraints)). The only things they do in Tailscale are sign up and install the app. Humhive assumes a standard tailnet with Tailscale's default policy and settings, and does or guides everything else; at most one click on a Tailscale admin-console page that Humhive opens for them is acceptable for now.

A new tailnet's default policy allows `"src": ["*"]` to `"dst": ["*:*"]`, which lets all devices in the tailnet reach all other devices ([Tailscale: sample policies](https://tailscale.com/kb/1192/acl-samples)). Spike S4 ran on the owner's real tailnet with that default policy and an untagged node: two invited family members reached port 443 and two app ports, each with a valid certificate, and WhoIs named each one's own login ([the per-app names spike](../spike-findings.md#per-app-names-spike)). External invite links are made in the admin console, are used once, and expire after 30 days unused ([Tailscale: invite any user](https://tailscale.com/docs/features/sharing/how-to/invite-any-user)).

## Decision

Family use the owner's tailnet as Tailscale sets it up, with no policy-file change, no tag and no added grant:

- Family are invited to the owner's tailnet, with Tailscale on their phones, as in ADR 0022. Humhive opens Tailscale's admin-console page for inviting users; the owner makes the invite link there with one click and sends it themselves.
- Family reach the store through the default policy's allow-all rule. That rule is the "one fixed grant" of ADR 0024; the owner adds nothing.
- The store's node is not tagged, so it keeps belonging to the owner's login.

**Chosen over:** a policy-file snippet with a `tag:humhive` tag owner and a grant to `autogroup:member`, pasted by the owner into Access controls; sharing the store machine with family (one reusable link, and family reach only the store, but the owner kept invites); a short-lived API token pasted at setup; a stored policy-editing credential.

## Consequences

Accepted risks:

- Under the default policy every device on the tailnet can reach every other device on all ports, in both directions: the owner's devices, the store, and every family member's devices, which can also reach each other. So invited family can reach everything on the owner's tailnet, not just the store, and the store's node can start connections to their devices. Family can also reach any home network the owner has shared through a subnet router, and possibly use an exit node the owner runs (still to check).
- A compromised family device, or whoever first uses an invite link that leaked before it was used, gets that same reach.
- Per Tailscale's defaults, device approval is off, so further devices a family member signs in on join silently with the same reach ([Tailscale: device approval](https://tailscale.com/kb/1099/device-approval); S8's check confirms this if unsure). The walkthrough names only the first.
- The owner picks the invitee's role on the invite page. An Admin could change the policy and remove devices, the store included. S8's walkthrough tells the owner to leave the role as Member.
- Mitigation is partial: if S8's check finds the store can see a device join, the walkthrough names who joined, with Tailscale's link to remove them, but only while the walkthrough is open. It won't notice a leaked link used later within the 30 days, or a join the owner reports with the "They're on Tailscale now" fallback.

All accepted for ease of use. The store still enforces sharing and ownership itself (ADR 0024). The threat model's planned protection, a tagged store host that can't start connections to the owner's other devices, no longer holds; S8 rewrites it as an accepted risk.

What changes:

- Humhive gives no grant snippet for a restricted policy, and S8 no longer checks that the grant alone lets family in: this replaces that point of ADR 0025. The rest of ADR 0025 stands, including the fixed port range.
- The owner makes two kinds of click: one per tailnet, to turn on HTTPS certificates if they're off, offered at the start of "Let someone in"; and one per person, to make that person's invite link.
- Tailscale's free Personal plan allows up to 6 users ([Tailscale pricing](https://tailscale.com/pricing)), so the owner plus five family members.
- No Tailscale API credentials are needed. Removing the invite click would need one: the docs read on 20 Dec 2026 show no invite endpoint, scope or third-party consent flow, an access token lasts at most 90 days, and an OAuth client secret doesn't expire.
- Spike S4 chose a port per app on the store's one node (ADR 0025), so nothing needs a tagged node. If a later change brings back tagged nodes, it needs a tag declared in the policy file, so it goes against this decision: it brings back a policy-file change, needs the owner's agreement, and a new ADR supersedes this one.

Open checks, by hand at the start of the family plan's S8, on a real tailnet with the default policy and an untagged store node:

- Can the store get Tailscale's link to turn on HTTPS certificates, which are off until an admin enables them ([Tailscale: enabling HTTPS](https://tailscale.com/kb/1153/enabling-https))?
- Does the store's node see a new person's device join without an API credential? If not, the owner tells the walkthrough the person has joined instead.
- Does the default policy let family use an exit node the owner runs ([Tailscale: sample policies](https://tailscale.com/kb/1192/acl-samples))?
- Is device approval off by default, as above?

MagicDNS is on by default for tailnets made since 20 Oct 2022 ([Tailscale: MagicDNS](https://tailscale.com/kb/1081/magicdns)).

Later work:

- The family plan's S8 builds the guided "Let someone in" walkthrough on the store page and updates the architecture doc and threat model.
- Giving Humhive API access to remove the invite click is a later slice, and it revisits the plan's no-credentials requirement.
- When the store's node key expires (180 days by default, [Tailscale: key expiry](https://tailscale.com/kb/1028/key-expiry)), Humhive shows its "Log in to Tailscale" banner again; a later slice.

## Source

[The family security plan](../../plans/family-security-layers.md#decisions), D18 (and D4).
