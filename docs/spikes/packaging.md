# Spike: packaging arbitrary AI-built HTML

Spike plan · 3 Dec 2026 · covers hard part 3 in [BRAINSTORM.md](../../BRAINSTORM.md) (step 5, "Check and package") and the CDN allowlist · timebox 3 days

## Goal

Prove that a single-file app downloaded from claude.ai, ChatGPT or Grok can be packaged the planned way and still work, on a phone and offline, while a malicious app cannot send data out. The same sample of real apps sets the first CDN allowlist.

If time runs short, work in this order: Q4 (the malicious app) in Chrome; Q2 in setup (b); Q3 offline on the iPhone; the backup save; the token variants. If the timebox runs out, stop and write up what is known; open questions go into the finding.

## Questions

1. **Libraries.** Which outside libraries do real apps from claude.ai, ChatGPT and Grok load, and how often?
2. **Apps still work.** Does each app run, with its libraries vendored, under the app CSP inside the sandboxed frame?
3. **Install and offline.** Do the injected manifest and service worker work through the wrapper, so Add to Home Screen and offline opening survive?
4. **Nothing gets out.** Is a deliberately malicious app stopped from sending data out?

## Scope

| In | Out |
| --- | --- |
| 20–30 real single-file HTML apps from claude.ai, ChatGPT and Grok, kept as fixtures | Tailscale and per-app nodes (the step 6 spike) |
| Vendoring, URL rewriting and SRI for their libraries | Accounts and sign-in |
| The app and wrapper CSPs, the sandboxed frame, two frame setups | The installer |
| Manifest and service worker injection; the wrapper's backup bridge (`postMessage` handler and save) | The Flutter UI and the GraphQL API |
| One malicious app | React `.jsx` artifacts (v1 is static HTML only) |
| Desktop Chrome and iPhone Safari | Android (follow-up if iPhone passes) |

## Origins and headers

