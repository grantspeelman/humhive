# Family use: the security layers first

**Status:** Agreed · **Last revised:** 20 Dec 2026

## Outcome

The owner can let their family use Humhive: each family member, invited to the owner's tailnet and signed in to Tailscale on their phone as themselves, opens the apps shared with them, and the store keeps each person's apps and data apart. The core security layers are in place before any family member uses it.

**Real problem:** the running skeleton ([first workflow plan](first-workflow-skeleton.md)) treats every caller as the owner, serves every app on one origin and sets no CSP. So any app can read every other app's saved data, any app's script can deploy or remove apps through `/graphql`, and anyone on the tailnet can open and change everything. That's fine for the owner's own trusted apps, not for a household.

**Done when:** a family member, invited to the tailnet and signed in as themselves on their phone, scans the owner's QR code and opens a Family app, and gets "not shared with you" on a Just me app; and the end-to-end tests show a hostile app can't read another app's saved data, can't call the store's API, and can't load from or send to the internet (outside the known WebRTC and host-name gaps in the [threat model](../docs/threat-model.md#threat-table), and top-page navigation and pop-ups until the sandboxed frame arrives).

## Repo context

As of 16 Dec 2026.

- **Stack and layout:** one Go module at the root (`cmd/humhive`, packages under `internal/`: `core`, `gql`, `web`, `sqlite`, `tailnet`, `fake`, `mcpserver`, `storeclient`, `install`, `cli`, `storepage`, `qrcode`, `system`), `schema.graphql` (gqlgen), the Flutter store page in `frontend/`, godog scenarios in `features/`, Playwright tests in `e2e/`. Toolchain pinned in `mise.toml`.
- **Commands:**
  - Go tests: `go test ./...`; coverage: `rake go:cover` (100% statements and branches, with and without `-tags e2e`).
  - Flutter: `rake flutter:cover` (100% of lines), `flutter analyze`.
  - End-to-end: `rake e2e` (Chromium and WebKit, against the `-tags e2e` build with the local fake tailnet).
  - Build: `rake build`. Tooling specs: `rake test`.
  - CI: `.github/workflows/ci.yml`, whose `ci` job is the single required check.
- **Relevant areas today:**
  - `internal/tailnet`: the tsnet adapter, one node, apps at `https://humhive.<tailnet>.ts.net/apps/<slug>/`.
  - `internal/web`: serves apps, manifests, icons and the store page; the `Host` check and the `X-Humhive` header guard on `/graphql`.
  - `internal/core` and `internal/sqlite`: apps, versions, deploy, update, remove; no owner or sharing yet.
  - `internal/fake`: the fake tailnet (`fake.LocalTailnet` for e2e) and other fakes.
  - Callers: `localhost` and tailnet callers are both treated as the owner (D10 of the first plan, [ADR 0018](../docs/adr/0018-localhost-and-tailnet-callers-are-the-owner-for-now.md)); WhoIs isn't used yet.

## Requirements and constraints

- Every protection is on by default; a new app is Just me until its owner shares it.
- The store is the only gate for sharing and ownership (D8, [ADR 0024](../docs/adr/0024-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md)): it must check the caller on every request, apps and API alike.
- No Tailscale API credentials are stored on the laptop, unless Spike S4 picks an option that needs one and the owner agrees to it in the S4 decision.
- The code bar from the first plan stays: godog scenario for every business behaviour through the GraphQL API, 100% Go statements and branches, 100% Flutter lines, Playwright where it reaches the page (AGENTS.md).
- Nothing here should make the later layers (sandboxed frame and wrapper, vendoring, upload checks) harder to add.

## Decisions

These D-numbers collide with the first plan's, so code that cites one names this plan or cites the slice. Architecture decisions are cited by ADR: D4, D7, D8, D9 and D11 are recorded as ADRs 0022–0025, D12 as ADR 0026 and D15 as ADR 0028 (linked in their rows; see the [ADR index](../docs/adr/README.md)), and D1, D2, D3, D5, D6 and D10 keep their numbers.

| # | Decision | Chosen | Over | Who |
|---|---|---|---|---|
| D1 | Family's role | Family members open apps and also deploy their own | The owner deploys and they only open; everyone sees every app | User |
| D2 | How family deploy | Not decided. This plan makes the API ready for identified callers on the tailnet; the deploy path itself is out of scope | Claude Code with `humhive mcp` on their laptops; Claude desktop or claude.ai | User (open question) |
| D3 | What must be in place before family use | Caller identity (WhoIs), owner-only changes, Just me / Family sharing, per-app origins, CSP with inline-script hashes, the store's cookie rules | Everything in the design (frame and wrapper, vendoring, upload checks too); only identity plus CSP | User |
| D4 | How family join ([ADR 0022](../docs/adr/0022-family-join-the-owners-tailnet.md)) | Invited to the owner's tailnet, with Tailscale on their phones | Sharing the store machine with their own tailnets; leaving it to the spike | User |
| D5 | Who may change an app | The person who deployed it owns it; only they can update it, remove it or change its sharing. The admin can do all of that on any app | Anyone can change any app; only the admin changes apps | User |
| D6 | Where the store runs | Stays on the owner's laptop; family open apps while it's awake. Offline and an always-on host are out of scope | An always-on box; adding offline to this plan | User |
| D7 | Each app's name now ([ADR 0023](../docs/adr/0023-each-app-is-served-on-its-future-frame-name.md), superseded) | Replaced by D15 on 20 Dec 2026, once D11 chose ports. It was: each app is served on its future frame name (for example `budget-app`), and links point there. When the wrapper arrives it takes `budget` and links move to it, while saved data stays on `budget-app` | One name now and a data migration later; both names now | User |
| D8 | Sign-in and enforcement ([ADR 0024](../docs/adr/0024-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md)) | Each person signs in to Tailscale with their own account; the store identifies them with WhoIs and enforces sharing and ownership itself. Family reach the store's node through one fixed grant | Everyone on the owner's account; the store editing Tailscale grants through the API; both | User |
| D9 | Who the admin is ([ADR 0024](../docs/adr/0024-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md)) | The tailnet login that joined the store, recorded in SQLite at first join (S1), so the store still knows the admin once its node is tagged and no longer belongs to that login. `localhost` callers count as the admin: a `localhost` caller is a request that arrived on the loopback listener. Callers are identified by the listener they arrived on and WhoIs, never by the `Host` header or the remote address (the e2e fake tailnet also serves on 127.0.0.1, and `allowedHost` accepts `Host: localhost` on the tailnet listener) | n/a | Delegated |
| D10 | Default sharing | Just me; the owner switches an app to Family | Family by default | Delegated |
| D11 | How each app gets its own origin ([ADR 0025](../docs/adr/0025-each-app-gets-its-own-port.md)) | Each app is served on its own port of the store's one tsnet node (for example `https://humhive.<tailnet>.ts.net:8401/`). A different port is a different origin, so `localStorage` and the API stay apart. Cookies are shared between ports, so the store sets none (S7). Chosen 20 Dec 2026 after Spike S4 | One tsnet node per app (a credential or a login link per app, a certificate per app, and every app's name in Certificate Transparency logs); Tailscale Services (each Service defined ahead, tagged hosts, the caller handed over as headers rather than through WhoIs, and no testing under `testcontrol`) | User |
| D12 | How the store migrates its schema ([ADR 0026](../docs/adr/0026-schema-migrations-with-goose.md)) | goose: numbered migrations built into the binary, run when the store opens its database, through `database/sql` on the pure-Go driver | golang-migrate; hand-written `user_version` steps; Atlas; sql-migrate | User |
| D15 | Each app's port now ([ADR 0028](../docs/adr/0028-each-app-is-served-on-its-future-frame-port.md)) | Each app is served on the port that will be its frame's origin once the wrapper arrives, and links and QR codes point there. When the wrapper arrives it gets a port of its own and links move to it, while saved data stays on the frame port. Replaces D7 | One port now and a data migration later; both ports now | User |
| D16 | App CSP before the wrapper | Until the wrapper (and a report endpoint) arrive, every app response sends `frame-ancestors 'none'` plus `X-Frame-Options: DENY`, and the app's CSP has no `report-uri`; the wrapper slice changes `frame-ancestors` to the wrapper's origin | The wrapper's origin now; a report endpoint now | Delegated |

## Assumptions and risks

- **[A1]** Apps already deployed lose their saved data when they move off the shared origin; only the owner's test apps are affected. The old `/apps/<slug>/` links redirect to the new ones. (Affects S5.)
- **[A2]** Invited users show up in WhoIs as their own login, and the one grant lets them reach every port the store serves. Spike S4 confirmed the WhoIs half on a real tailnet: WhoIs named two invited family members' own logins and phones. It kept Tailscale's allow-all policy, so S8's check by hand confirms the one grant alone lets family in. (Affects S1, S3, S5, S8.)
- **[A3]** `localhost` callers (requests that arrived on the loopback listener, as defined in D9 and ADR 0024) are the admin. Other OS users on the laptop can reach `localhost`; accepted, as in the first plan. (Affects S1.)
- **Risk:** the store is the only gate (D8, ADR 0024), so a bug in a check exposes an app. → Every check has a godog scenario, and the end-to-end suite runs a hostile app and two identities.
- **Risk:** a Home Screen icon added on the frame port opens the app without the wrapper once the wrapper arrives (D15, ADR 0028). → For the later frame work to handle (for example a redirect from the frame port when it's opened as the top page).
- **Risk (resolved 20 Dec 2026):** per-app names may need a credential (an OAuth client to mint auth keys) on the laptop. → Spike S4 chose a port per app, which needs none (D11, ADR 0025).
- **Risk:** each invitee gets a personal tailnet of their own at first sign-in, and the Tailscale app then asks them to pick a tailnet; in Spike S4 one invitee's phone joined their own tailnet by mistake ([the finding](../docs/spike-findings.md#per-app-names-spike)). → S8's docs make the picker and the right choice clear; the owner's easy-setup discussion looks for something better.

## Interfaces

- **GraphQL:** a `me` query (who the caller is, and whether they're the admin); each app gains its owner and its sharing (Just me or Family); a mutation to set an app's sharing; `apps` lists only apps the caller can open and shows each app's owner; `deployApp` with a slug and `removeApp` fail for anyone but the owner or the admin.
- **HTTP:** apps are served on their own ports of the store's node (D11, D15; ADRs 0025 and 0028), never on the loopback listener; `/graphql` and the store page answer only on 443; routing is by listener, never by the `Host` header; an app the caller can't open gets a plain "not shared with you" page.
- **MCP:** unchanged tools; replies carry the app's new link.

## Slices

The scenarios for these slices are written in `features/` and tagged `@pending` (godog skips them), plus a tag naming the slice that builds them (`@s1`, `@s2`, `@s3`, `@s5`). A slice removes `@pending` from its scenarios when it builds them. A scenario tagged `@assumed` was inferred and is still to check with the owner; the rest are the owner's decisions. The [discovery doc](../docs/discovery/family-security-layers.md) holds the assumptions behind them and the owner's answers.

- [x] **S1: Who's calling** (thinnest path that proves the idea)
  - Aim: the store knows who each tailnet caller is (Tailscale WhoIs), counts callers on the loopback listener as the admin (D9, ADR 0024), records the admin's login in SQLite at first join, and records an owner for every app (existing apps go to the admin). A `me` query returns the caller, and the store page shows who you're signed in as.
  - Areas: `internal/tailnet` (WhoIs behind the tailnet port), `internal/fake` (identities, "Given I am signed in as …"), `internal/core`, `internal/sqlite` (admin login, owner column and migration), `schema.graphql`, `internal/gql` (resolvers), `internal/web`, `frontend/` (who you're signed in as), `features/`.
  - Done check: new godog scenarios pass under `go test ./...`, including one where a tailnet caller sending `Host: localhost` is not the admin, and one where the store, restarted after its node is tagged, still knows the admin; `rake go:cover` and `rake flutter:cover` at 100%; on a real tailnet, the store page on the owner's phone shows the owner's name.
  - Depends on: none · rests on [A2], [A3]
  - Scenarios: `features/who_is_calling.feature` (all six; the outline with two examples counts as one), and the `@s1` scenario in `features/app_owners.feature` (apps added before owners belong to the admin). The existing scenarios (no one signed in) keep passing because the godog harness and the fake tailnet (`internal/fake`) default to the admin; that default lives only there, never in `internal/tailnet`, where a caller with no WhoIs identity is the admin only if it came in on the loopback listener (the owner WhoIs identifies is still the admin). Build notes: the looks-local outline's network-address example uses a real non-loopback tailnet peer, so WhoIs decides, not the address; "the store can't tell who I am" covers both a failed WhoIs and a tagged device with no login.
- [ ] **S2: Owner-only changes**
  - Aim: updating, removing and redeploying an app by slug work only for its owner or the admin; anyone else is told the app isn't theirs. A new deploy from an identified caller makes them the owner.
  - Areas: `internal/core`, `internal/gql`, `features/`, `internal/mcpserver` (error wording), `internal/storeclient` and `internal/fake` (`fake.StoreAPI`) for the new "not your app" error.
  - Done check: godog scenarios for owner, admin and another family member pass; `rake go:cover` at 100%.
  - Depends on: S1
  - Scenarios: `features/app_owners.feature`, the seven `@s2` scenarios.
- [ ] **S3: Just me / Family**
  - Aim: each app has a sharing setting, Just me by default. The store refuses to serve a Just me app to anyone but its owner and the admin, with a plain "not shared with you" page; `apps` lists only apps the caller can open and shows each app's owner by their Tailscale display name (falling back to the login), as plain text, never HTML (S3's tests include a name with markup in it); the owner switches sharing with a toggle on the store page. With identity (S1), owner-only changes (S2) and sharing built, [ADR 0018](../docs/adr/0018-localhost-and-tailnet-callers-are-the-owner-for-now.md) is marked Superseded by ADR 0024.
  - Areas: `internal/core`, `internal/sqlite`, `schema.graphql`, `internal/gql` (resolvers), `internal/web`, `frontend/`, `e2e/`, `internal/fake` (a second identity in the e2e fake tailnet), `docs/adr/` (ADR 0018's status).
  - Done check: godog scenarios; `rake go:cover` and `rake flutter:cover` at 100%; a Playwright test with two identities in `rake e2e` shows the toggle working and the "not shared with you" page.
  - Depends on: S2
  - Scenarios: `features/sharing.feature` (all eight).
- [x] **Spike S4: per-app names** (timebox: one day)
  - Question: how does each app get its own HTTPS name on a real tailnet (D7, D11; ADRs 0023 and 0025): one tsnet node per app with auth keys from an OAuth client, Tailscale Services, or one node with a port per app? Does an invited user reach it through the one grant, and does WhoIs still identify them there? What does each option cost the owner in setup and secrets? Against the port-per-app fallback, weigh that host-only cookies (`__Host-` included) are shared between ports, so the store could set no cookies at all (S7).
  - Output: a written finding in [`docs/spike-findings.md`](../docs/spike-findings.md) and a decision recorded here and in [ADR 0025](../docs/adr/0025-each-app-gets-its-own-port.md), which becomes Accepted with the chosen option; no code kept.
  - Result (20 Dec 2026): a port per app on the store's one node (D11, ADR 0025), each app on its future frame port (D15, ADR 0028); see [the finding](../docs/spike-findings.md#per-app-names-spike).
  - Depends on: none (can run alongside S1–S3)
  - Unblocks: S5
  - Scenarios: none (spike).
- [ ] **S5: Each app on its own origin**
  - Aim: apps are served on their own ports of the store's node instead of `<slug>-app` names, each on its future frame port (D15, ADR 0028), and links and QR codes point there. Each app's port comes from a fixed range and is stored with the app; a port is retired when its app is removed and is never given to a later app, even one with the same slug, so SQLite keeps a high-water mark or the removed apps' ports. When the range is full, the store refuses the deploy with a clear message ([the per-app port rules](../docs/spike-findings.md#per-app-ports)). `/graphql` and the store page answer only on 443, and routing is by listener, never by the `Host` header. Apps are never served on the loopback listener (127.0.0.1:4747); old `/apps/<slug>/` paths there only redirect to the app's tailnet port. [ADR 0013](../docs/adr/0013-one-tsnet-node-and-one-origin-for-now.md) is marked Superseded by ADR 0028.
  - Areas: `internal/core` (choosing a port and never reusing it), `internal/sqlite` (storing each app's port and the retired ones), `internal/tailnet` (the `Tailnet` port opens and closes a listener per app at run time, not just one Serve), `internal/web` (routing by listener), `internal/fake` (`fake.LocalTailnet` maps each stored app port to a free loopback port), `internal/core` (links), `e2e/`, `docs/adr/` (ADR 0013's status).
  - Done check: godog scenarios (each app has its own private address; old links redirect; the API answers only on the store's name; a removed app's port is never given to a later app, even one with the same slug); a Playwright test deploys a hostile app that tries to read another app's `localStorage` and to call `/graphql`, and both fail; `rake go:cover` and `rake e2e` pass.
  - Depends on: S3, Spike S4 · rests on [A1], [A2]
  - Scenarios: the three `@s5` scenarios in `features/apps.feature`; the two existing scenarios there move to the new addresses. The `@s5` scenarios speak of addresses, not names; S5 checks their wording against ports when it builds them.
- [ ] **S6: CSP with inline-script hashes**
  - Aim: every app response carries a strict Content-Security-Policy (`connect-src 'self'`, no outside scripts, inline scripts allowed by their hashes per [ADR 0009](../docs/adr/0009-hash-based-script-src-for-inline-scripts.md)) and the other strict headers, checked against a named checklist. Known gaps: WebRTC and host-name lookups, and top-page navigation and pop-ups (until the sandboxed frame arrives).
  - Areas: `internal/web` (headers, hashing at serve time from the stored HTML), `e2e/`.
  - Done check: unit tests against the checklist; a Playwright hostile app whose outside fetch, outside script and form post elsewhere are all blocked; a normal sample app still works.
  - Depends on: S5
  - Scenarios: none in godog (unit and Playwright tests).
- [ ] **S7: The store's cookie rules**
  - Aim: the store sets no cookies at all, since apps share its cookies across ports (ADRs 0025 and 0029); keeps no sessions in cookies; and tolerates oversized `Cookie` headers up to a browser's full cookie jar.
  - Areas: `internal/web`, `e2e/`.
  - Done check: unit tests; a Playwright test where an app floods the tailnet-wide cookie jar and the store page and other apps still load.
  - Depends on: S5
  - Scenarios: none in godog (unit and Playwright tests).
- [ ] **S8: Ready for family**
  - Aim: docs for inviting family to the tailnet, tagging the store's node and the one grant to add to the policy file, allowing `tcp:443` and the app port range (family reach only the store's node; the store can't start connections to their devices); the docs explain that each invitee gets a personal tailnet of their own at first sign-in, and which tailnet to pick in the Tailscale app; the family docs say "Just me" means the owner and the admin (anyone on the laptop counts as the admin); the README's "What keeps it safe" and the [threat model](../docs/threat-model.md) say what now holds. The architecture doc's [Family and friends](../docs/architecture.md#family-and-friends) makes inviting to the tailnet the default (D4, ADR 0022); the [UX principles](../docs/ux.md#ux-principles), the [threat table](../docs/threat-model.md#threat-table) and the "Names and access" item in the architecture doc's [Context and containers](../docs/architecture.md#context-and-containers) stop saying Just me / Family maps to Tailscale grants (the store enforces it, D8, ADR 0024). The first plan's "Later slices" security-layers entry and the security-layers item in [`ROADMAP.md`](../ROADMAP.md#now) link to this plan.
  - Areas: `README.md`, `docs/threat-model.md`, `docs/architecture.md`, `docs/ux.md`, `ROADMAP.md`, `plans/first-workflow-skeleton.md`, this plan.
  - Done check (by hand): with Tailscale's allow-all rule off and only the one grant in the policy (A2), a family member, invited and signed in as themselves on their phone, scans the owner's QR code and opens a Family app, and gets "not shared with you" on a Just me app.
  - Depends on: S6, S7
  - Scenarios: none (docs and a check by hand).

## Later slices (agreed out of scope for this plan)

- The sandboxed frame and wrapper (setup b), with the iPhone storage fix and links moving to the wrapper name.
- The dependency allowlist and vendoring of CDN libraries.
- The upload checks (WebRTC, resource hints, cookies).
- A deploy path for family members (D2).
- Offline (service workers) and an always-on host (D6).
- Staying on the tailnet after a logout.

## Open questions

| Question | Why it matters | Who can answer | Blocks |
|---|---|---|---|
| How will family members deploy (D2)? | Until there's a path, only the admin deploys in practice; S2's ownership rules are ready for it | Owner | Nothing in this plan |

## Change log

- 16 Dec 2026: Plan agreed.
- 16 Dec 2026: review fixes (credentials wording, cookies under the port fallback, frame-only gaps, loopback admin, admin recorded at first join, areas and godog checks).
- 19 Dec 2026: revised by S5 of [the split plan](split-brainstorm-into-docs.md): D4, D7, D8 + D9 and D11 are recorded as ADRs 0022–0025 (0025 Proposed until Spike S4), and the plan cites them; D5 and D10 keep their D-numbers, since they are easy to reverse; a note says the D-numbers collide with the first plan's. S3 now marks ADR 0018 Superseded by 0024, and S5 marks ADR 0013 Superseded by 0023. The Done-when, S6 and S8 point at the threat model, the architecture and UX docs and ADR 0009 instead of BRAINSTORM, and S8's checklist pointer names `ROADMAP.md`. Slices and decisions are unchanged.
- 19 Dec 2026: S8's `ROADMAP.md` pointer is now a link (split plan S9).
- 19 Dec 2026: the scenarios are written as pending godog features in `features/` (see the [discovery doc](../docs/discovery/family-security-layers.md)), and each slice names the ones it builds. Review fixes the same day split the owner scenarios and added the admin's, the unidentified caller and the admin re-sharing, and updated the counts.
- 19 Dec 2026: the owner answered the discovery questions: the admin lists and can open every app, Just me ones included; Family apps show their owner, so S3's `apps` carries it; Family is everyone on the tailnet; the refusal wording "that app isn't yours; only its owner or the admin can change it" stands.
- 19 Dec 2026: review fixes: S3's `apps` shows the owner's Tailscale display name (falling back to the login) as plain text, tested with a name with markup in it; S8's family docs say "Just me" means the owner and the admin.
- 20 Dec 2026: PR review added an unshare scenario (taking an app back to Just me) to S3 and an owner check on the admin updating someone else's app; S3 now has eight scenarios.
- 20 Dec 2026: `@heard` removed; untagged scenarios are the user's decisions, `@assumed` marks inferred ones.
- 20 Dec 2026: Spike S4 done. The owner chose a port per app on the store's one node (D11, ADR 0025 Accepted, superseding ADR 0002), and D15 (ADR 0028) replaces D7 (ADR 0023 superseded): each app is served on its future frame port. A2's WhoIs half is confirmed, and its grant half moves to S8's check by hand. The credential risk is resolved, the onboarding risk (each invitee's own tailnet and the tailnet picker) is added, and S5, S7 and S8 follow the decision. The per-app names open question is answered and removed.
- 20 Dec 2026: review fixes: ADR 0029 supersedes ADR 0010 for cookies under ports, and the threat model and the architecture doc's "Names and access" item now say ports, so S8 no longer lists them; S5 retires a removed app's port for good (with a godog scenario), refuses deploys when the range is full, never serves apps on the loopback listener and routes by listener; D8 and D9 say the store's one node.
- 20 Dec 2026: S1 built: the store identifies callers by listener and WhoIs, records the admin at first join and gives every app an owner; the phone check passed on a real tailnet.
- 20 Dec 2026: after review, the store's schema migrations moved to goose (D12, ADR 0026).
- 20 Dec 2026: D16 added: until the wrapper and a report endpoint arrive, the apps' CSP sends `frame-ancestors 'none'` with `X-Frame-Options: DENY`, and no `report-uri` (from building S6).
