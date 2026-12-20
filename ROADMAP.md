# Roadmap

What comes next for Humhive, in three horizons rather than dates: **Now** is the work that is planned and starts next, **Next** is what follows once it is done, and **Later** is further off and less certain. An item links to its plan in [`plans/`](plans/) where one covers it. Settled decisions are [ADRs](docs/adr/README.md); the design they serve is in the [docs](docs/README.md).

## Now

- [ ] The security layers: each app on its own origins (the per-app address spike, [step 6](docs/architecture.md#the-original-target-drop-an-html-file): prove each app can get two HTTPS names on a real tailnet, wrapper and `-app` frame, for example as two tailnet nodes or with Tailscale Services; a one-click approve link vs an OAuth client minting keys for tagged nodes vs the fallback of one node with a port per app, where even host-only cookies are shared between ports); the CSP with inline-script hashes; the sandboxed frame and wrapper (setup b); the dependency allowlist and vendoring; the upload checks (WebRTC, resource hints, cookies); the store's cookie rules (`__Host-` cookies only, no cookie-based sessions, oversized `Cookie` headers tolerated, tested up to the browser's full jar size); and sharing (Just me or Family), with tailnet callers identified by Tailscale WhoIs. The [family security plan](plans/family-security-layers.md) covers who's calling, sharing, per-app origins (at first only each app's future `-app` frame name, [ADR 0023](docs/adr/0023-each-app-is-served-on-its-future-frame-name.md); the family plan's Spike S4 picks how, [ADR 0025](docs/adr/0025-how-per-app-names-work.md)), the CSP and the cookie rules; the sandboxed frame, the dependency allowlist and the upload checks are among its later slices.

## Next

- [ ] **The quality suite** ([ADR 0026](docs/adr/0026-quality-requirements-are-godog-scenarios-in-their-own-suite.md)): the `quality/` godog runner and its Rake task; its own CI job in `.github/workflows/ci.yml`, with `@security` and `@privacy` scenarios in the per-PR gate; its first scenarios; the `testdata/malicious/` tests still proving each attempt is blocked, whether or not they move into the suite; `cmd/humhive/release_test.go` covering any new build tag it adds; `quality/**` back in `cucumber_style.md`'s paths and `quality/**/*.feature` in `gherkin_no_comments.md`'s; each testable mitigation in `docs/threat-model.md` linked to its `@security` scenario; and the "until `quality/` exists" Minor clause dropped from `quality-reviewer.md` and the "until then" part from the `AGENTS.md` rule. Coverage is settled: the suite doesn't count toward the 100% ([Testing levels](docs/code-design.md#testing-levels)), and `rake go:cover` already leaves `quality/` out. Since that's CI's only `go test` run, tests in `quality/` gate nothing until the suite's CI job lands, so the `testdata/malicious/` tests stay out of `quality/` until then
- [ ] Write the full build skill and starter HTML file from the packaging spike's findings ([draft rules](docs/spike-findings.md#build-skill-rules); approved library list, CSP, sandbox limits, no cookies); the first build installs a minimal skill
- [ ] **CDN allowlist** (its ADR is written when the allowlist is built): Measure what real apps from claude.ai, ChatGPT and Grok load first, then allow from charts (Chart.js, D3), styling (Tailwind) and UI frameworks (React, Alpine.js)
- [ ] Decide whether the upload check also flags any outside URL in a static app's file, as the [Q4 results](docs/spike-findings.md#data-leaks-q4) suggest; the library allowlist covers CDN scripts only
- [ ] Mock up the "this app was blocked" screen and its paste-back-to-the-assistant suggestion
- [ ] Prototype the QR phone onboarding and the setup checklist the store ticks, and how a user adds the build skill to claude.ai, and the [step 2](docs/architecture.md#the-original-target-drop-an-html-file) check that MagicDNS and HTTPS certificates are on, with a button that opens the admin setting (the first build has `humhive install` and the Tailscale login link)
- [ ] Test phone setup with a non-technical user (iPhone and Android) and time it

The first workflow plan's [later slices](plans/first-workflow-skeleton.md#later-slices-agreed-out-of-scope-for-this-plan), which take in what was the drop page (the security layers among them are under Now):

- [ ] More assistants and platforms: Claude desktop on macOS and Windows; ChatGPT, Grok and Gemini. Find out whether each can call a local tool, or needs a public deploy endpoint
- [ ] iPhone storage: make the app frame's data last on iPhone once the wrapper and frame return; the candidates are the wrapper keeping the data, the Storage Access API, and different names for the wrapper and the frame ([storage finding](docs/spike-findings.md#storage-on-iphone))
- [ ] Staying on the tailnet after a logout: the store only watches the Tailscale login while it first joins; it should notice when the node needs a login again (the machine deleted in the admin console, or its key expired), drop its `ts.net` links, show a new login link on the store page and rejoin
- [ ] Offline: both service workers, cache first and then refresh, with precache lists generated at upload; test an app opens at once against a host that never answers; a way to retire a deleted app's caches and worker (for example 410 → delete caches and unregister, since stale-while-revalidate serves documents from the cache whatever the host answers; the 410 arrives with the background refresh, so the app still shows on that open and is gone from the next)
- [ ] Smaller page downloads: serve the store page's files pre-compressed
- [ ] Live updates on the store page
- [ ] Drag and drop (the drop page: upload, naming, icon and the checks above), the tray app, and the other deploy paths

## Later

- [ ] Network-level controls against the WebRTC and host-name leaks, such as the store's devices resolving only the tailnet and known names; this would apply to all browsing on those devices, and would stop the host-name leak and WebRTC by name but not WebRTC to an IP address (untested) ([Q4 results](docs/spike-findings.md#data-leaks-q4))
- [ ] Agent deploy skill (pushes apps for the store to pull; separate from the build skills), backend tier in sbx with its own build skill and stack templates, data sync
- [ ] Headscale as a self-hosted option for technical users; before offering it, check which of the Tailscale features the store uses (tsnet sign-in, per-app HTTPS names, Tailscale Services, sharing a machine) work with Headscale

**Leaning towards: Go + Flutter as the approved stack for backend apps** (the later-version tier). It is the same stack the store itself is built in, so its templates, testing levels and coverage rules can be reused for the apps users build.

## Done

- [x] Spike packaging ([step 5](docs/architecture.md#the-original-target-drop-an-html-file)): real apps from claude.ai, ChatGPT and Grok under the CSP and sandboxed frame, in desktop Chromium ([Q2](docs/spike-findings.md#do-the-apps-still-work-q2), [Q3](docs/spike-findings.md#install-and-offline-q3), [Q4](docs/spike-findings.md#data-leaks-q4), [backup](docs/spike-findings.md#backup-save)) and on the iPhone ([Q2](docs/spike-findings.md#do-the-apps-still-work-q2), [Q3](docs/spike-findings.md#install-and-offline-q3), [Q4](docs/spike-findings.md#data-leaks-q4), [backup](docs/spike-findings.md#backup-save), [storage](docs/spike-findings.md#storage-on-iphone)), with the CDN libraries they load ([static findings](docs/spike-findings.md#sample-apps-and-libraries-q1))
- [x] Build the first workflow as a running skeleton: the assistant deploys, the app opens on the laptop and the iPhone, update and remove, with `humhive install` and a Playwright test of the whole loop ([plan](plans/first-workflow-skeleton.md))
