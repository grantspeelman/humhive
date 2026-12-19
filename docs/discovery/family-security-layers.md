# Discovery: family-security-layers

Source: the agreed plan, [plans/family-security-layers.md](../../plans/family-security-layers.md). The scenarios below are all tagged `@pending`, so `go test` skips them until their slice lands.

- [features/who_is_calling.feature](../../features/who_is_calling.feature) (S1)
- [features/owner_only_changes.feature](../../features/owner_only_changes.feature) (S2)
- [features/sharing.feature](../../features/sharing.feature) (S3)
- [features/own_address.feature](../../features/own_address.feature) (S5)

Tags: `@heard` means the owner agreed it in the plan (a quote sits above the scenario); `@assumed` means it was inferred, or rests on a decision the plan marks Delegated (D9, recorded as ADR 0024, and D10); `@pending` means not built yet, so the runner skips it; `@S1`–`@S5` name the plan slice that builds it.

The logins in the scenarios (`sam@example.com`, `alex@example.com`) are made-up placeholders for two family members; "the admin" is the login that put the store on the tailnet.

## Frame

- **Customer:** the owner, who runs Humhive on their laptop and has asked for family use.
- **End user:** family members invited to the owner's tailnet, opening apps on their phones; the owner, as the store's admin.
- **Goal and metric:** family can use Humhive with each person's apps and data kept apart. Metric: UNKNOWN; the plan's bar is a by-hand check (a family member opens a Family app and gets "not shared with you" on a Just me app) plus end-to-end tests with a hostile app.
- **Today's workflow:** every caller is treated as the owner, every app is served on one address and there's no CSP, so any app can read others' saved data or change apps, and anyone on the tailnet can change everything.
- **Systems:** the Humhive store (Go, GraphQL API, SQLite), Tailscale (tsnet, WhoIs, the tailnet policy file), the Flutter store page, family members' phones.
- **Constraints:** every protection on by default; the store is the only gate and checks the caller on every request; no Tailscale API credentials on the laptop unless Spike S4 needs one and the owner agrees; the store stays on the owner's laptop; the existing test and coverage bar stays.
- **Human handoff:** the owner invites family to the tailnet, tags the store's nodes and adds the one grant (written up in S8). Anything beyond that: UNKNOWN.

## First slice and why

S1, Who's calling. Every later check (owner-only changes, sharing, the store answering only on its own address) needs the store to know who the caller is and who its admin is, so it's the thinnest path that proves the idea. Its scenarios are in [who_is_calling.feature](../../features/who_is_calling.feature).

## Assumptions (say these out loud)

1. **(Plan A1)** Apps already deployed lose their saved data when they move to their own address; only the owner's test apps are affected, and old links redirect. Trade-off: no data migration to build, at the cost of the owner's test data. Check with: owner.
2. **(Plan A2)** Invited family members show up in WhoIs as their own login, and one grant lets them reach every node the store runs. Trade-off: the whole design rests on it; if wrong, S1, S3 and S5 change. Check with: developer (Spike S4, on a real tailnet).
3. **(Plan A3)** Callers on the laptop itself are the admin, including other OS users on the laptop. Trade-off: simple local use, at the cost of trusting everyone with a login on the laptop. Check with: owner.
4. A family member who tries to change or remove an app that isn't theirs is told it isn't theirs, rather than that no such app exists. Trade-off: clearer for the family, but it tells them the app exists. Check with: owner.
5. The scenarios don't fix the exact wording of "isn't yours" and "not shared with you"; the steps say what the person is told, and the slice picks the words. Trade-off: scenarios survive copy changes, but the wording is left to the developer. Check with: owner.
6. An app titled "Budget" gets the name "budget-app" (D7, [ADR 0023](../adr/0023-each-app-is-served-on-its-future-frame-name.md)). If Spike S4 picks the port-per-app fallback, the first scenario in own_address.feature changes to say so. Trade-off: concrete names now, a rewrite if S4 goes the other way. Check with: developer (Spike S4).
7. The admin can open every app, so the admin's apps list holds everyone's apps, Just me ones included. Trade-off: follows D5 (the admin can do anything on any app), but family members' Just me apps aren't private from the admin. Check with: owner.
8. When the admin updates someone else's app, the app stays that person's, rather than becoming the admin's. Trade-off: the family member keeps control of their app, but the admin can change it under them. Check with: owner.
9. Existing apps going to the admin (S1) is a data migration, so it's covered by a unit test of the SQLite migration rather than a scenario, which would need a store from before the migration. Trade-off: the rule isn't stated in the store's language. Check with: developer.
10. S5 rewrites the live scenarios in [apps.feature](../../features/apps.feature) and [update_remove.feature](../../features/update_remove.feature) that check `/apps/<slug>/` addresses, since apps move to their own address. S5 also moves the steps that open an app, and so the sharing scenarios, to the app's own address, so sharing is checked there; an old `/apps/<slug>/` link to a Just me app only redirects and never serves the app on the store's name. Trade-off: those scenarios change in the same slice as the move. Check with: developer.
11. A tailnet caller the store can't tie to a person (for example a tagged device with no person's login) is turned away: it isn't the admin and can't add or change apps. The store fails closed. Trade-off: safe by default, but a shared or tagged device in the house can't use the store. Check with: owner.
12. The store checks the caller for an app's Home Screen name and icons as well as for the app itself, so a family member can't add someone else's Just me app to their Home Screen. Trade-off: an app's name and icon don't leak, at the cost of a check on every file the store serves. Check with: developer.

## Questions for the customer, ranked

1. **How will family members deploy (D2)?** Changes whether S2's ownership rules get used by family in practice, and what deploy path (and its own scenarios) comes later.
2. **Which per-app name approach (D11, [ADR 0025](../adr/0025-how-per-app-names-work.md))?** Answered by Spike S4. Changes the wording of own_address.feature, how S5 is built, and whether a credential lives on the laptop.
3. **Should the admin see family members' Just me apps?** Changes what the apps list returns for the admin, and the sharing scenarios.
4. **Should someone be told an app exists when it isn't theirs?** Changes the error for removing or redeploying someone else's app (assumption 4).
5. **What exactly should "not yours" and "not shared with you" say?** Changes only the messages and the steps that check them.

## Later

- Spike S4 (per-app names) has no scenarios: it's a timeboxed spike with a written finding.
- S6 (CSP with inline-script hashes) and S7 (the store's cookie rules) get no godog scenarios: they're HTTP headers and cookies, checked by unit and Playwright tests as the plan says.
- S8 (ready for family) is docs and a by-hand check.
- The plan's later slices: the sandboxed frame and wrapper, the dependency allowlist and vendoring, the upload checks, a deploy path for family members (D2), offline and an always-on host (D6), and staying on the tailnet after a logout.

## Change log

- 17 Dec 2026: Scenarios written from the agreed plan, all @pending.
- 17 Dec 2026: review fixes (placeholder logins for each person, @assumed for scenarios resting on delegated decisions, the owner's share as an action, a laptop-added app replacing the migration scenario, S5's rewrite of the live address scenarios).
- 19 Dec 2026: brought in step with the revised plan, which records D7, D9 and D11 as ADRs 0023–0025; the scenarios and assumptions are unchanged.
- 19 Dec 2026: review fixes (scenarios for the owner and the admin opening a Just me app, the admin sharing and updating anyone's app, making an app Just me again, the Home Screen name and icons, one app's address not showing another, and a caller the store can't identify being turned away; assumptions 8, 10, 11 and 12).
