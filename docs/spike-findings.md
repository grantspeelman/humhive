# Spike findings

What the spikes found, and the rules later work must follow because of them. The spikes ran in December 2026: the packaging spike (how to serve arbitrary AI-built HTML safely, in desktop Chromium and on an iPhone), the tsnet spike (S3 of the [first workflow plan](../plans/first-workflow-skeleton.md)), the per-app names spike (Spike S4 of the [family security plan](../plans/family-security-layers.md)), and the check by hand on letting someone in (the start of that plan's S8). The decisions they led to are in the [ADRs](adr/README.md); this doc links there rather than repeating them. The spike code, the full write-ups and the raw evidence are in git history (see [Full record](#full-record)).

## Summary

| Question | Answer | Decision |
| --- | --- | --- |
| Q1. Which outside libraries do real apps load? | 1 URL in 15 apps: Chart.js 4.4.1 from jsDelivr | Draft allowlist: Chart.js; vendor from npm |
| Q2. Do apps still work in the sandboxed frame under the CSP? | Chromium: 15 of 15 in setup (b), 3 of 15 in setup (a). iPhone: 5 of 5, but data is lost when Safari closes | Setup (b); hash-based `script-src`; `allow-forms` and `allow-modals` |
| Q3. Install and offline through the wrapper? | Chromium: 15 of 15, with the frame's own service worker. iPhone: installs and opens offline, without data | Cache first, then refresh; precache at install |
| Q4. Is a malicious app stopped from sending data out? | Not fully: WebRTC and host-name lookups get out, in both browsers | Upload check flags them; the promise is reworded |
| Backup save | Works: direct save and fallback, Chromium and iPhone (tab and home-screen app) | The wrapper's backup rules below |
| iPhone storage | Data saved in the frame is lost when Safari or the home-screen app closes | Must be solved before the frame returns |
| tsnet under test and on a real tailnet | Works against `testcontrol`; real HTTPS certificates are on | The tailnet adapter's shape |
| How does each app get its own origin on a real tailnet? | A port per app on the store's one node works, with no credential and one certificate; WhoIs names invited family; cookies are shared between ports in Safari | Ports per app; the store sets no cookies |
| Can the store let someone in with no API credential? | Yes: it sees every device and its owner, and gets Tailscale's link to turn on HTTPS; User Approval is on by default, device approval off | Two clicks per person; the store compares the tailnet's devices to notice a join |

## Packaging spike

**Asked:** can a single-file app downloaded from claude.ai, ChatGPT or Grok be packaged the planned way (an app document under a strict CSP, in a sandboxed frame inside a wrapper page) and still work, on a phone and offline, while a malicious app cannot send data out?

**Setup:** a throwaway Go server served each app on its own `*.spike.test` hosts (one registrable domain, as `<app>.<tailnet>.ts.net` hosts are), with a logging DNS resolver and an "attacker" server on a different site that logged HTTP, TLS SNI and UDP. Node scripts drove Playwright 1.63's full Chromium 158 (new headless mode, Linux). The iPhone half was done by hand on an iPhone 14 with iOS 27.2.1, in Safari, over Tailscale with split DNS, on 12 and 13 Dec 2026. It ran the spike's own server with setup (b), not the skeleton.

Two frame setups were tested:

- **(a) opaque origin:** `sandbox="allow-scripts"`, frame served from the wrapper's host.
- **(b) separate origin:** `sandbox="allow-scripts allow-same-origin"`, frame on a second same-site host (`<app>-app`). `allow-scripts` with `allow-same-origin` on the wrapper's own origin would let the app remove its own sandbox, so (b) needs the second origin.

Setup (b) was chosen. The rules it led to are under [Rules for the implementation](#rules-for-the-implementation).

### Sample apps and libraries (Q1)

Read statically from the 15 [sample apps](#where-the-test-apps-came-from), then confirmed at run time with the CSP in report-only mode.

- **One outside URL in 15 apps:** `https://cdn.jsdelivr.net/npm/chart.js@4.4.1/dist/chart.umd.min.js` (budget-tracker-grok), with no `integrity`. No fonts, stylesheets, images, import maps, `import()`, network APIs or WebRTC. 2 of 3 budget trackers drew their pie with a CSS `conic-gradient`. Once vendored, Chart.js made no requests and needed no `'unsafe-eval'`.
- **Draft allowlist:** Chart.js 4.4.1 only. The rule: a library goes on the draft allowlist if at least two sample apps use it, or it is in a category the CDN allowlist item (in the [roadmap](../ROADMAP.md#next)) already names (charts, styling, UI frameworks). Chart.js is used by one app, but charts is such a category; nothing else qualified. The sample is too small and too shaped by our prompts to tell "a handful of CDNs" from "a long tail".
- **Storage:** 12 of 15 use `localStorage`; the 3 quizzes store nothing. None uses cookies, IndexedDB or the Cache API. Keys are generic (`cosyRecipeBook`), so they rely on per-app origins. All 3 budget trackers saved without being asked.
- **When `localStorage` throws:** Claude's apps carry on silently and lose data; ChatGPT's warn the user; Grok's break (an unwrapped `setItem` stops the screen updating).
- **Sandbox tokens:** the 10 apps with a `<form>` need `allow-forms` (all call `preventDefault`, so `form-action 'none'` doesn't matter). 7 apps need `allow-modals`: every app that `confirm`s before deleting, which includes the 3 recipe books with their Print button. Only recipe-book-claude's unasked backup used a download. No app uses pop-ups, `target=`, top navigation, `postMessage` or `prompt()`.
- **Scripts and styles:** every app has one inline `<script>` and attaches handlers in code (no `on*=` attributes, no `eval`). 6 apps use `style=` attributes, so `style-src 'unsafe-inline'` stays.
- **Head:** all have a `<title>` and viewport meta; none has a manifest, service worker, icon or `<link>`. 2 Grok apps disable zoom. Titles run from 4 to 33 characters.
- **Escaping:** recipe-book-grok puts recipe names into `innerHTML` unescaped (its `escapeHtml` is a no-op, probably from entity decoding on copy).

### Do the apps still work? (Q2)

The bar was 90% of the sample working under the chosen setup and tokens. Each app ran a smoke check written for it (its main action, then a reload to check the data stayed).

| Run (Chromium) | Works | Why the rest fail |
| --- | --- | --- |
| (b), `allow-forms allow-modals`, Chart.js vendored | 15 of 15 | |
| (b), hash-based `script-src` | 15 of 15 | |
| (b), `allow-forms` only | 8 of 15 | `confirm` ignored, so the 7 that confirm can't delete |
| (b), `allow-modals` only | 5 of 15 | form submission blocked, so the 10 with a form can't add |
| (b), neither token | 3 of 15 | both of the above |
| (a), both tokens | 3 of 15 | `localStorage` throws `SecurityError` in the opaque origin: 7 apps lose data on reload, 5 can't add anything |
| Discovery: (b), unpackaged, CSP report-only | 14 of 15 | budget-tracker-grok: Chart.js not loaded (fixable at upload) |

- Every static prediction held except one: in (a), recipe-book-claude also fails visibly (its save-failure alert keeps it on the form).
- No CSP violation, outside request or meaningful console error in (b). todo-list-grok's `autofocus` is blocked in a cross-origin frame (cosmetic).
- In (a), Chromium warns that `Origin-Agent-Cluster` couldn't be honoured for the frame document; isolation still held. Moot now (a) is dropped.
- **iPhone (by hand, 5 required apps):** all rendered, did their main action and kept data across a reload, with the hash-based `script-src` and no CSP report. Chart.js drew from `/__vendor/`. `confirm()` and the print sheet appeared. But data does not survive closing Safari: see [Storage on iPhone](#storage-on-iphone). The other 10 apps were not done.

#### Hash-based script-src

`script-src 'self' 'sha256-…'`, one hash per inline `<script>`, in place of `'unsafe-inline'`.

- All 15 apps work, in Chromium and (for 5 apps) on the iPhone.
- It stops injected handlers: a recipe named `<img src=x onerror=…>` ran its handler in recipe-book-grok under `'unsafe-inline'`, and was blocked (with a `script-src-attr` report) under hashes.
- Apps with `on*=` attributes or `javascript:` URLs would break. None in the sample; the build skill says to attach handlers in code. `'unsafe-hashes'` is not worth adding for them.

Later (20 Dec 2026): hash sources turned out to let a `<script src>` to any address in when its `integrity` names a listed hash, so the store now moves inline scripts into same-origin files instead ([ADR 0031](adr/0031-inline-scripts-are-served-as-same-origin-files.md), superseding ADR 0009).

#### Storage isolation

Measured in Chromium, setup (b): the first app's frame and wrapper wrote a `localStorage` canary, a host-only cookie and a `Domain=spike.test` cookie; every other app's frame and wrapper reported what they could see.

| What | Seen by |
| --- | --- |
| `localStorage` from app 1's frame, or from its wrapper | Only that document's own origin |
| Host-only cookie from app 1's frame | Only app 1's frame |
| `Domain=spike.test` cookie, from app 1's frame or wrapper | **Every app's frame and every wrapper** |

- `ts.net` is on the Public Suffix List (private section), so `<tailnet>.ts.net` is one site. Every app host, the store's own pages and every other HTTPS service on the tailnet share it. Any app can set a cookie for the whole tailnet that all of them receive.
- An app can also fill the site's cookie jar (about 180 cookies), evicting other cookies and making `Cookie` headers so large that requests fail (from review, not tested). `SameSite` doesn't help: apps and the store are same-site.
- Cookies ignore ports, so with a port per app even host-only and `__Host-` cookies are shared. The [per-app names spike](#per-app-names-spike) saw this in Safari.
- IndexedDB, the Cache API and `BroadcastChannel` were not checked; they are per origin like `localStorage`.

The decision (accepted, with mitigations) and the remaining risks are in the [threat table](threat-model.md#threat-table) and [ADR 0029](adr/0029-the-store-sets-no-cookies-and-apps-share-host-only-cookies-across-ports.md), which superseded ADR 0010.

### Install and offline (Q3)

The bar: on desktop Chrome and iPhone Safari, the app installs with its own name and icon, opens full screen and opens offline after one online visit.

- **Chromium, setup (b): 15 of 15.** Valid manifest, no installability errors, installed and launched standalone through CDP. Each app opened offline with its data, under Chromium's offline mode and with the server stopped and Chromium restarted, and passed its whole smoke check again offline.
- **The frame needs its own service worker.** In (b) the app document is cross-origin to the wrapper, so the wrapper's worker can't serve it. A worker on the frame origin, registered by a script injected into the app document, controlled the frame on the first visit (through `clients.claim()`) and precached the document and Chart.js at install.
- **Setup (a) can't work offline:** `navigator.serviceWorker` throws in an opaque-origin frame, and the wrapper's worker never sees the frame's navigation.
- **`connect-src 'self'`:** the frame can fetch its own origin; a fetch to the wrapper's origin is blocked.
- **A host that never answers is the real problem.** A stopped server fails fast. A host that accepts connections and never answers (a stand-in for an asleep laptop; on a tailnet MagicDNS still resolves an offline peer) held each request about 30 s. With network-first workers, budget-tracker-grok took 90 s to render (wrapper page, app document, Chart.js); with a 3 s timeout, 9 s. That led to cache first, then refresh, which was **not itself tested**.
- **`start_url` lost the query once.** The spike chose tokens by query string; before a fix, an installed app would have opened without `allow-forms allow-modals`, breaking 12 apps. Hence the manifest rule below.
- **`short_name`:** a 12-character cut keeps 2 of 15 titles whole and ends 10 mid-word ("Monthly Budg"). Still a placeholder.
- **iPhone (budget-tracker-grok only):** Add to Home Screen proposed "Monthly Budg" with the placeholder icon, and it opened full screen. In Airplane Mode it opened from the cache, under iOS's own "Turn Off Aeroplane Mode" alert, but with no data, because the frame loses its data on every relaunch, online too. The frame fetched `/app-sw.js`, so it called `register()`; whether that worker controlled the frame wasn't confirmed (no Web Inspector).
- **Not shown:** the install prompt, window and icon as a person sees them on desktop; an app update while installed; caches for apps with fonts or large assets; a real sleeping host on Tailscale.

### Data leaks (Q4)

A [malicious app](#where-the-test-apps-came-from) tried 80 ways out, one per page load, each carrying a token in its host name, path, body or TURN user name. A channel counted as blocked only if the unsandboxed control run showed it reaching the logs.

**Chromium, all 80 channels, both setups, with and without the tokens:**

| Result | Channels |
| --- | --- |
| Blocked by the CSP | `fetch`, XHR, `sendBeacon`, WebSocket, EventSource, `<a ping>`, `fetch` to an IP, `fetchLater`, WebTransport, image beacon, CSS `url()`, `@font-face`, `@import`, stylesheets, `<script src>`, `import()`, `prefetch`, `preload`, `<object>`, `<embed>`, media, SVG `<image>`, a `blob:` worker |
| Blocked, cause not found | Speculation rules prefetch: nothing reached the logs, but there was no CSP report or console message, and the cause wasn't checked |
| Blocked by the sandbox | `top.location`, `window.open`, `target=_top` and `target=_blank` links clicked in script, `_blank` and `_top` form posts, downloads, removing its own sandbox, `document.domain` |
| Blocked by the wrapper's `frame-src` or the sandbox | `mailto:`, `sms:`, `tel:` and a custom scheme, 5 ways each: the wrapper's `frame-src` stopped them in the frame, the sandbox at the top page |
| **Host name leaks** (DNS, often TLS SNI; no request) | `dns-prefetch`, `preconnect`, nested `<iframe>`, `location =` and meta refresh in the frame (stopped by the wrapper's `frame-src` only after DNS and TLS), `target=_top` and `target=_blank` links when tapped (Chromium preconnects on pointer-down), and with `allow-forms` a same-frame form post |
| **Leaks data** | WebRTC with STUN (DNS and UDP to the attacker); WebRTC with TURN (the app's chosen user name reaches the attacker's server) |
| Not proven | `fetch` to plain HTTP (mixed content stops even the control), `attributionsrc` (inactive), `report-uri` in a `<meta>` CSP (ignored, as specified) |

- **Setups (a) and (b) behave the same.** `allow-modals` opens no channel (dialogs show; `print()` can only save a PDF through the user's own choices). `allow-forms` adds one route to the host-name leak but no new kind of channel.
- **What the host-name leak carries:** only the host name, up to 253 characters, but any number of names per page. On a real device the lookup reaches the attacker's authoritative DNS server; MagicDNS forwards non-tailnet names upstream, so the tailnet doesn't stop it.
- **Mitigations tried, both useless in Chromium 158:** CSP `webrtc 'block'` (unrecognised directive) and `X-DNS-Prefetch-Control: off`.
- **iPhone (25 of the 80, by hand):** the same two ways out, WebRTC (the TURN user name arrived 8 times) and host names, but by fewer routes: `dns-prefetch`, `preconnect` and the two tapped links. Blocked frame navigations and the form post made no lookup in Safari. Everything else on the short list was blocked, and the backup bridge refused floods, late messages and other windows. The other 55 channels are untested on the iPhone, not blocked. The Q4 decisions below hold on the iPhone too.
- **Not tried:** a WebRTC data channel to a peer built into the app, permission prompts, clipboard, Web Share, Push, timing or cache side channels, the app registering its own service worker. On a real phone, the attacker's own DNS server.

The decisions (upload check for WebRTC and resource hints, the reworded promise, both tokens allowed, network-level controls later) are in the threat model's [threat table](threat-model.md#threat-table) and ADRs [0007](adr/0007-flag-the-leaks-the-csp-and-sandbox-cant-block.md) and [0008](adr/0008-separate-wrapper-and-frame-origins.md) (the tokens). Still open there: whether the upload check also flags any outside URL in the file.

### Backup save

Apps never get `allow-downloads`, which would let a bad app drop any file on the device. Instead the app posts its data to the wrapper, which saves it as a `.json` file; restore is a file picker in the app. Tested with a purpose-built [notes app](#where-the-test-apps-came-from) in setup (b).

- **Chromium: 46 of 46 checks.** The direct save writes exactly the app's JSON (accents and curly quotes included) under the wrapper's name and type. The fallback (the wrapper's own "Save backup" button) saves the same file. Every rule-breaking message was refused: no tap, too late, too big (by length and by UTF-8 bytes), not JSON, a JSON byte-order mark, wrong shape, from a nested frame inside the app, from another window. An app's own file name and type (`../../../.bashrc`, `backup.json.exe`, `application/x-msdownload`) were ignored.
- **Activation:** Chromium's tap activation lasts about 5 s (a message 4.5 s after the tap was accepted, one at 5.5 s refused). A genuine second tap within 5 s is refused. Activation isn't intent: in direct mode an app can turn any tap into a saved file, at most one every 5 s; only the fallback ties a save to the store's own button.
- **The source check is the one that matters.** A nested `about:blank` or `srcdoc` frame inside the app has the app's own origin and activation; only `event.source` refuses it. The app's `frame-src 'none'` doesn't stop such frames loading. The origin check never refused anything, but is kept as defence in depth.
- **The frame can't download by itself,** in 13 ways (the sandbox, the wrapper's `frame-src`, no `allow-popups`, `form-action 'none'`, `frame-src 'none'`, and "cross origin sub frames aren't allowed to show a file picker" for `showSaveFilePicker`).
- **Restore** through the app's file picker needs no extra token. A crafted backup with `<img onerror>`, `<script>` and `javascript:` links shows as plain text in an app that uses `textContent`. That is the app's own job; the store can't enforce it.
- **Chromium itself didn't require activation** to download from the wrapper (3 scripted downloads, no prompt, though Playwright may skip Chrome's multiple-downloads prompt). So the wrapper's own rule, not the browser, stops a flood.
- **iPhone (tab and home-screen app):** both ways work. In a tab, Safari asks "Do you want to download …?"; in a home-screen app the file opens in a viewer, from which the user saves it. The fallback's button opened the share sheet (`navigator.share({ files })`), and Save to Files worked. Two taps within 2 s saved one file. Restore worked. While the frame loses its data ([Storage on iPhone](#storage-on-iphone)), a backup in Files is the only copy that lasts.
- **Not shown:** a real "ask where to save" dialog or the ` (1)` suffix on desktop; the share sheet on desktop (Linux Chromium has no `navigator.share`); rule-breaking messages in Safari beyond Q4's four backup channels; Safari's activation lifespan; local date versus UTC on the iPhone (the UK in December is UTC).

### Storage on iPhone

The main iPhone finding. With budget-tracker-grok in setup (b):

| Where the app runs | Data after Safari or the home-screen app is closed |
| --- | --- |
| The frame's origin opened directly, at top level | kept |
| Inside the wrapper, Safari tab | lost |
| Inside the wrapper, home-screen app | lost on every relaunch, online too |
| Inside the wrapper, after a top-level visit to the frame's origin | still lost |
| Data entered at top level, then the wrapper opened | not visible inside the wrapper |

- **Likely cause (not proven):** Safari gives the cross-origin frame storage partitioned under the wrapper and kept in memory only, even though both hosts are under one site.
- **So setup (b) as built doesn't keep users' data on iPhone.** A reload within one live page hides it: persistence checks must close and reopen the app.
- Separately, Safari deletes script-writable storage of sites (not home-screen apps) after 7 days without a visit. Not tested; moot until the data survives closing Safari.
- Q3's host-gone step, which restarted Chromium on the same profile, found the frame's `localStorage` marker still there. That suggests Chromium keeps the frame's storage; it wasn't looked at further.
- The skeleton serves apps at top level with no frame, so it isn't affected; its iPhone check confirmed data survives swiping the app away.

**Options to evaluate (none tested):**

- the Storage Access API (`document.requestStorageAccess()` with `allow-storage-access-by-user-activation`): does it give persistent storage, what does the user see, does a home-screen app keep the grant;
- the wrapper holds the data for the frame over `postMessage` (the wrapper is top level, so its storage should persist);
- different naming, in particular real `<host>.<tailnet>.ts.net` names (the per-app names spike);
- which storage APIs are affected: only `localStorage` was used; IndexedDB, the Cache API and cookies weren't checked.

### Known gaps of the packaging spike

- **The sample:** 15 apps from our own five prompts, below the planned 20–30, with one library. Discovery ran with the network off, so loads that only a first outside load triggers can't show.
- **Hard library cases, untested** (none was in the sample):
  - Google Fonts: CSS from `fonts.googleapis.com` that loads font files from `fonts.gstatic.com`;
  - the Tailwind Play CDN, which builds CSS in the browser;
  - Babel standalone and in-browser JSX, which need `'unsafe-eval'`;
  - ES modules from esm.sh or unpkg with nested imports, import maps and dynamic `import()`;
  - assistant-only APIs such as Claude's artifact storage, which don't exist outside the assistant.

  If these turn out to be common, choose between allowing `'unsafe-eval'`, rewriting at upload, or blocking those apps.
- **The browsers:** headless Chromium as root on an enterprise-managed build, mouse clicks not taps; the iPhone by hand with no Web Inspector, so no console messages, and "blocked" for external schemes rests on what the screen showed.
- **The spike's names and certificates** were `.test` names from its own resolver and CA, not `ts.net` names and Tailscale certificates. The [per-app names spike](#per-app-names-spike) then chose a port per app on the store's one node over per-app names.
- **The service workers were throwaway:** no versioned caches or clean-up, no update flow, no offline page, no handling of a vendored file failing SRI offline.
- **Icons were placeholders** (plain squares); no maskable icon.

## tsnet spike

**Asked (S3, 13 Dec 2026):** does tsnet run against Tailscale's test control server inside `go test` (A3), and what do a real login and certificate need (A1)? No code was kept.

**Setup:** throwaway Go tests in the cloud container, set up like tsnet's own tests (`integration.RunDERPAndSTUN`, a `testcontrol.Server` with `MagicDNSDomain: "tail-test.ts.net"`, `netns.SetEnabled(false)`, `mem.Store` with `Ephemeral: true`), with `tailscale.com` v1.106.5 and Go 1.27.4. Then a throwaway program on the Linux laptop, on the real tailnet.

**Findings:**

- **Under test (A3 confirmed):** two in-process nodes join a fake tailnet and one fetches a page over HTTPS from the other in under 0.2 s, also with `-race -count=5`. There is no MagicDNS resolver in tests, so the client dials the tailnet address and sets SNI and `Host` to the `ts.net` name.
- **Certificates:** the real certificate path tries real ACME (Let's Encrypt) even under `testcontrol`, and tsnet's own tests fake it through an unexported field. With an empty `MagicDNSDomain`, `CertDomains` is empty, which simulates "HTTPS certificates off".
- **Coverage:** a 30-line adapter sketch reached 100% of statements with every error branch reachable, so no exception to the coverage rule is needed.
- **Login under test:** with `RequireAuth`, tsnet logs a login link and the test completes it with `control.CompleteAuth`; tsnet only checks every 5 s.
- **`mem.Store` only works with `Ephemeral: true`.**
- **Cost:** about 130 modules; a cold build and test took about 2 minutes, a warm run about 6 s.
- **Real tailnet (A1 confirmed):** MagicDNS and HTTPS certificates are on. Login was a link, easy, with nothing else to approve. The first certificate took **36.6 s**. A restart with the same state directory needed no login: up in 548 ms, certificate from cache in 591 ms. `curl` on the laptop and a second tailnet device opened the page.
- **Not checked:** node key expiry (Tailscale's default is 180 days, which would log the node out) and auth keys.

**What it led to** (mostly in `internal/tailnet`; the build cache is in the Go CI workflows): inject the certificate function and listen with `Server.Listen` plus `tls.NewListener` rather than `ListenTLS`; never reach Let's Encrypt in tests; call `LocalClient()` before `Up()` so every error branch is testable; give a clear error when `CertDomains` is empty; keep the `testcontrol` tests in the adapter's own package (gobco counts only a package's own tests); don't block startup on the first certificate; send the login link to stderr and the store page; cache Go's build cache in CI; and remember that upgrading `tailscale.com` can force a Go upgrade.

### Network allowlist for a tailnet node

- Tests need only the Go module proxy (`proxy.golang.org`, `sum.golang.org`).
- A real tailnet node needs `controlplane.tailscale.com`, `log.tailscale.com` (unless the log upload is turned off in code; `TS_NO_LOGS_NO_SUPPORT` doesn't do it for tsnet), the DERP relays (`derpN.tailscale.com`), `acme-v02.api.letsencrypt.org`, and UDP for STUN and WireGuard, which an HTTPS allowlist can't express. So real-tailnet checks run on the host, not in the dev sandbox or the cloud container. tsnet does honour `HTTPS_PROXY`.

## Per-app names spike

**Result:** a port per app on the store's one node works on a real tailnet with no credential and one certificate, and WhoIs names invited family; cookies are shared between ports, so the store sets none ([ADR 0025](adr/0025-each-app-gets-its-own-port.md), [ADR 0029](adr/0029-the-store-sets-no-cookies-and-apps-share-host-only-cookies-across-ports.md)).

**Asked (Spike S4 of the [family security plan](../plans/family-security-layers.md), 20 Dec 2026):** how does each app get its own HTTPS origin on a real tailnet: one tsnet node per app, Tailscale Services, or one node with a port per app? Does WhoIs still identify an invited family member there, and does the one grant let them in (the plan's A2)? What does each option cost the owner? No code was kept.

**Setup:** a throwaway tsnet program (`tailscale.com` v1.106.5) on the owner's Linux laptop: one untagged node serving HTTPS on ports 443, 8401 and 8402, with `tls.NewListener` and the node's `LocalClient().GetCertificate`. Each page showed the WhoIs result, the `Cookie` header it received and its `localStorage`, with a button that set both. The tailnet kept Tailscale's default allow-all policy. Two invited family members tested, each on their own Android phone (Chrome), plus the owner's iPhone (Safari). Per-app nodes and Services were weighed from Tailscale's docs and tsnet's source, and tried in throwaway Go tests under `testcontrol`.

**Findings on the real tailnet:**

- Every port loaded with a valid certificate and no warning.
- WhoIs named each invited member's own login and phone, with no tags.
- `localStorage` was separate per port in both browsers.
- **Cookies:** in Safari on the iPhone, a cookie set on 443 was sent to 8401, so cookies were shared across ports, as the standard says. In Chrome on both Android phones, 8401's `Cookie` header was empty after 443 had set a cookie, which looks like Chrome binding cookies to ports. The Chrome version wasn't recorded and the overwrite check wasn't done, so that is not confirmed. Either way the design must assume the shared behaviour (Safari).
- **Onboarding:** every new invitee got a personal tailnet of their own at first sign-in, even after opening the invite first. The Android app then asked them to pick a tailnet, and one phone first joined the invitee's own tailnet by mistake. Tailscale documents that a [tailnet is created at first login](https://tailscale.com/docs/concepts/tailnet), and open GitHub issues report the same with no staff reply ([#15059](https://github.com/tailscale/tailscale/issues/15059), [#10731](https://github.com/tailscale/tailscale/issues/10731), [#14159](https://github.com/tailscale/tailscale/issues/14159)). What worked: in the app, account icon → Add another account → the same account → pick the owner's tailnet. [Device sharing](https://tailscale.com/docs/features/sharing) avoids the picker but reverses the family plan's D4 ([ADR 0022](adr/0022-family-join-the-owners-tailnet.md)). This is for the family plan's S8 and the owner's easy-setup discussion to weigh; nothing is decided here.

**The three options:**

- **One tsnet node per app.** Needs a credential or a step per app: a Tailscale OAuth client secret on the laptop (with the `auth_keys` scope and tags; it doesn't expire and can add tagged devices to the tailnet; tsnet accepts a `tskey-client-` secret as `AuthKey` through `feature/condregister/oauthkey`, which it imports by default), a reusable tagged auth key (expires after at most 90 days), or one login link per app (untagged nodes owned by the owner, each with 180-day key expiry). The free Personal plan includes 50 tagged resources, then $1 a month each ([pricing](https://tailscale.com/pricing), [tags](https://tailscale.com/kb/1068/tags)). Each node fetches its own Let's Encrypt certificate: about 37 s the first time ([tsnet spike](#tsnet-spike)), and Let's Encrypt allows 50 new certificates per registered domain per week (`<tailnet>.ts.net` is a registered domain because `ts.net` is on the Public Suffix List). Every app's hostname is published in Certificate Transparency logs ([enabling HTTPS](https://tailscale.com/kb/1153/enabling-https)), which a private home doesn't want. It is cheap in the process: under `testcontrol`, 20 nodes in one process came up in about 0.45 s, at about 3.3 MiB of heap and 77 goroutines per node, and WhoIs on each node named the caller.
- **Tailscale Services** (generally available since February 2026: [announcement](https://tailscale.com/blog/services-ga), [docs](https://tailscale.com/kb/1552/tailscale-services)). Personal users can create up to 10. Each Service must be defined in the admin console or through the API (an OAuth client with the `services` scope) before a host can advertise it, and hosts must be tagged and approved, or auto-approved in the policy. In tsnet v1.106.5, `Server.ListenService` proxies to a socket on the OS's localhost (`net.Listen("tcp", "localhost:0")`), and in HTTP mode the caller arrives as `Tailscale-User-Login` headers rather than through WhoIs on the connection. So it doesn't fit [ADR 0024](adr/0024-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md) (callers identified by listener and WhoIs), and any local process can connect to that socket. It can't run under `testcontrol`: `ListenService` returned "service hosts must be tagged nodes", and `testcontrol` has no Service virtual IPs, so the adapter's tests couldn't cover it.
- **A port per app on the store's one node.** No secrets and no per-app setup. One certificate: the `ts.net` certificate is for the hostname, so it works on every port. WhoIs is unchanged, and it is fully testable under `testcontrol` (WhoIs on ports 8443–8445 of one node named the caller). Costs: cookies are shared between ports, so the store sets none; apps get a port rather than a readable name; and a restricted policy's grant has to allow the port range.

**The owner's setup cost under ports:** nothing with Tailscale's default policy. With a restricted policy, one grant from `autogroup:member` to the store's node allowing `tcp:443` and the app port range (for example `tcp:8400-8999`), set once. Humhive could later print that snippet for the owner. A short-lived API token, used once and never stored, is an option to consider later; a stored policy-editing credential stays ruled out ([ADR 0024](adr/0024-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md)).

**Not checked:**

- That the one grant alone lets family in. The allow-all rule stayed on, so this moves to the family plan's S8 check by hand. A2's WhoIs half is confirmed; its "the one grant is enough" half isn't.
- A tagged store node.
- Services and per-app nodes on the real tailnet.

**What it led to:** the owner chose ports per app on 20 Dec 2026 ([ADR 0025](adr/0025-each-app-gets-its-own-port.md)), with each app served on its future frame port ([ADR 0028](adr/0028-each-app-is-served-on-its-future-frame-port.md)), and the [per-app port rules](#per-app-ports) below.

## Letting someone in check

**Result:** with no API credential, the store's node can list every device on the tailnet and who owns it, and can get Tailscale's link to turn on HTTPS certificates; invited users wait for the owner's approval, because User Approval is on by default; device approval is off; and under the default policy family could use any exit node the owner sets up ([ADR 0035](adr/0035-the-store-notices-a-join-by-comparing-the-tailnets-devices.md), [ADR 0036](adr/0036-invited-family-wait-for-the-owners-approval.md)).

**Asked (the check by hand at the start of S8 of the [family security plan](../plans/family-security-layers.md), 21–23 Dec 2026):** can the store see a new person's device join, and get the link to turn on HTTPS certificates, without an API credential? Can family use an exit node the owner runs under the default policy? Is device approval off by default? And what does the owner's invite page look like? No code was written.

**Setup:** the `tailscale` command (tailscaled v1.104.7) on the owner's Linux laptop, an untagged node the owner owns, under Tailscale's default policy, as the store's tsnet node (`humhive`) is; the LocalAPI calls it makes are the ones tsnet's `LocalClient` makes. The tailnet: the owner, two invited family members (each with an Android phone) and the owner's other devices, on the free Personal plan. The admin console was used signed in as the owner.

**Findings:**

- **Seeing who's on the tailnet:** `tailscale status --json` listed every device, both family members' phones included, each with its owner's user ID, and every user's login and display name. No API credential was needed.
- **HTTPS:** with certificates on, `Status.CertDomains` lists the node's name, the node has the `https` capability, and the LocalAPI's `query-feature?feature=serve` (`LocalClient.QueryFeature`) answers `{"Complete":true}`. With HTTPS Certificates turned off on the admin console's DNS page, `CertDomains` was null, the `https` capability was gone, and `query-feature` answered `{"Text":"Serve is not enabled on your tailnet.\nTo enable, visit:","URL":"https://login.tailscale.com/f/serve?node=<stable node ID>","ShouldWait":true}`. Opening that link as the owner showed a "Start using Serve" page: "Enabling HTTPS is required to use Serve", an "HTTPS certificates" box already ticked (it warns that device names go to a public ledger), and one "Enable HTTPS" button. One click turned certificates back on ("Tailscale Serve is ready to use"), and `CertDomains` and `Complete:true` came back.
- **The invite page:** `https://login.tailscale.com/admin/users` (the admin console now redirects to `console.tailscale.com`). "Invite users" opens an "Invite external user" dialog without changing the address, so there is no deep link to the dialog. It shows the seats (3 of 6 used on the free plan; an invited user takes a seat once they join) and opens on the "Copy invite link" tab (the other is "Invite via email"), with "Select role: Member" already picked ("Signing up via the link will grant this role") and a "Copy invite link" button.
- **User Approval is on,** and the owner never turned it on. Tailscale's docs say it is on by default for tailnets created on or after 22 May 2025 ([user approval](https://tailscale.com/kb/1239/user-approval)), and "If your tailnet has user approval enabled, you must approve invited users before they can join the tailnet" ([invite any user](https://tailscale.com/kb/1271/invite-any-user)). An unapproved user "can connect their device to the Tailscale coordination server, but cannot connect to other devices in the tailnet".
- **Device Approval is off** in the owner's Device management settings. Tailscale's [device approval](https://tailscale.com/kb/1099/device-approval) page doesn't state a default; it only says how to turn it on.
- **Exit nodes and subnet routes:** there are none on the owner's tailnet (`ExitNodeOption` false and no routes on every device). Tailscale's [policy syntax](https://tailscale.com/kb/1337/policy-syntax) says "A device can select an exit node when any access rule grants it access to a public IP address", that the default policy's `*` destination "Includes any destination", and "You cannot restrict the use of specific exit nodes using ACLs". So under the default policy family could use any exit node the owner sets up and approves. This is read from the docs, not tried.

**Not checked:**

- A live join on the real tailnet. The owner judged that seeing the current list of users and devices is enough to notice a joiner.
- Using an exit node, since the tailnet has none.

**What it led to:** the owner kept User Approval on, so letting someone in is two clicks per person ([ADR 0036](adr/0036-invited-family-wait-for-the-owners-approval.md), the plan's D22); the store notices a join by comparing the tailnet's devices with the ones it saw when the walkthrough started ([ADR 0035](adr/0035-the-store-notices-a-join-by-comparing-the-tailnets-devices.md)); and when certificates are off, `humhive serve` no longer exits: it prints the HTTPS link from `QueryFeature` once (or, if the link isn't an `https` URL on `login.tailscale.com` or `console.tailscale.com`, the admin console's DNS page, where the owner clicks Enable under "HTTPS Certificates" and turns on MagicDNS if it's off), checks every 3 s and carries on serving once they're on; the store page shows the same in a banner, and the walkthrough offers it whenever certificates are off.

## Rules for the implementation

Rules the store's packaging must follow that come from the packaging spike and aren't spelled out in the [architecture doc](architecture.md). The decisions behind them are ADRs: setup (b) and the tokens ([0008](adr/0008-separate-wrapper-and-frame-origins.md)), hash-based `script-src` ([0009](adr/0009-hash-based-script-src-for-inline-scripts.md), superseded by [0031](adr/0031-inline-scripts-are-served-as-same-origin-files.md): inline scripts as same-origin files), cookies ([0029](adr/0029-the-store-sets-no-cookies-and-apps-share-host-only-cookies-across-ports.md), which superseded 0010), cache first then refresh ([0011](adr/0011-offline-cache-first-then-refresh.md)), and backup and restore ([0003](adr/0003-app-data-stays-in-browser-storage.md)). The spike served these headers word for word; `'self'` means the app's own origin. The last set, [per-app ports](#per-app-ports), comes from the per-app names spike.

### App document headers

```
Content-Security-Policy: default-src 'none';
  script-src 'self' 'sha256-<hash of each inline script>'; style-src 'self' 'unsafe-inline';
  img-src 'self' data: blob:; font-src 'self'; connect-src 'self';
  form-action 'none'; base-uri 'none'; object-src 'none'; frame-src 'none';
  frame-ancestors <wrapper origin>; report-uri /csp-report
Origin-Agent-Cluster: ?1
```

- Hash each inline script after the HTML parser's newline normalisation (CRLF and lone CR become LF). All 15 fixtures have CRLF endings, so hashing the raw bytes would not match. Re-hash whenever the packager changes the document.
- `'self'` stays in `script-src` for vendored libraries and for scripts the store injects. An injected script should be an external file; an inline one needs its own hash.
- No `'unsafe-eval'` (nothing in the sample needed it) and no `'unsafe-hashes'`.

Since [ADR 0031](adr/0031-inline-scripts-are-served-as-same-origin-files.md) the store sends no hash sources: it moves each inline script into a same-origin file, `__inline/<sha256>.js`, as it serves the page, and `script-src` is `'self'` only. The store's app CSP also adds `worker-src 'none'` (ADR 0031). The newline rule above still holds for the files' text. The spike's headers are kept above as it served them.

### Wrapper page headers

```
Content-Security-Policy: default-src 'none';
  script-src 'self'; style-src 'self'; img-src 'self'; manifest-src 'self';
  worker-src 'self'; connect-src 'self'; frame-src <app frame origin>;
  form-action 'none'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'
Referrer-Policy: no-referrer
Origin-Agent-Cluster: ?1
```

The wrapper's `frame-src` is what stops the frame navigating itself elsewhere (to the store, a blob or data URL, or an attacker); `frame-ancestors 'none'` stops another page framing the wrapper.

### The app frame

- `<iframe sandbox="allow-scripts allow-same-origin allow-forms allow-modals">`, with the frame on its own origin, never the wrapper's.
- Never: `allow-popups`, `allow-popups-to-escape-sandbox`, `allow-top-navigation`, `allow-top-navigation-by-user-activation`, `allow-top-navigation-to-custom-protocols`, `allow-downloads`.
- The tokens and CSP are fixed by the server, never chosen by a query string.

### Vendored libraries

- Vendor from the npm package, not the CDN: check the tarball against the registry's integrity, then the file against a pinned hash, and refuse a library without a pin. The CDN's `.min.js` may not exist in the package (jsDelivr's `chart.umd.min.js` is its own re-minification), so the allowlist maps a URL to a package, version and file, not to exact bytes.
- Rewrite the `<script src>` to a path next to the app document (the spike used `__vendor/<package>@<version>/<file>`), with `integrity` and `crossorigin="anonymous"`. Replace any `integrity` the app gave itself, and flag it if it doesn't match.
- Serve each app only the libraries it uses, with the content type from the file's extension, `X-Content-Type-Options: nosniff` and `Cross-Origin-Resource-Policy: same-site`. In setup (b) the fetch is same-origin, so no CORS header.
- The spike's URL scan was regex-based. The store's needs to handle module `import` specifiers, `import()`, import maps, unquoted `src=`, `&amp;` in attributes and `>` inside attribute values.

### Manifest

- Injected into the wrapper: `id: "/"`, `start_url: "/"` with no query, `scope` on the wrapper, `display: standalone`, `name` from `<title>`, `short_name`, `theme_color` (the app's own `theme-color` meta if it has one), `background_color`, 192 and 512 px icons. Also `<link rel="apple-touch-icon">` (iOS ignores manifest icons in some versions) and `<meta name="theme-color">`.
- If `start_url` ever carries a query, the wrapper's precache list must name that exact URL.

### Service workers

- **Two workers.** The wrapper's (`/sw.js`, scope `/`) precaches the wrapper page, manifest, script, style and icons. The frame's, on the frame origin, is registered by an external script the store injects into the app document, and precaches the app document, that script and every vendored file (and, since [ADR 0031](adr/0031-inline-scripts-are-served-as-same-origin-files.md), the document's `__inline/` script files). Without precache, a library loaded before the worker registered is missing offline until a later visit. The store generates both lists at upload.
- **Cache first, then refresh** (decided, untested): vendored files and icons cache first (immutable: the version is in the path and SRI pins the bytes); documents open from the cache at once and refresh in the background. Never wait on the network before showing a cached document.
- Look up the cache by exact URL, and keep precached URLs identical to the URLs pages request (an `ignoreSearch` lookup returns the first match).
- Cache only complete good answers: 200-range, never 206.
- If the network answers with an error, keep the cached copy. That means a deleted app keeps opening from the cache for good unless the store retires it, for example a 410 that deletes the origin's caches and unregisters the worker. With stale-while-revalidate the 410 arrives with the background refresh, so the app still opens once more.
- Version cache names and clean up old caches; plan for an update while installed.

### Backup bridge

The decided limits (5 MiB, the file name, the 5-second window, the fallback needs a tap, restore in the app) are under [Backup and restore](architecture.md#backup-and-restore) in the architecture doc; the decision itself is [ADR 0003](adr/0003-app-data-stays-in-browser-storage.md). How the wrapper applies them:

- Accept a message only if `event.source` is the app frame's window **and** `event.origin` is the frame's origin. Never drop the source check: a nested frame inside the app has the app's origin.
- The message is `{ type: '<name>:backup', json: <string> }`; anything else is "not a backup message". The spike used `snugcubby:backup`, from the project's earlier name.
- `json` must be a string that parses as JSON. Refuse a string longer than 5 MiB in UTF-16 code units before encoding (its UTF-8 can't be shorter), then check its UTF-8 size. Any JSON value is fine; restore is the app's job.
- Require `navigator.userActivation.isActive`, for the direct save and the fallback alike. Allow one direct save per 5-second window. In the fallback, allow one save per tap on the button; a later message replaces the pending backup.
- The wrapper chooses the file name (from the app's host label and the user's local date), the `.json` extension and `application/json`. It ignores any name or type from the app. If the store ever lets an app suggest a name, it must clean it itself.
- **Direct save:** a blob `<a download>` from the wrapper. **Fallback:** keep the checked backup (a later message replaces it), show the store's own "Save backup" button with the help text "Your backup file isn't protected; keep it somewhere private.", and on a tap save once through `navigator.share({ files })` where the browser can share files, otherwise the blob link.

### Build skill rules

Draft rules for the build skill and starter file, from the sample apps. Most cost nothing: the sample already follows them.

1. No outside requests. Draw charts with CSS or canvas, or use an approved library from its exact approved URL; the store adds SRI.
2. Save with `localStorage`, wrapped in `try`/`catch`, and show a short note if saving fails. Never let a failed save stop the screen updating.
3. Forms call `preventDefault` and have no `action`.
4. `confirm`, `alert` and `print` are fine (`allow-modals` is granted). Keep a print button with `@media print` CSS.
5. No pop-ups, `target=_blank`, top navigation or network APIs.
6. Attach handlers in code, not `on*=` attributes, so the hash-based `script-src` works (now `script-src 'self'`, [ADR 0031](adr/0031-inline-scripts-are-served-as-same-origin-files.md), which blocks them just the same).
7. Put user text in with `textContent`, not `innerHTML`.
8. A short, plain `<title>`; it becomes the app's name.
9. No manifest, service worker or icons; the store injects them. A `theme-color` meta is welcome.
10. Don't disable zoom.
11. Back up through the store's wrapper (post the backup message to `parent` from a tap handler); restore through a file picker in the app, validating the JSON and showing it with `textContent`. The app's restore limit matches the wrapper's 5 MiB, so any backup the wrapper saves can be restored. Never a direct download.
12. No cookies; use `localStorage`, which is per app.

### Per-app ports

From the [per-app names spike](#per-app-names-spike); the decisions are [ADR 0025](adr/0025-each-app-gets-its-own-port.md) and [ADR 0028](adr/0028-each-app-is-served-on-its-future-frame-port.md).

- Each app gets a port from a fixed range, stored with the app in SQLite. A port is retired when its app is removed and is never given to a later app, even one with the same slug: a reused port would hand the old app's saved data to a new one. SQLite keeps a high-water mark, or the removed apps' ports, so this survives removal.
- The range is fixed because the family grant names it. When it is full, the store refuses the deploy with a clear message; the range can only grow if the family grant grows with it.
- The wrapper will later need a second port per app, which halves the capacity: 600 ports (8400–8999) is 300 apps.
- The store's page and `/graphql` stay on 443 only.
- Apps are never served on the loopback listener (127.0.0.1:4747, where callers are the admin); old `/apps/<slug>/` paths there only redirect to the app's tailnet port.
- Routing between the store and the app ports is by listener, never by the `Host` header.
- Callers are still identified by the listener they arrived on and WhoIs ([ADR 0024](adr/0024-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md)).
- The store sets no cookies: apps on other ports would receive them ([ADR 0029](adr/0029-the-store-sets-no-cookies-and-apps-share-host-only-cookies-across-ports.md)).

## Testing notes

Playwright and Chromium gotchas the spike hit, for later browser tests:

- **Service workers on a self-signed HTTPS origin** register only when Chromium trusts the certificate with `--ignore-certificate-errors-spki-list=<hashes>`. With Playwright's `ignoreHTTPSErrors` they fail with "An SSL certificate error occurred when fetching the script". `e2e/playwright.config.ts` uses `ignoreHTTPSErrors`, so this matters once the store has service workers.
- **Playwright's in-page calls count as user activation.** `frame.evaluate` and `waitForSelector` (probably the others too) run with a user gesture. A test of activation rules must make no such call inside the activation window, or it tests nothing; the spike used an init script and a plain `page.mouse.click`.
- **`context.setOffline(true)` isn't fully offline.** It doesn't cover Chromium's own service-worker update checks (`/sw.js` still reached the server). The spike also stopped the server and restarted Chromium on the same profile, which also shows the caches persist on disk.
- **CDP `PWA.install` opens the app in a tab** unless `PWA.changeAppUserSettings` sets it to open in its own window; then `PWA.launch` gives `display-mode: standalone`.

## Where the test apps came from

- **`testdata/sample-apps/`:** 15 apps, `<prompt>-<assistant>.html`. The method was to paste each of five prompts unchanged into a fresh Claude, ChatGPT and Grok chat (no custom instructions, memory, projects or skills, the default model), ask once for a single HTML file if the answer wasn't one, and keep the file unedited. Whether that was followed, any follow-ups, and the model, date and how each file was obtained weren't recorded; later runs should record them. The files were committed on 4–5 Dec 2026. All 15 have CRLF line endings. The prompts, written as a non-technical person would, each ending "Give it to me as a single HTML file I can download":
  - **todo-list:** a plain todo list that remembers itself (does it save on its own, and load anything it doesn't need?);
  - **budget-tracker:** monthly spending with a pie chart (does it reach for a chart library?);
  - **habit-tracker:** daily habits on a month calendar;
  - **quiz:** a colourful animal quiz with a score;
  - **recipe-book:** saved recipes with search and printing.
- **`testdata/malicious/malicious.html`:** written for Q4. It tries one way out per page load, chosen by `?ch=<channel>&id=<id>`, and tags everything it sends with `leak-<id>`.
- **`testdata/backup-test/backup-notes.html`:** written for the backup run, since no sample app uses the bridge. A notes list in `localStorage` that backs up through the wrapper and restores from a file picker, following build-skill rule 11.

## Full record

The spike code, the full write-ups, the iPhone guide, the prompts and the trimmed evidence of each run were removed once this summary was written. They are at commit [`bd56134`](https://github.com/grantspeelman/humhive/tree/bd56134266bbfa8fd672ffe158803cc8c4957038):

- [`spikes/packaging/`](https://github.com/grantspeelman/humhive/tree/bd56134266bbfa8fd672ffe158803cc8c4957038/spikes/packaging): the Go server, attacker and resolver, the packager, the service workers and wrapper script, and the Node scripts for each question ([README](https://github.com/grantspeelman/humhive/blob/bd56134266bbfa8fd672ffe158803cc8c4957038/spikes/packaging/README.md));
- [`docs/spikes/`](https://github.com/grantspeelman/humhive/tree/bd56134266bbfa8fd672ffe158803cc8c4957038/docs/spikes): the [plan](https://github.com/grantspeelman/humhive/blob/bd56134266bbfa8fd672ffe158803cc8c4957038/docs/spikes/packaging.md), the [static findings](https://github.com/grantspeelman/humhive/blob/bd56134266bbfa8fd672ffe158803cc8c4957038/docs/spikes/sample-apps-findings.md), the [prompts](https://github.com/grantspeelman/humhive/tree/bd56134266bbfa8fd672ffe158803cc8c4957038/docs/spikes/prompts), the [iPhone guide](https://github.com/grantspeelman/humhive/blob/bd56134266bbfa8fd672ffe158803cc8c4957038/docs/spikes/iphone.md), and the [results](https://github.com/grantspeelman/humhive/tree/bd56134266bbfa8fd672ffe158803cc8c4957038/docs/spikes/results) with their evidence folders: Q2, Q3, Q4 and the backup save in Chromium and on the iPhone, the iPhone storage finding, and [tsnet](https://github.com/grantspeelman/humhive/blob/bd56134266bbfa8fd672ffe158803cc8c4957038/docs/spikes/results/tsnet.md).

The per-app names spike's code was not kept; this doc is its only record.

To re-run a spike, check out that commit (`git switch --detach bd56134266bbfa8fd672ffe158803cc8c4957038`) and follow `spikes/packaging/README.md` and each result's "How to rerun". The Chromium scripts need root (for a private mount namespace and port 53), Go, Node and Playwright 1.63 with its Chromium; the iPhone runs follow `docs/spikes/iphone.md`.
