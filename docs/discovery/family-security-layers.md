# Discovery: family-security-layers

## Frame

The source is the agreed plan, [Family use: the security layers first](../../plans/family-security-layers.md), not a call transcript.

- **Customer:** the owner, running Humhive on their laptop.
- **End user:** the owner (admin) and the family members invited to the owner's tailnet.
- **Goal and metric:** a family member, signed in as themselves on their phone, opens a Family app and gets "not shared with you" on a Just me app, and the end-to-end tests show a hostile app can't read another app's data, call the store's API or reach the internet.
- **Today's workflow:** the skeleton treats every caller as the owner, serves every app on one origin and sets no CSP.
- **Systems:** Tailscale (tsnet, WhoIs), SQLite, the GraphQL API, the store page.
- **Constraints:** no Tailscale API credentials on the laptop unless Spike S4 needs one; the 100% coverage bar; every protection on by default.
- **Human handoff:** none; the owner is the admin.

## First slice and why

S1 (who's calling): every other layer checks the caller, so identity comes first.

## Feature files

| File | Plan slice(s) |
|---|---|
| [`features/who_is_calling.feature`](../../features/who_is_calling.feature) | S1 |
| [`features/app_owners.feature`](../../features/app_owners.feature) | S2, plus one S1 scenario (apps added before owners) |
| [`features/sharing.feature`](../../features/sharing.feature) | S3 |
| [`features/apps.feature`](../../features/apps.feature) (the three `@s5` scenarios) | S5 |

## Assumptions (say these out loud)

1. "Gman" (the admin) and "Sam" (a family member) are test personas; any tailnet login works: the scenarios read as one household, not every shape of tailnet (check with: owner).
2. The refusal wording "that app isn't yours; only its owner or the admin can change it" is a proposal: S2 settles the final wording with the MCP error (check with: owner).
3. The admin can open and list every app, Just me ones included (the plan's S3 rule): simpler for the admin, less private for family (check with: owner).
4. S6 (CSP) and S7 (cookies) get no godog scenarios: they are response headers and cookie handling, not business behaviour through the GraphQL API, so the plan proves them with unit and Playwright tests (check with: owner).
5. The S5 scenarios leave the address shape open until Spike S4 decides: they can't name the address yet, and when S5 is built the two existing scenarios in `apps.feature` that use `/apps/<slug>/` addresses change too (check with: owner).
6. `@pending` scenarios are skipped by godog (`Tags: "~@pending"`): a slice removes the tag from its scenarios when it builds them, so nothing pending runs until then (check with: owner).

## Questions for the owner, ranked

1. Should the admin see family members' Just me apps in their list, or only be able to open them when needed?: changes S3's `apps` filter and the admin scenario.
2. What should a family member be told when they try to change someone else's app?: the S2 wording, in the store page and the MCP reply.
3. Should a Family app show who owns it?: whether S3's list carries the owner's name.
4. Is "Family" everyone invited to the tailnet, or a list the owner picks?: today's plan says everyone on the tailnet; a list would need its own slice.

## Later

- The sandboxed frame and wrapper, with the iPhone storage fix and links moving to the wrapper name.
- The dependency allowlist and vendoring of CDN libraries.
- The upload checks (WebRTC, resource hints, cookies).
- A deploy path for family members (D2).
- Offline (service workers) and an always-on host (D6).
- Staying on the tailnet after a logout.
- S6 (CSP) and S7 (cookies), proved with unit and Playwright tests outside godog.

## Change log

- 19 Dec 2026: written from the agreed plan; all scenarios pending.
