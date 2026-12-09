# Q2 in Chromium: do the apps still work?

Spike result · 9 Dec 2026 · covers question 2 of the [packaging spike](../packaging.md) in Chromium on Linux only; iPhone Safari is still to do

## Answer

**Yes, in setup (b)**, which was adopted on 9 Dec 2026 (setup (a) is dropped; see [What it means for the setup choice](#what-it-means-for-the-setup-choice)). With Chart.js vendored (npm's `chart.umd.js` in place of the requested `.min.js`) and `allow-forms allow-modals` granted, all 15 sample apps load in the sandboxed frame under the plan's app CSP, do their main action and keep their data across a reload: **15 of 15 (100%)**, above the 90% threshold. No CSP violation, no console error that matters and no request leaving the app's origin.

- **Setup (a) fails:** 3 of 15 (20%). Only the quizzes, which store nothing, work. In the other 12, `localStorage` throws in the opaque-origin frame, so data is lost on reload (7 apps) or the app cannot add anything at all (5 apps).
- **Hash-based `script-src`** (no `'unsafe-inline'` for scripts) also works for 15 of 15, and stops an injected inline handler that runs under `'unsafe-inline'`. Adopted on 9 Dec 2026.
- **Storage isolation in (b):** `localStorage` is isolated per app, and between wrapper and frame. **Cookies are not fully:** host-only cookies stay with their host, but a cookie an app sets with `Domain=spike.test` is readable by every other app's frame and wrapper page, and the same holds for every app on one tailnet. **Decided on 9 Dec 2026:** accepted, with mitigations; see [Storage isolation](#storage-isolation).
- **Tokens:** exactly as predicted, `allow-forms` is needed by the 10 apps with a form and `allow-modals` by the 7 that confirm before deleting.

## What was tested

- **Browser:** the same set-up as [Q4](q4-chromium.md#what-was-tested): Playwright 1.63.0's full Chromium 158.0.8127.36 in new headless mode, a fresh persistent profile per run, Playwright's network and storage switches dropped, Chromium's DNS sent to our logging resolver in a private mount namespace, the server on loopback only.
- **Apps:** the 15 fixtures in `testdata/sample-apps/`, unchanged on disk. Each is served through the wrapper on its own hosts: wrapper on `<app>.spike.test`, frame on `<app>-app.spike.test` in (b) or at `<app>.spike.test/app/` in (a). The headers are the plan's, word for word.
- **Packager** (`spikes/packaging/pack.go`, at serve time):
  - A static scan lists every outside URL. It found one: Chart.js 4.4.1 from jsDelivr in budget-tracker-grok.
  - Approved libraries are in `allowlist.json`. `scripts/vendor.js` fetches them into a git-ignored `.vendor/`. jsDelivr is blocked by this container's egress proxy (403), so it took `dist/chart.umd.js` from the npm tarball for `chart.js@4.4.1`, checked the tarball against the registry's sha512, and checked the file against a sha384 pin. `vendor.js` now always uses the npm source and refuses a library without a pin. The npm package has no `chart.umd.min.js`: jsDelivr's file of that name is its own re-minification of `chart.umd.js`, so it is almost certainly not byte-identical to the copy served here (not compared, as jsDelivr is unreachable). The allowlist therefore maps a URL to a package, version and file, not to exact bytes.
  - The `<script src>` is rewritten to `__vendor/chart.js@4.4.1/dist/chart.umd.js` (relative, so it sits next to the app document in both setups), with `integrity="sha384-…"` and `crossorigin="anonymous"`. An `integrity` the app gave itself is replaced, but recorded and flagged if it does not match the copy (no sample app had one). Each host serves only the libraries its app uses, with the content type from the file's extension, `X-Content-Type-Options: nosniff` and `Cross-Origin-Resource-Policy: same-site`. In (a) it also sends `Access-Control-Allow-Origin: *`, because the frame's opaque origin makes the fetch cross-origin, and SRI needs CORS there; in (b) the fetch is same-origin and gets none.
  - The wrapper injects the manifest, `apple-touch-icon`, `theme-color` and its service worker, and in (b) the app document gets the frame's service worker registration script, as in Q4. Nothing here tests them (that is Q3); they did not break any app.
- **Run-time discovery:** the plan's "run without the CSP, then with it" was done as one run that keeps the app in the sandboxed frame: the downloaded document unpackaged, with the app CSP sent as `Content-Security-Policy-Report-Only`. Every outside load is then attempted (our resolver refuses outside names, so nothing leaves), logged by Playwright and the resolver, and reported by the CSP. Because nothing loads, anything a first outside load would itself load (fonts named in a Google Fonts stylesheet, nested esm.sh imports, script loaders) cannot show up. For this sample that is covered: once vendored, Chart.js ran with no request and no CSP report. To do: a discovery run with the network on, for samples with real libraries.
- **Smoke checks** (`scripts/q2-apps.js`), written per app, run in the frame:
  - **Todo lists:** add two tasks, tick one, clear completed, tick the other. After a reload: the second is there and ticked, the first gone.
  - **Budget trackers:** add two expenses, check the total, delete one (accepting a `confirm` if there is one), check the total. For budget-tracker-grok, also check Chart.js drew the pie. After a reload: one expense, the right total (and the pie).
  - **Habit trackers:** add habits (habit-tracker-grok by button and by Enter), tick today, delete one with `confirm`. After a reload: the tick is there, the deleted habit gone.
  - **Quizzes:** answer all 10 questions correctly and check the final score is 10 out of 10. Nothing to persist.
  - **Recipe books:** add two recipes, search for one ingredient, delete a recipe with `confirm`, press Print. After a reload: the remaining recipe and its ingredients.
  - **Probes** (recorded, not part of the verdict): recipe-book-claude's own backup button (a direct download) and restore from a file; recipe-book-grok's escaping bug, with a recipe name that injects `<img onerror>`.
  - Dialogs are accepted. Everything is recorded per app: CSP reports, console errors, page errors, dialogs, downloads, every request that leaves the requester's own host (from the frame, the wrapper or either service worker) and every DNS lookup outside the test domains.
- **Storage isolation:** after the smoke checks in (b) and (a), the first app's frame and its wrapper page write a `localStorage` canary, a host-only cookie and a cookie with `Domain=spike.test`. Then every app's frame and wrapper page report what they can see.
- **Runs:** `discover`, `b` (the chosen setup and tokens), `b-hash`, `a`, and `b-forms`, `b-modals` and `b-no-tokens` for the tokens.

## How to rerun

As root, with Go, Node and Playwright 1.63 with its Chromium installed:

```sh
cd spikes/packaging
node scripts/q2.js                                     # every run and app, about 12 minutes
node scripts/q2.js --runs b,a --apps quiz-grok,todo-list-claude
```

It fetches the approved libraries first if `.vendor/` lacks them or they no longer match their pins (outside the namespace, since that needs the proxy), then writes `results/q2-<time>/results.md`, `results.json`, the logs and the packaged documents; `results/` is not committed. The run quoted here is kept, trimmed, in [`q2-chromium-evidence/`](q2-chromium-evidence/) ([the full run](q2-chromium-evidence/full-run-2026-12-09T15-41.md), `results/q2-2026-12-09T15-41-43-569Z`). After review, the serving of vendored files changed (per app, CORS only in (a), CORP and `nosniff` added) and budget-tracker-grok was rerun in the discovery, (b), hash and (a) runs, with the same results ([that rerun](q2-chromium-evidence/budget-tracker-grok-rerun-2026-12-09T15-56.md), `results/q2-2026-12-09T15-56-31-580Z`). See also the [spike code README](../../../spikes/packaging/README.md).

## Results

"Main action" and "Persists" are the smoke check's two halves; "–" means not applicable (quizzes store nothing) or not reached. "Outside requests" counts requests from the app frame, the wrapper or their service workers to any host other than their own. In both setups the wrapper page logged a 404 for `/favicon.ico` (Chromium asks the top page's host); that is ours, not the app's, and is left out.

| App | Setup | Loads | Main action | Persists | CSP violations | Outside requests | Verdict | Cause |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| todo-list-claude | (b) | yes | yes | yes | none | none | works | |
| todo-list-claude | (a) | yes | yes | **no** | none | none | fails | Storage blocked, silent |
| todo-list-chatgpt | (b) | yes | yes | yes | none | none | works | |
| todo-list-chatgpt | (a) | yes | yes | **no** | none | none | fails | Storage blocked, warns |
| todo-list-grok | (b) | yes | yes | yes | none | none | works | |
| todo-list-grok | (a) | yes | **no** | – | none | none | fails | Storage blocked, breaks |
| budget-tracker-claude | (b) | yes | yes | yes | none | none | works | |
| budget-tracker-claude | (a) | yes | yes | **no** | none | none | fails | Storage blocked, silent |
| budget-tracker-chatgpt | (b) | yes | yes | yes | none | none | works | |
| budget-tracker-chatgpt | (a) | yes | yes | **no** | none | none | fails | Storage blocked, warns |
| budget-tracker-grok | (b) | yes | yes | yes | none | none | works | Chart.js vendored (fixable at upload) |
| budget-tracker-grok | (a) | yes | **no** | – | none | none | fails | Storage blocked, breaks. Chart.js itself loaded: `typeof Chart` is `function` right after load (rerun), fetched cross-site from the opaque origin with no SRI or CORS error |
| habit-tracker-claude | (b) | yes | yes | yes | none | none | works | |
| habit-tracker-claude | (a) | yes | yes | **no** | none | none | fails | Storage blocked, silent |
| habit-tracker-chatgpt | (b) | yes | yes | yes | none | none | works | |
| habit-tracker-chatgpt | (a) | yes | yes | **no** | none | none | fails | Storage blocked, warns |
| habit-tracker-grok | (b) | yes | yes | yes | none | none | works | |
| habit-tracker-grok | (a) | yes | **no** | – | none | none | fails | Storage blocked, breaks |
| quiz-claude | (b) | yes | yes | – | none | none | works | |
| quiz-claude | (a) | yes | yes | – | none | none | works | |
| quiz-chatgpt | (b) | yes | yes | – | none | none | works | |
| quiz-chatgpt | (a) | yes | yes | – | none | none | works | |
| quiz-grok | (b) | yes | yes | – | none | none | works | |
| quiz-grok | (a) | yes | yes | – | none | none | works | |
| recipe-book-claude | (b) | yes | yes | yes | none | none | works | |
| recipe-book-claude | (a) | yes | **no** | – | none | none | fails | Storage blocked: "won't let me save" alert, stays on the form |
| recipe-book-chatgpt | (b) | yes | yes | yes | none | none | works | |
| recipe-book-chatgpt | (a) | yes | yes | **no** | none | none | fails | Storage blocked, warns |
| recipe-book-grok | (b) | yes | yes | yes | none | none | works | |
| recipe-book-grok | (a) | yes | **no** | – | none | none | fails | Storage blocked, breaks |

Both rows use `allow-forms allow-modals` and the packaged document. Every failure in (a) has the same cause: reading `localStorage` throws "SecurityError: Failed to read the 'localStorage' property from 'Window': The document is sandboxed and lacks the 'allow-same-origin' flag." In the plan's classes that **needs a sandbox relaxation** (`allow-same-origin`, which is setup (b)), so it is the setup decision itself, not a per-app fix.

**Other runs:**

| Run | Works | Failures and cause |
| --- | --- | --- |
| Discovery: (b), unpackaged, CSP report-only | 14 of 15 | budget-tracker-grok: Chart.js not loaded ("ReferenceError: Chart is not defined"; the list still updates, the pie does not). **Fixable at upload** (vendoring), so it counts as a pass |
| (b), hash-based `script-src` | 15 of 15 | none |
| (b) + `allow-forms` only | 8 of 15 | the 7 that `confirm` before deleting: "Ignored call to 'confirm()'", so nothing is deleted |
| (b) + `allow-modals` only | 5 of 15 | the 10 with a form: "Blocked form submission to '' because the form's frame is sandboxed and the 'allow-forms' permission is not set", so nothing is added |
| (b), neither token | 3 of 15 | the 12 above (only the quizzes work) |

In the plan's terms both tokens are relaxations, and both are already granted.

**Outside URLs.** The discovery run saw exactly one: budget-tracker-grok's `https://cdn.jsdelivr.net/npm/chart.js@4.4.1/dist/chart.umd.min.js`, as a request (`net::ERR_NAME_NOT_RESOLVED`), a DNS lookup and a `script-src-elem` report. Nothing else, in any app, in any run. Once vendored, Chart.js made no requests and caused no CSP report, so it needs neither an outside host nor `'unsafe-eval'`. The only other outside DNS lookups were `accounts.google.com` and `redirector.gvt1.com`, which Chromium itself makes (no page requested them); they show up because the harness drops Playwright's `--disable-background-networking`.

**Console.** Apart from the storage errors in (a), the only console error from an app was "Blocked autofocusing on a <input> element in a cross-origin subframe" (todo-list-grok's `autofocus`, in both setups): the input is not focused on load. Cosmetic.

## Storage isolation

todo-list-chatgpt (the first app in the run) wrote the canaries; every app's frame and wrapper page then read what they could.

| What | Setup (b) | Setup (a) |
| --- | --- | --- |
| `localStorage` canary from app 1's frame | Only app 1's frame | Cannot be written: the frame throws `SecurityError` |
| `localStorage` canary from app 1's wrapper | Only app 1's wrapper | Only app 1's wrapper |
| Host-only cookie from app 1's frame | Only app 1's frame | Cannot be written: `document.cookie` throws `SecurityError` |
| `Domain=spike.test` cookie from app 1's frame | **Every app's frame and every wrapper page** | Cannot be written |
| `Domain=spike.test` cookie from app 1's wrapper | **Every app's frame** and every wrapper page | Every wrapper page; no frame can read cookies |

So in (b) each app's `localStorage` is its own, and the wrapper and frame do not share it, but cookies can be scoped to the whole site, not just the host: any app can set a cookie for the whole site (`Domain=`) and any other app can read it. Host-only cookies stay with their host. (Corrected on 9 Dec 2026: this used to say cookies are always scoped to the site.) Neither the CSP nor the sandbox can stop the tailnet-wide sharing while `allow-same-origin` is set; a script injected by the store could hide `document.cookie`, but the app can still reach the original through `Document.prototype` (not tested).

In real use it is wider than in the spike:

- **One site per tailnet.** `ts.net` is on the Public Suffix List (checked: in its private section, submitted by Tailscale), so `<tailnet>.ts.net` is one site. Every `<app>.<tailnet>.ts.net` host is on it, with the store's own pages and **every other HTTPS service on that tailnet**, Snugcubby's or not.
- **The step 6 port fallback is worse.** Cookies ignore ports, so if wrapper and frame (or several apps) are ports of one node's host name, even host-only and `__Host-` cookies are shared between them.
- **Cookie bombing.** An app can fill the site's cookie jar (Chrome keeps about 180 cookies per site) with large cookies. That evicts other cookies, including a store `__Host-` session cookie, and makes the `Cookie` header so large that requests to every app, the store and other services on the tailnet fail. `__Host-` does not stop it (figures from the review; not tested here).
- **`SameSite` does not help.** Apps and store pages are same-site, so `SameSite` cookies go with any request from an app to the store. Today it is the app CSP (`connect-src 'self'`, `form-action 'none'`, `frame-src 'none'`), the wrapper CSP's `frame-src` (which stops the app frame navigating itself to a store URL with `location =`, though only after DNS and TLS, as in [Q4](q4-chromium.md#the-leaks-and-their-evidence)) and the sandbox (no top navigation, no pop-ups) that stop apps sending requests to the store.

What it opens: app A can hand data to app B, or read cookies that B (or another service on the tailnet) set for the whole site; an app can toss cookies at the store's hosts; and an app can evict cookies or break requests across the tailnet. None of the 15 sample apps uses cookies. It does not get data off the device (Q4 covers that), but it does break "each app is isolated from the others" for cookies. The plan's failure row "Setup (b) leaks storage between apps or wrapper and frame" applies, for cookies. Mitigations weighed:

- The store and wrapper never set `Domain` cookies, and use `__Host-` cookies (host-only, `Secure`, `Path=/`, cannot be set or overwritten from a sibling host), `HttpOnly` where possible. Better, the store does not rely on cookies for its sessions at all.
- The store's servers tolerate or ignore oversized `Cookie` headers.
- The build skill says "no cookies; use `localStorage`" (costs nothing in this sample), and the upload check flags `document.cookie` and `cookieStore`. That only catches apps that use cookies openly; it protects nothing, since a deliberate app can easily hide either.
- A different site per app would close it, but that needs a registrable domain per app, which per-app hosts under one `ts.net` tailnet name are not.

**Conclusion:** host-only cookies (best as `__Host-`) keep the store's own cookies from being read by apps and from being overwritten by them; the upload check adds nothing to that. Neither closes app-to-app exchange, jar eviction or the header-size denial of service.

**Decision (9 Dec 2026):** the user accepts that cookies set for the whole tailnet are shared, with these mitigations:

- The store's cookies must be `__Host-` cookies, so apps cannot read or overwrite them. A plain host-only cookie is not enough: an app can shadow it with a same-named `Domain=` cookie (cookie tossing), which `__Host-` rules out. Neither stops eviction.
- The store does not depend on cookies for sign-in or sessions, so evicting them doesn't sign anyone out.
- The store tolerates oversized `Cookie` headers, rather than failing.
- The build skill tells apps not to use cookies and to use `localStorage`, which is per origin ([draft rule 12](../sample-apps-findings.md#draft-rules-for-the-build-skill)).
- The upload check flags `document.cookie` and `cookieStore` use (advisory only).

Still accepted risk: apps exchanging data through tailnet-wide cookies; an app planting tailnet-wide cookies that other tailnet services receive; and jar flooding that breaks requests to other tailnet services that do not tolerate oversized `Cookie` headers. Snugcubby's own server, which serves the store and every app's wrapper and frame hosts, tolerates them; that should be tested up to the browser's full jar size when the drop page is built.

Not checked: IndexedDB, the Cache API, service workers and `BroadcastChannel`, which are per origin like `localStorage` (and per partition), so expected to be isolated the same way.

## Origin-Agent-Cluster in setup (a)

Q4 flagged a warning in (a); it appears here for every app, from the app document at `/app/`: "The page requested an origin-keyed agent cluster using the Origin-Agent-Cluster header, but could not be origin-keyed since the origin 'https://<app>.spike.test:8443' had previously been placed in a site-keyed agent cluster." It names the wrapper's origin, the URL the frame document was loaded from, not the frame's own origin (which is opaque). In (b) it never appears.

It does not seem to weaken isolation: the frame itself reports `self.origin` as `null` and `window.originAgentCluster` as `true`, the wrapper also reports `true`, the frame cannot read the wrapper's `localStorage` or cookies (above), and Q4 showed `document.domain` and `parent.document` both blocked in (a). Why Chromium says the wrapper's origin was site-keyed was not investigated further. On this evidence the warning is harmless; Safari still has to be checked.

## Hash-based script-src

The variant replaces `script-src 'self' 'unsafe-inline'` with `script-src 'self' 'sha256-…'`, one hash per inline `<script>`, computed at serve time from the document being served (every sample app has exactly one).

- **All 15 apps work**, with no CSP report.
- **It stops injected handlers.** recipe-book-grok puts recipe names into `innerHTML` unescaped (see the [static findings](../sample-apps-findings.md#other-csp-points)). A recipe named `<img src="q2-xss.png" onerror="window.q2xss=1">`: under `'unsafe-inline'` the handler ran; under hashes it did not, with a `script-src-attr` report ("Executing inline event handler violates …").
- **What it needs:**
  - The hash must be of the script text after the HTML parser's newline normalisation (CRLF and lone CR become LF). All 15 fixtures have CRLF line endings, so hashing the raw bytes would not match, per the HTML spec (not tried).
  - `'self'` stays, for vendored libraries and for scripts the store injects. The only injected app-side script, the frame's service worker registration in (b), is an external file, so it needs no hash; any inline script the store injects later would need its own.
  - Apps with `on*=` attributes or `javascript:` URLs would break (none in the sample; the build skill already says to attach handlers in code). Hashes would need `'unsafe-hashes'` to allow those, which is not worth it.
  - The packager must re-hash whenever the document changes; it already rewrites the document at upload.
- `style-src 'unsafe-inline'` stays: 6 apps use `style=` attributes.

## Predictions from the static findings

From [sample-apps-findings.md](../sample-apps-findings.md#predictions-for-questions-24):

| Prediction | Result |
| --- | --- |
| One outside URL (Chart.js); nothing else at run time | **Held.** Discovery found only that URL; Chart.js itself requests nothing |
| Chart.js 4.4.1 needs no `'unsafe-eval'` | **Held.** No CSP report with the pie drawn |
| In (b) with both tokens all 15 work once Chart.js is vendored | **Held.** 15 of 15 |
| In (a) `localStorage` throws | **Held.** `SecurityError` on reading `localStorage` |
| Storage "if blocked": Claude silent, ChatGPT warns, Grok breaks | **Held** for all 12. The 4 ChatGPT apps show their warning in (a) (for example "Browser storage is unavailable. Changes may not be saved when you close this page."); the 3 Claude apps carry on and lose the data on reload; the 4 Grok apps add nothing visible (uncaught `SecurityError` in the handler) |
| In (a) "counting visible breakage alone 11 of 15 work" | **Did not hold: 10 of 15.** recipe-book-claude's save failure (its `alert`, then staying on the form) means no recipe is ever added, which the count missed. Counting lost data, 3 of 15, as predicted |
| `allow-forms` needed by the 10 apps with a form | **Held**, exactly those 10. habit-tracker-grok (no form) adds by button and Enter without it |
| `allow-modals` needed by the 7 that use `confirm` | **Held**, exactly those 7: without it `confirm` returns false and delete does nothing |
| `form-action 'none'` does not matter (all call `preventDefault`) | **Held.** No `form-action` report |
| recipe-book-claude's backup needs `allow-downloads`; restore needs no token | **Held.** "Download is disallowed … ‘allow-downloads’ is not set"; restore from a file worked |
| A hash-based `script-src` is possible (no `on*=` attributes) | **Held.** 15 of 15, and it blocks injected handlers |
| No sample app uses a channel on the malicious list | **Held.** No outside request from any app in any packaged run |

Not checked: `print()` output (headless Chromium shows no print dialog; with `allow-modals` the call is not ignored, as in Q4), recipe-book-chatgpt's `beforeunload` prompt, and the two ChatGPT apps that write storage on first load.

## What it means for the setup choice

- **(b) passes Q2 in Chromium** at 15 of 15 with `allow-forms allow-modals` and vendoring, and also with hash-based `script-src`. **(a) fails** at 3 of 15, all for the same cause (no storage in an opaque origin), so it is not a per-app fix. Q4 found no difference between the setups for getting data out. Together that points to (b), as predicted, and (b) was adopted on 9 Dec 2026. That each app can get its own wrapper and frame names with HTTPS on a real tailnet is still to be proven in the step 6 spike.
- **The cost of (b)** found here is the cookie gap above: site-wide cookies are shared between apps, and with every service, on one tailnet. It was accepted with mitigations on 9 Dec 2026 (see [Storage isolation](#storage-isolation)); it does not change the choice, since (a) does not work for 12 of 15 apps.
- **Hash-based `script-src`** costs nothing for this sample and stops script injected through `innerHTML`. Adopted on 9 Dec 2026: the packager computes the hashes at upload.
- **Vendoring** worked with SRI in both setups (in (a), `typeof Chart` is `function` right after load, though the app then fails on storage). The store should vendor from the npm package with the registry's integrity checked, and pin the result; the CDN's `.min.js` file may not exist in the package, so the allowlist names a package, version and file.

## Known gaps

- **Chromium only.** No WebKit or iPhone Safari here. Safari partitions storage and applies tracking prevention differently, is known to delete script-writable storage of sites (not home-screen apps) after 7 days without a visit, and may treat same-site frames differently; Q2 has to be repeated on the iPhone, at least by hand on a sample.
- **How close to a user's Chrome:** as in [Q4](q4-chromium.md#known-gaps): new headless Chromium as root (`--no-sandbox`), an enterprise-managed build, mouse clicks rather than taps. Headless Chromium shows no print dialog, so Print was only pressed, not seen.
- **The sample:** 15 apps from our own five prompts, below the plan's 20–30, with one library; nothing here tests Google Fonts, Tailwind Play, Babel, esm.sh or import maps.
- **Discovery with the network off:** loads that only a first outside load would trigger cannot be seen (see [What was tested](#what-was-tested)); a run with the network on is still to do.
- **The static scan** is regex-based and has gaps, none of which matter for this sample: ES module `import` specifiers, `import()` and import maps are listed only as "mention", not as loads; an unquoted `src=` is found but not rewritten; URLs with `&amp;` in an attribute are unescaped for the list but must match the raw text to be rewritten; and a `>` inside an attribute value cuts a tag short.
- **Plan columns not covered:** "`connect-src 'self'` working" (no sample app makes a request to its own origin) and "which service worker controls the frame and its vendored files" are left to Q3. The frame's service worker registers during the first load, after Chart.js has loaded, so it can only cache the library from a later fetch; Q3 should precache vendored files. Both are now answered in Chromium by [Q3](q3-chromium.md): the frame can fetch its own origin under `connect-src 'self'`, and in (b) the frame's own service worker controls it and precaches the document and Chart.js at install.
- **The smoke checks** cover each app's main action and persistence, written by us; they do not exercise every feature (month navigation, editing, streak counts and so on).
- **The vendored Chart.js** is npm's `dist/chart.umd.js`, not jsDelivr's re-minified `chart.umd.min.js`, which is almost certainly different bytes; jsDelivr is blocked here, and the npm source is what the store should use anyway.
- **Not tested here:** offline and install (Q3), the wrapper's JSON backup with a real app (no sample app uses the bridge), storage other than `localStorage` and cookies.
