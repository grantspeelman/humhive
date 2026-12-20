# Discovery: family security layers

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

| File | Plan slice(s) | Scenarios |
|---|---|---|
| [`features/who_is_calling.feature`](../../features/who_is_calling.feature) | S1 | 6 (two of them outlines with two examples each) |
| [`features/app_owners.feature`](../../features/app_owners.feature) | S2, plus one S1 scenario (apps added before owners) | 8 (7 for S2, 1 for S1) |
| [`features/sharing.feature`](../../features/sharing.feature) | S3 | 8 |
| [`features/apps.feature`](../../features/apps.feature) (the three `@s5` scenarios) | S5 | 3 |

## Assumptions

1. "Gman" (the admin) and "Sam" (a family member) are test personas; any tailnet login works: the scenarios read as one household, not every shape of tailnet (check with: owner).
2. The wordings "not shared with you" and "the store can't tell who you are" are proposals: S3 and S1 settle the final wording with the store page and the MCP reply, which is why the scenarios that use the last are `@assumed` (check with: owner). The owner confirmed "that app isn't yours; only its owner or the admin can change it" on 19 Dec 2026 (see Answered questions).
3. The admin can open and list every app, Just me ones included (the plan's S3 rule): confirmed by the owner on 19 Dec 2026 (see Answered questions).
4. S6 (CSP) and S7 (cookies) get no godog scenarios: they are response headers and cookie handling, not business behaviour through the GraphQL API, so the plan proves them with unit and Playwright tests (check with: owner).
5. The S5 scenarios leave the address shape open until Spike S4 decides: they can't name the address yet, and when S5 is built the two existing scenarios in `apps.feature` that use `/apps/<slug>/` addresses change too (check with: owner).
6. `@pending` scenarios are skipped by godog (`Tags: "~@pending"`): a slice removes the tag from its scenarios when it builds them, so nothing pending runs until then (check with: owner).
7. A tailnet caller WhoIs can't name (a failed lookup, or a tagged device with no login) is refused: the store fails closed rather than treating them as anyone, so they can't update or remove an app either (`who_is_calling.feature`, added in S2 review) (check with: owner).
8. The feature files go over the guide of about five scenarios a file because each one covers a whole slice; splitting them would scatter a slice across files (check with: owner).

## Answered questions

The owner answered all four on 19 Dec 2026.

1. Should the admin see family members' Just me apps in their list, or only be able to open them when needed? **Listed and openable.** S3's `apps` filter stays as written, and the admin scenario covers both opening and listing a Just me app.
2. What should a family member be told when they try to change someone else's app? **Keep "that app isn't yours; only its owner or the admin can change it".** The three scenarios that use it (two in `app_owners.feature`, one in `sharing.feature`) are no longer `@assumed`.
3. Should a Family app show who owns it? **Yes, for example "Chores, by Sam".** S3's `apps` shows each app's owner, with a new scenario in `sharing.feature`.
4. Is "Family" everyone invited to the tailnet, or a list the owner picks? **Everyone on the tailnet**, as the plan says; no new slice.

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
- 19 Dec 2026: review fixes: the owner scenarios split into add, update and remove, with the admin updating and re-sharing anyone's app; refusals with proposed wording tagged `@assumed`; the local-looking caller is now an outline (address and network address); an unidentified caller is refused; the S5 steps name what the app's address is apart from and cover managing the store.
- 19 Dec 2026: the owner answered the four questions: the admin lists and opens every app, a Family app shows its owner (new `sharing.feature` scenario), Family is everyone on the tailnet, and the refusal wording stands (its scenarios are now `@heard`).
- 19 Dec 2026: review fixes: the admin scenario also checks the Just me app is listed; the family-app scenario quotes the owner's answer and checks "Chores, by Gman"; the three refusal scenarios note the owner confirmed the wording.
- 20 Dec 2026: comments removed from the feature files: the owner quotes above `@heard` scenarios are gone, and each decision's source is recorded in the plan or this discovery doc.
- 20 Dec 2026: PR review added an unshare scenario (taking an app back to Just me) and an owner check on the admin updating someone else's app.
- 20 Dec 2026: `@heard` removed; untagged scenarios are the user's decisions, `@assumed` marks inferred ones.
- 20 Dec 2026: S2 review added an `@assumed` outline: a caller the store can't identify can't update or remove an app (assumption 7).