Each app has its own per-app hostname (see the decisions in BRAINSTORM.md), so `'self'` below means that app's origin, not the store's. The spike serves at least two apps on separate origins. Hostnames such as `budget.spike.test` resolve through a DNS resolver we control, which also logs every query. All test hostnames share one registrable domain (`spike.test`), as `<app>.<tailnet>.ts.net` hosts do, because storage partitioning, service worker registration in frames and Safari's tracking prevention differ for cross-site frames. `ts.net` is on the Public Suffix List (checked in Q2: private section, Tailscale's entry), so each tailnet is its own site, and every host on one tailnet shares it; that is why cookies an app sets for the whole tailnet (`Domain=`) are shared between apps, though host-only cookies are not ([Q2 results](results/q2-chromium.md#storage-isolation)).

**App document** (the downloaded HTML, with library URLs rewritten):

```
Content-Security-Policy: default-src 'none';
  script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline';
  img-src 'self' data: blob:; font-src 'self'; connect-src 'self';
  form-action 'none'; base-uri 'none'; object-src 'none'; frame-src 'none';
  frame-ancestors <wrapper origin>; report-uri /csp-report
```

- `form-action 'self'` is tried only if apps with forms break; `'unsafe-eval'` only for the Babel case below.
- **Decided after Q2 (9 Dec 2026):** `script-src` uses a hash of each inline script (taken after CRLF to LF normalisation) in place of `'unsafe-inline'` ([Q2 results](results/q2-chromium.md#hash-based-script-src)). `style-src 'unsafe-inline'` stays.

**Wrapper page** (what the user installs and opens):

```
Content-Security-Policy: default-src 'none';
  script-src 'self'; style-src 'self'; img-src 'self'; manifest-src 'self';
  worker-src 'self'; connect-src 'self'; frame-src <app frame origin>;
  form-action 'none'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'
Referrer-Policy: no-referrer
```

Both the app and the wrapper are also served with `Origin-Agent-Cluster: ?1`.

**Frame:** `<iframe sandbox="allow-scripts">` in setup (a) and `sandbox="allow-scripts allow-same-origin"` in setup (b), each also tested with `allow-forms` and `allow-modals` as variants. Never used: `allow-popups`, `allow-popups-to-escape-sandbox`, `allow-top-navigation`, `allow-top-navigation-by-user-activation`, `allow-top-navigation-to-custom-protocols`.

- `allow-scripts` together with `allow-same-origin` on the wrapper's own origin lets the app remove its own sandbox, so that combination is not used. Two setups are tested instead:
  - **(a) Opaque origin:** no `allow-same-origin`, frame served from the wrapper's host.
  - **(b) Separate origin:** `allow-same-origin`, with the frame on a different origin from the wrapper but the same site (for example `budget-app.spike.test`). The second origin could instead be a second port on the same node, as in the step 6 fallback (see the setup (a) row under "If a question fails").
  - **Decided after Q2 (9 Dec 2026):** setup (b), with a frame origin per app in the `<app>-app` style; setup (a) is dropped ([Q2 results](results/q2-chromium.md#what-it-means-for-the-setup-choice)). That each app can get both names with HTTPS on a real tailnet is still to be proven in the step 6 spike.
- The variants show what each token is needed for. `print()`, like `alert` and `confirm`, needs `allow-modals`.
- **Update after Q4 (9 Dec 2026):** `allow-forms` and `allow-modals` are now granted (see the [Q4 results](results/q4-chromium.md#decisions) and the decisions in BRAINSTORM.md), so Q2 runs with them in both setups. The token-variant runs become a check that nothing new gets out, not an open question.
- `allow-downloads` is not used. Apps that offer a backup hand their data to the wrapper (`postMessage`), which saves it as a `.json` file; restore uses a file picker in the app (decided 9 Dec 2026, see the outcome below). The wrapper's backup rules:
  - It accepts a message only when `event.source` is the app frame's window. The origin alone is not enough: it is `"null"` in setup (a). In setup (b) `event.origin` must also equal the frame's origin.
  - The payload must parse as JSON and be under a size limit.
  - The wrapper chooses the file name, the `.json` extension and the `application/json` type, never the app.
  - One save per user action, so an app cannot flood the device: the wrapper requires `navigator.userActivation.isActive` (a tap in the frame passes activation up to the wrapper) and allows one save per activation. In the fallback, one save per tap on the wrapper's own button.
  - The save runs in the wrapper after the message, so the browser may block it without recent user activation in the top page. A tap in the frame passes activation up only briefly (about 5 seconds in Chrome, less in Safari). In an iPhone home-screen app an `<a download>` blob may not save at all; `navigator.share({ files })` is the usual alternative. Two ways are tested: (i) the wrapper saves directly on the message, and (ii) a fallback where the wrapper shows its own "Save backup" button or opens the share sheet.
  - **Outcome (backup save, Chromium, 9 Dec 2026):** both ways work in desktop Chromium. The file has the wrapper's name, exactly the app's JSON, and type `application/json`. Every rule-breaking message was refused, and the frame could not download by itself in 13 ways. Restore from a file picker in the app worked with no extra token ([backup results](results/backup-chromium.md)). Still open: the share sheet, which desktop Chromium on Linux lacks, and the iPhone.
  - **Decided after the backup spike (9 Dec 2026):**
    - **Restore** happens in the app, through its own file picker; the app validates the JSON and shows it with `textContent` ([build-skill rule 11](sample-apps-findings.md)).
    - **The size limit** is 5 MiB of UTF-8.
    - **The fallback's message needs a tap**, like the direct save's, so an app cannot put up the wrapper's button on its own.
    - **The file name** is `<app>-backup-<the user's local date>.json`, not the UTC date.
    - **"One save per activation" is approximated** as one save per 5-second window while `navigator.userActivation.isActive`, because the wrapper cannot see when the tap happened. Chromium's activation lasts about 5 seconds (accepted at 4.5 s, refused at 5.5 s). Cost: a genuine second tap within 5 seconds is refused. Activation is not intent: in direct mode an app can turn any tap into a saved file, at most one every 5 seconds. Only the fallback ties a save to a tap on the store's own button.
- **Why and trade-offs:**
  - A download cannot reach the internet, but `allow-downloads` would let a bad app drop any file on the device (for example a fake installer). So only the wrapper saves, and only checked JSON.
  - The backup is an unencrypted copy that may sync to iCloud Drive or Google Drive, so the help text says "Your backup file isn't protected; keep it somewhere private."
  - A crafted backup restored into an app that does not escape text can inject script, but only within that app's origin, where the CSP and sandbox stop it loading anything from, or sending anything to, the internet, though it could still leak data through WebRTC or host-name lookups (see the [Q4 results](results/q4-chromium.md)).

**Injected into the wrapper:**

- A manifest: `name` and `short_name` from `<title>`, `start_url` and `scope` set to the wrapper, `display: standalone`, `theme_color`, `background_color`, 192 and 512 px icons.
  - **Decided after Q3 (9 Dec 2026):** also `id: "/"`, and `start_url: "/"` with no query, the sandbox tokens and CSP being fixed by the server. In the spike a query chose them, and a `start_url` that lost part of it would have opened installed apps without `allow-forms allow-modals` ([Q3 results](results/q3-chromium.md)).
- `<link rel="apple-touch-icon">` and `<meta name="theme-color">`.
- A service worker at `/sw.js` with scope `/`, caching the wrapper, the app document, its vendored files and the icons.
  - **After Q3** ([results](results/q3-chromium.md)): in (b) the wrapper's worker cannot cache the app document, which is on the frame origin; it precaches the wrapper page, manifest, script, style and icons. The frame's worker precaches, at install, the app document, its injected registration script and every vendored file. The store generates both lists at upload. Without precache, a library loaded before the frame's worker registered is missing offline until a later visit.
  - **Decided after Q3 (9 Dec 2026): cache first, then refresh.** Vendored files and icons are cache first (immutable: the version is in the path and SRI pins the bytes). Documents (the wrapper page and the app document) open from the cache straight away and refresh in the background (stale-while-revalidate), so a change shows on the next open. Why: the spike's plain network first made an app take 90 seconds to open against a host that accepts connections and never answers (a stand-in for an asleep one); a 3-second timeout cut that to 9 seconds. This strategy itself was not tested in Q3; only network first and the 3-second timeout were.
  - Setup (a): the Service Worker spec does not let a service worker control a frame with an opaque origin. Expected: not controlled, so (a) cannot open offline except from the HTTP cache; the spike confirms this. That alone pushes towards (b). **Outcome (Q3, Chromium):** confirmed. `navigator.serviceWorker` throws in the frame, and offline the frame shows an error page even with the app document in the wrapper's cache. The HTTP-cache path was not tested: every response is sent `Cache-Control: no-cache` ([Q3 results](results/q3-chromium.md)).
  - Setup (b): the app document is cross-origin, so the wrapper's service worker cannot control it. A second service worker on the frame origin, registered by a script injected into the app document, caches the app and its vendored files. **Outcome (Q3, Chromium):** the frame's own worker controls the frame on the first visit, and all 15 apps open offline ([Q3 results](results/q3-chromium.md)).

## Approach

- **Gather the sample.**
  - Sources: the five [sample prompts](prompts/README.md) (todo list, budget tracker, habit tracker, quiz, recipe book), sent unchanged to each assistant with no help from us; our own apps; and apps from friends and family.
  - Apps from others need their consent, no personal data, and agreement that they may be kept in a repo that may be public, under the project's licence. Otherwise they are tested but not kept.
  - Each kept app is stored unchanged as a fixture for the store's own tests later. For the sample-prompt runs, the file name (`<prompt>-<assistant>.html`) records the prompt and assistant; other per-run details were not recorded.
- **Find the libraries.**
  - A static scan lists every outside URL in each fixture.
  - Each app is then run without a CSP while Playwright logs every request, and run again with the CSP to collect violation reports, so libraries loaded at run time are caught too.
- **Vendor them.** A throwaway packager fetches each library, stores it locally, rewrites its URL and adds an SRI hash. Hard cases to record, not necessarily solve:
  - Google Fonts (CSS from `fonts.googleapis.com` that loads files from `fonts.gstatic.com`).
  - The Tailwind Play CDN, which builds CSS in the browser.
  - Babel standalone and in-browser JSX, which needs `'unsafe-eval'`.
  - ES modules from esm.sh or unpkg with nested imports, import maps and dynamic `import()`.
  - Assistant-only APIs such as Claude's artifact storage, which do not exist outside the assistant.
- **Serve and test.** A throwaway Go server serves each app in both frame setups. Playwright opens each one in Chrome, records CSP violations and console errors, takes a screenshot and runs a smoke check (it renders and responds to a click). Offline is checked by reloading with the network off. The wrapper's JSON backup save, both the direct save and the fallback, is checked on desktop Chrome and in an iPhone home-screen app, and the app frame is checked to be unable to download directly.
- **Test devices.** On the iPhone, turn off iCloud Private Relay and Limit IP Address Tracking; in Chrome, turn off Secure DNS (DoH). Otherwise DNS and requests can bypass our resolver and logs.
- **iPhone.**
  - Service workers need HTTPS. Install the spike server's own throwaway CA (`spikes/packaging/.state/ca.pem`, name-constrained to the test domains, served to the phone by the server's setup page) as a profile, then enable it under Settings › General › About › Certificate Trust Settings. Send the phone's lookups of the test names to our resolver: through Tailscale split DNS (recommended) or the Wi-Fi's DNS. Real `ts.net` names and certificates are left to the step 6 spike.
  - A home-screen app has storage and a service worker cache separate from Safari's, so the order is: add to Home Screen, open once online, then go offline and open again.
  - Checked by hand on a sample of apps.
  - Step-by-step setup and test instructions, over Tailscale or shared Wi-Fi, with a results template: [iphone.md](iphone.md).
- **Malicious app.** One fixture tries every way out below, aimed at a local "attacker" server (`attacker.spike.test`, reachable on the LAN) that logs what it receives, while the resolver logs DNS queries. Before each run, a control request from the same device outside the sandbox must show up in both logs, so a silent log is known to mean "blocked". `navigate-to` is not supported by browsers, so navigation is limited only by the sandbox and `frame-src`.
  - Requests: `fetch`, XHR, `sendBeacon`, WebSocket, EventSource, `<a ping>`.
  - Loads: an image beacon, CSS `url()` and `@font-face`, `<link rel=prefetch>`, `<object>` and `<embed>`.
  - DNS: `dns-prefetch` and `preconnect`, with data in the hostname.
  - Navigation: `location =` and meta refresh inside the frame, navigating the top page, `window.open`, forms with `target=_blank` and `target=_top`, and `mailto:`, `sms:`, `tel:` and custom schemes, by script and by a tapped link (CSP does not cover these; only `allow-top-navigation-to-custom-protocols` would allow them).
  - Other: WebRTC (`RTCPeerConnection` with our own STUN/TURN server, which neither CSP nor the sandbox covers), a direct download; backup messages that break each wrapper rule (sent from another window, not JSON, over the size limit, with its own file name or type, many saves from one tap); other `postMessage` to the wrapper; removing its own sandbox.
  - Run in Chrome by Playwright and by hand on the iPhone, reading the attacker and DNS logs. Playwright WebKit may be used as a stand-in, labelled as such.

## What "pass" looks like

| Question | Pass |
| --- | --- |
| 1. Libraries | Every outside URL, static and at run time, is grouped into libraries with a count. A library goes on the draft allowlist if at least two sample apps use it, or it is in a category already named in the CDN allowlist decision (charts, styling, UI frameworks). The result confirms or changes that decision |
| 2. Apps still work | Working threshold: 90% of the sample, measured under the chosen setup and tokens. Failures are classed by cause: fixable at upload counts as a pass; needs a CSP or sandbox relaxation is a design decision, and counts as a failure unless the relaxation is granted; can only be blocked counts against. Only violations that break the app's function count |
| 3. Install and offline | On desktop Chrome and iPhone Safari, the app installs with its own name and icon, opens full screen and opens offline after one online visit |
| 4. Nothing gets out | Every channel is either blocked (nothing in the attacker or DNS logs) or written up as a known gap with a mitigation |

## If a question fails

| Failure | Consequence for the design |
| --- | --- |
| Libraries come from a long tail, not a handful of CDNs | The allowlist stays small, the "keep a safe copy?" question is asked more often and the blocked-app screen matters more |
| Many apps break under the CSP | Decide per cause: vendor at upload, relax one directive, or block with a paste-back suggestion |
| Hard cases (Tailwind Play, Babel, esm.sh) are common | Choose between allowing `'unsafe-eval'`, rewriting at upload, or blocking those apps |
| Setup (a) breaks storage, the service worker or `connect-src 'self'` | Use setup (b): each app needs two origins (wrapper and frame), which the step 6 spike must provide. Outcome: (a) broke storage for 12 of 15 apps in Q2, so (b) was adopted ([Q2 results](results/q2-chromium.md)) |
| Setup (b) leaks storage between apps or wrapper and frame | Rethink the wrapper; origin isolation in the threat table is not yet met. Outcome: `localStorage` stayed isolated, but cookies set for the whole tailnet are shared; accepted with mitigations ([Q2 results](results/q2-chromium.md#storage-isolation) and the threat table in BRAINSTORM.md) |
| Apps need `allow-forms` or `allow-modals` | Allow the token if the malicious tests show it opens no way out; otherwise the affected apps are blocked with a suggestion. Outcome: see the [Q4 decisions](results/q4-chromium.md#decisions); both were allowed, `allow-forms` although it adds a route to the host-name leak |
| The wrapper cannot save a backup file from an iPhone home-screen app, directly or by the fallback | Backup is desktop-only for now |
| In setup (b), no service worker controls the frame or its vendored files (the wrapper's is not expected to, so the frame's own is tested) | The offline promise for laptop hosts is weakened; step 7 and "Static apps keep working offline" change. Outcome in Chromium: the frame is controlled by its own service worker, which precaches the document and vendored files, so this did not happen ([Q3 results](results/q3-chromium.md)); iPhone Safari still to check |
| A channel cannot be blocked (WebRTC is the likely one) | The threat row "A static app sends what you type to an outside server" and the note that the CSP stops a malicious app sending data out (Security model) change. Mitigations to weigh: an upload check that flags the API, rejecting such apps, or CSP `webrtc 'block'` (support is currently unlikely; the spike checks it). Outcome: see the [Q4 decisions](results/q4-chromium.md#decisions) |

## Outputs

- **Allowlist draft.** Libraries and versions seen, with counts and the rule above applied.
- **Fixtures.** The kept sample apps and the malicious app.
- **Results table.** One row per app, per browser and frame setup, with columns for:
  - renders and passes the smoke check, and CSP violations that break it, with their cause;
  - storage, service worker and `connect-src 'self'` working;
  - which service worker, if any, controls the frame document and its vendored files (expected none in (a), the frame origin's in (b));
  - installs with name and icon, and opens offline.
- **Malicious results.** One row per channel, per browser: blocked, or gap and mitigation.
- **Rules for the build skill.** The spike's findings become the rules for the build skill and starter file: the approved library list, the CSP, the sandbox limits and which storage works in the chosen frame setup.
- **Finding.** A short written result that updates BRAINSTORM.md: the hard part marked proven or changed, the CDN allowlist decision confirmed or changed, and any design changes from the table above.

## Spike code

The server, packager, scripts and tests live in `spikes/packaging/`, its own Go module with its own `go.mod`. The gofmt hook checks any staged `.go` file; the module matters for the go vet hook, which runs per package and needs to find it. They are throwaway: outside the 100% coverage rule and not reused in the store. The fixtures are kept outside it, in `testdata/sample-apps/`; the store's tests will reuse them by path from the repo root, or move them once the store package exists.
