# Discovery: family security layers

## Frame

The source is the agreed plan, [Family use: the security layers first](../../plans/family-security-layers.md), not a call transcript.

- **Customer:** the owner, running Humhive on their laptop.
- **End user:** the owner (admin) and the family members invited to the owner's tailnet.
- **Goal and metric:** a family member, signed in as themselves on their phone, opens a Family app and gets "not shared with you" on a Just me app, and the end-to-end tests show a hostile app can't read another app's data, call the store's API or reach the internet.
- **Today's workflow:** before this plan, the skeleton treated every caller as the owner, served every app on one origin and set no CSP; S5 gives each app its own port, and the CSP is still to come.
- **Systems:** Tailscale (tsnet, WhoIs), SQLite, the GraphQL API, the store page.
- **Constraints:** no Tailscale API credentials on the laptop unless Spike S4 needs one; the 100% coverage bar; every protection on by default.
- **Human handoff:** none; the owner is the admin.

## First slice and why

S1 (who's calling): every other layer checks the caller, so identity comes first.

## Feature files

| File | Plan slice(s) | Scenarios |
|---|---|---|
| [`features/who_is_calling.feature`](../../features/who_is_calling.feature) | S1, plus one S2 and one S3 scenario (a caller the store can't identify changing or opening an app) | 8 (6 for S1, two of them outlines with two examples each; an S2 outline; 1 for S3) |
| [`features/app_owners.feature`](../../features/app_owners.feature) | S2, plus one S1 scenario (apps added before owners) | 8 (7 for S2, 1 for S1) |
| [`features/sharing.feature`](../../features/sharing.feature) | S3 | 9 |
| [`features/apps.feature`](../../features/apps.feature) (the nine `@s5` scenarios) | S5 | 9 |
| [`features/letting_someone_in.feature`](../../features/letting_someone_in.feature) | S8 | the scenarios in `letting_someone_in.feature` |

## Assumptions

1. "Gman" (the admin) and "Sam" (a family member) are test personas; any tailnet login works: the scenarios read as one household, not every shape of tailnet (check with: owner).
2. The wordings "not shared with you" and "the store can't tell who you are" are proposals: S3 and S1 settle the final wording with the store page and the MCP reply, which is why the scenarios that use the last are `@assumed` (check with: owner). S3's page says "humhive: that app is not shared with you. If you need it, ask whoever made it to share it with the family." and names no one. The owner confirmed "that app isn't yours; only its owner or the admin can change it" on 19 Dec 2026 (see Answered questions).
3. The admin can open and list every app, Just me ones included (the plan's S3 rule): confirmed by the owner on 19 Dec 2026 (see Answered questions).
4. S6 (CSP) and S7 (cookies) get no godog scenarios: they are response headers and cookie handling, not business behaviour through the GraphQL API, so the plan proves them with unit and Playwright tests (check with: owner).
5. The S5 scenarios leave the address shape open until Spike S4 decides: they can't name the address yet, and when S5 is built the two existing scenarios in `apps.feature` that use `/apps/<slug>/` addresses change too (check with: owner). Decided: each app is on its own port of the store's address ([ADR 0028](../adr/0028-each-app-is-served-on-its-future-frame-port.md)), and S5 built the scenarios with ports.
6. `@pending` scenarios are skipped by godog (`Tags: "~@pending"`): a slice removes the tag from its scenarios when it builds them, so nothing pending runs until then (check with: owner).
7. A tailnet caller WhoIs can't name (a failed lookup, or a tagged device with no login) is refused: the store fails closed rather than treating them as anyone, so they can't update or remove an app either (`who_is_calling.feature`, added in S2 review), nor open one, even a Family app (added in S3 review) (check with: owner).
8. The feature files go over the guide of about five scenarios a file because each one covers a whole slice; splitting them would scatter a slice across files (check with: owner).
9. Only the admin can start letting someone in, and anyone else is told "only the admin can let someone in": inferred because the admin owns the tailnet and is the one who invites, so that scenario is `@assumed` (check with: owner).
10. The store offers one click to turn on HTTPS when it finds certificates off, at the start of "Let someone in", once per tailnet: the owner wants this if the store can get such a link, which S8 checks first on a real tailnet, so the scenario is `@assumed` until that check finds it. [The check by hand](../spike-findings.md#letting-someone-in-check) found the link (check with: owner).
11. When a new person's device joins, the store names who joined, by their Tailscale display name (falling back to the login), as plain text: inferred, so that scenario is `@assumed`; the QR code scenario is the owner's decision (check with: owner).
12. Step (b), showing the family member what they'll see while signing up, is page content with no business behaviour, so it gets a Playwright test in S8, not a godog scenario (check with: owner).
13. Until someone joins, the walkthrough says the store is waiting for them, with a way to start over for a lost or expired link (unused invite links expire after 30 days): inferred, so that scenario is `@assumed` (check with: owner).
14. The store can't know whom the owner expects, so it always names exactly who joined, with Tailscale's link to remove them if it wasn't who the owner expected (say, a leaked link was used by someone else): inferred, so that scenario is `@assumed` (check with: owner).
15. When every app address has been given out, a new app is refused with "the store has given out every app address it has (ports 8400 to 8999) and never gives one out twice, so it can't add a new app, even after removing one; replace an app you no longer need instead, by updating it with the new app": S5 chose the wording, and the owner confirmed it on 21 Dec 2026 (see Answered questions), so that scenario in `apps.feature` is no longer `@assumed`.
16. The `@assumed` scenarios S8 added in review, "I can start over while I wait", "Starting again forgets who joined before", "A joiner with no display name is named by their login" and "I'm shown Tailscale's DNS page when it gives no link to turn on HTTPS", were inferred from the family plan's S8 build notes and the first round of S8 review findings (check with: owner).
17. Those S8 is still adding in review, "I can't let someone in before the store is on my tailnet", "I'm told when the store can't check with Tailscale", "While I wait, I can have them scan the store page's code" and "A restart stops the wait, and I can start over", were inferred the same way, from the plan's S8 build notes and the S8 review findings (check with: owner).

## Answered questions

The owner answered all four on 19 Dec 2026.

1. Should the admin see family members' Just me apps in their list, or only be able to open them when needed? **Listed and openable.** S3's `apps` filter stays as written, and the admin scenario covers both opening and listing a Just me app.
2. What should a family member be told when they try to change someone else's app? **Keep "that app isn't yours; only its owner or the admin can change it".** The three scenarios that use it (two in `app_owners.feature`, one in `sharing.feature`) are no longer `@assumed`.
3. Should a Family app show who owns it? **Yes, for example "Chores, by Sam".** S3's `apps` shows each app's owner, with a new scenario in `sharing.feature`.
4. Is "Family" everyone invited to the tailnet, or a list the owner picks? **Everyone on the tailnet**, as the plan says; no new slice.

### 20 Dec 2026

The owner decided these in a discussion about making it easier to let family in (the family plan's D18 and D19, [ADR 0032](../adr/0032-family-use-a-standard-tailnet.md)).

1. How much may the owner and family do in Tailscale? **Only sign up and install the app.** Humhive assumes a standard tailnet with the default policy and does or guides the rest; at most one click on an admin-console page Humhive opens is fine for now (revised 23 Dec 2026: two clicks, D22). Ease of use weighs heavily against perfect security.
2. Invite family to the tailnet, or share the store machine with them? **Keep invites.** No policy change, tag or added grant: the default policy already lets invited family reach the store, and the owner accepts that they can reach everything else on the tailnet.
3. Should the owner paste the invite link back into Humhive? **No.** One click to make the link in Tailscale's admin console, and the owner sends it themselves. Giving Humhive Tailscale API access to remove that click is for later.
4. How does someone get in? **One step at a time, with the owner beside them**, guided by a "Let someone in" walkthrough: the invite link first, then signing up and installing Tailscale, then, once their device joins, the store page's QR code.
5. A QR code per app, or the store page once? **The store page once**; it lists every Family app shared with them, including ones shared later.

### 21 Dec 2026

1. What should someone be told when the store has given out every app address? **Keep "the store has given out every app address it has (ports 8400 to 8999) and never gives one out twice, so it can't add a new app, even after removing one; replace an app you no longer need instead, by updating it with the new app".** The scenario that uses it in `apps.feature` is no longer `@assumed`.

## Later

- The sandboxed frame and wrapper, with the iPhone storage fix and links moving to the wrapper name.
- The dependency allowlist and vendoring of CDN libraries.
- The upload checks (WebRTC, resource hints, cookies).
- A deploy path for family members (D2).
- Offline (service workers) and an always-on host (D6).
- Staying on the tailnet after a logout.
- S6 (CSP) and S7 (cookies), proved with unit and Playwright tests outside godog.
- Giving Humhive Tailscale API access to remove the invite click.
- Logging in again when the store's node key expires.

## Change log

- 19 Dec 2026: written from the agreed plan; all scenarios pending.
- 19 Dec 2026: review fixes: the owner scenarios split into add, update and remove, with the admin updating and re-sharing anyone's app; refusals with proposed wording tagged `@assumed`; the local-looking caller is now an outline (address and network address); an unidentified caller is refused; the S5 steps name what the app's address is apart from and cover managing the store.
- 19 Dec 2026: the owner answered the four questions: the admin lists and opens every app, a Family app shows its owner (new `sharing.feature` scenario), Family is everyone on the tailnet, and the refusal wording stands (its scenarios are now `@heard`).
- 19 Dec 2026: review fixes: the admin scenario also checks the Just me app is listed; the family-app scenario quotes the owner's answer and checks "Chores, by Gman"; the three refusal scenarios note the owner confirmed the wording.
- 20 Dec 2026: comments removed from the feature files: the owner quotes above `@heard` scenarios are gone, and each decision's source is recorded in the plan or this discovery doc.
- 20 Dec 2026: PR review added an unshare scenario (taking an app back to Just me) and an owner check on the admin updating someone else's app.
- 20 Dec 2026: `@heard` removed; untagged scenarios are the user's decisions, `@assumed` marks inferred ones.
- 20 Dec 2026: S2 review added an `@assumed` outline: a caller the store can't identify can't update or remove an app (assumption 7).
- 20 Dec 2026: the owner's answers on letting family in recorded (a standard tailnet with the default policy, invites kept, one click, a guided walkthrough, the store page once); `letting_someone_in.feature` written for S8 with eight scenarios, and assumptions 9–14 added.
- 20 Dec 2026: S3 built the eight `sharing.feature` scenarios unchanged, and its "not shared with you" page wording is in assumption 2. S3 review added a scenario for an owner with no display name (shown by their login) and an `@assumed` one for a caller the store can't identify opening an app (assumption 7).
- 21 Dec 2026: S5 built the `@s5` scenarios in `apps.feature` with ports as the addresses (assumption 5), and the two existing scenarios there moved to them; S5 added an `@assumed` scenario for a full port range, whose wording is assumption 15.
- 21 Dec 2026: S5 review added four scenarios for old `/apps/<slug>/` links: to an app not shared with me, to an app the store doesn't have, before the store has joined the tailnet, and on the store's laptop; and reworded assumption 15 with a next step.
- 21 Dec 2026: the owner confirmed the full-range wording (assumption 15); its `apps.feature` scenario is no longer `@assumed`.
- 23 Dec 2026: S8's check by hand found Tailscale's link to turn on HTTPS (assumption 10), and the owner kept User Approval on, so letting someone in is two clicks per person (the family plan's D22, [ADR 0036](../adr/0036-invited-family-wait-for-the-owners-approval.md)).
- 23 Dec 2026: S8 review added `@assumed` scenarios to `letting_someone_in.feature` (assumptions 16 and 17); the S8 row no longer gives a count, as the file is still growing.
