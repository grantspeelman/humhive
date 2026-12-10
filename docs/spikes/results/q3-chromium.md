# Q3 in Chromium: install and offline

Spike result · 9 Dec 2026 · covers question 3 of the [packaging spike](../packaging.md) in Chromium on Linux only; iPhone Safari is still to do

## Answer

**Yes for the Chromium half, in setup (b), with two caveats.** The plan's Q3 bar is per app, on desktop Chrome *and* iPhone Safari: the app installs with its own name and icon, opens full screen and opens offline after one online visit. This run shows only the Chromium half. With the chosen configuration (`allow-forms allow-modals` and the hash-based `script-src`), all **15 of 15** sample apps meet it in Chromium. Each one:

- has a valid manifest that Chromium picks up, with no installability errors;
- installs and opens in its own window (`display-mode: standalone`);
- opens offline with the data from its online visit, both under Chromium's offline mode and with the server stopped and Chromium restarted;
- passes its whole smoke check again while offline, with the server stopped.

"After one online visit" needs a qualification. Before going offline, the script loads each app in Chromium four times: the visit itself, the reload in its smoke check, `start_url` in a new page, and the installed app's launch. But both workers' caches were already complete when first read, right after the first load and before any of the others (see [Results](#results)).

- **Manifest:** `name` from `<title>`, `short_name` the title cut to 12 characters, `start_url` and `scope` on the wrapper, `display: standalone`. Both icons decode at 192×192 and 512×512. The page also has `apple-touch-icon` and `theme-color`.
- **Harness fix (start_url):** before Q3, `start_url` kept only `?setup=b`. An installed app would then have opened without `allow-forms allow-modals`, which breaks the 12 apps that need them (Q2's no-token run). `start_url` now carries the whole query the app was installed from, and `id` is fixed to `/`. The store has no such query, so its `start_url` is simply `/`. Q3 checks that `start_url` opens the same sandbox and frame URL as the page that was visited.
- **Wrapper service worker:** it controls the wrapper page after the first visit. It caches the wrapper page, its manifest, script, style and both icons. It cannot cache the app document in (b), because that document is on another origin; the frame's own worker does that.
- **Frame service worker in (b):** the frame origin's own worker (`<app>-app…/app-sw.js`) controls the frame document after the first visit. This was before any reload, through `clients.claim()`. Its cache now holds the app document, its registration script and the vendored files, all precached at install. budget-tracker-grok's Chart.js is therefore cached on the first visit, not the second. The pie chart draws offline.
- **Offline:** every app renders and shows the data saved during the online visit. That is checked by the app's own persistence check and by a marker value the script wrote into the frame's `localStorage` online, which no app writes. Both offline steps read the online visit's own writes: the first leaves storage alone. A reload works. In the second step, last, the whole smoke check passes again from cleared storage (main action, reload, data kept).
- **`connect-src 'self'`** (the gap Q2 left): in every app, the frame can `fetch` its own origin (200). A fetch to the wrapper's origin is blocked, with a `connect-src` report.
- **Setup (a), control** (two apps): as the plan expected. In the opaque-origin frame, `navigator.serviceWorker` throws `SecurityError`. The wrapper's worker never sees the frame's navigation, even with the app document in its cache. Offline, the frame shows Chromium's error page.

**Caveat 1: a host that does not answer.** The service workers are network first: they use the cache only once a fetch *fails* or answers with an error. A stopped server fails at once. A host that accepts connections and never answers (a stand-in for a laptop that is asleep) holds each request until Chromium gives up, about 30 seconds per request. budget-tracker-grok then took **90 seconds** to render: wrapper page, then app document, then Chart.js. With a 3-second network timeout in both workers, it took **9 seconds**. This hang case, not the stopped server, is the realistic one for a sleeping laptop: on a tailnet, MagicDNS still resolves an offline peer's name, so requests do not fail at once as they do here with the resolver stopped. Real hosts were not tested, so the figures for a sleeping Tailscale host may differ. The design should not use plain network first; it is now decided to be cache first, then refresh, which Q3 did not test; see [What it means](#what-it-means-for-the-design).

**Caveat 2: install itself is not seen as a user sees it.** Headless Chromium shows no install prompt, app window, home-screen icon or splash screen. Install was driven through CDP (`PWA.install`, `PWA.launch`), and "standalone" means the launched page matches `display-mode: standalone`. A person still has to check the real prompt, icon and window. On the iPhone, the plan's pass bar ("installs with its own name and icon, opens full screen and opens offline") is still entirely to do.

## What was tested

- **Browser:** as in [Q2](q2-chromium.md#what-was-tested): Playwright 1.63.0's full Chromium 158.0.8127.36 in new headless mode. Playwright's network and storage switches are dropped. Chromium's DNS goes to our logging resolver in a private mount namespace. The server listens on loopback only, and the generated certificates are trusted with `--ignore-certificate-errors-spki-list`. Each run uses its own persistent profile. In the host-gone step that profile is kept and reopened.
- **Apps:** the 15 fixtures in `testdata/sample-apps/`, unchanged on disk and packaged at serve time as in Q2. The wrapper is on `<app>.spike.test` and the frame on `<app>-app.spike.test`. Headers are the plan's, word for word.
- **Configuration (run `b`):** setup (b), `sandbox="allow-scripts allow-same-origin allow-forms allow-modals"`, the app CSP with `script-src 'self' 'sha256-…'`. The control (run `a`) uses setup (a) with the same tokens and CSP, on quiz-claude (stores nothing) and budget-tracker-grok (vendored library).
- **Service workers** (`spikes/packaging/static/sw.js`, `app-sw.js`), changed for Q3:
  - **Precache lists:** the server fills in each worker's list (`precacheList` in `apps.go`), as the store would at upload. The wrapper's worker gets the wrapper page, manifest, `wrapper.js`, `wrapper.css` and both icons. In (a) it also gets the app document and its vendored files, which sit on the wrapper's host. The frame's worker gets the app document, `app-sw-register.js` and the app's vendored files.
  - **Registration query:** each page registers its worker with its own query, so the cached URLs are exactly the ones this configuration opens. Cache lookups are by exact URL. Before, the fallback used `ignoreSearch`, which returns the first match, so a precached `/` (default setup, no tokens) could have been returned for `/?setup=b&tokens=…`.
  - **Failed answers:** a response that is not ok (a 502 from a proxy, say) is replaced by the cached copy when there is one, and a 206 is never cached.
  - **`sw-timeout=<ms>`:** an option that makes both workers answer from the cache when the network is slower than that. It was tried only in the hang run.
- **Per app, in one browser profile:**
  1. **Online, one visit.** Open the wrapper URL. Wait (up to 15 s) for each worker to control its document. Read the manifest and installability errors through CDP (`Page.getAppManifest`, `Page.getInstallabilityErrors`). Decode both icons. Check that `start_url` opens the same sandbox and frame URL as the visited page. Separately, fetch the old `/?setup=b` start URL outside Chromium to record what it would have opened. List both workers' caches. From the frame, fetch its own URL and the wrapper's icon. Run the smoke check from `q2-apps.js` and reload. Install with CDP `PWA.install`. Set the app to open in its own window with `PWA.changeAppUserSettings`; installed through CDP it opens in a tab otherwise, which a real install does not. Launch it with `PWA.launch`, then check `display-mode: standalone`, the title and that the app renders.
  2. **Offline, emulated.** Call `context.setOffline(true)` and open each app's `start_url` in a new page.
  3. **Offline, host gone.** Close Chromium. Stop the server, which takes the DNS resolver with it, and check nothing answers on its port. Start Chromium again on the same profile and launch each installed app with `PWA.launch`.

  Steps 2 and 3 check these, in this order:
  - **opens:** the wrapper and the app render;
  - **survives:** the marker written into the frame's `localStorage` during the online visit is there, and the app shows the data saved online (the smoke check's persistence half; for budget-tracker-grok this includes the pie);
  - **reload:** the page reloads and the app renders;
  - **smoke** (step 3 only): with `localStorage` cleared, the whole smoke check runs again: main action, reload, data kept. It is the only offline check that changes storage, so it runs last, and step 2 leaves storage untouched; the marker step 3 reads is the online visit's own write.

  An app passes only if every one of these passes (smoke in step 3), the frame is controlled by its own worker in both, and the host-gone step opened the installed app with `PWA.launch` in standalone mode.
- **Why both offline modes:** `setOffline` is Chromium's network emulation. Pages see `navigator.onLine === false`, but Chromium's own service worker update checks are not covered: a request for `/sw.js` and `/app-sw.js` per app reached the server while "offline", listed in the evidence. The pages' and workers' own fetches did not. Stopping the server leaves nothing to answer, and restarting Chromium shows that the workers and caches persist on disk, not just in memory. Here `navigator.onLine` stays `true`, as on a phone with Wi-Fi but no host. Requests fail at once, though (the name no longer resolves), which a sleeping host on a tailnet would not do; the hang run below covers that case. Neither mode is a phone in flight mode.
- **Hang:** after the online visit and install, the server is stopped. A listener on its port accepts TCP and never answers, and Chromium is sent there with `--host-resolver-rules`. The run times how long the wrapper page and the app take to appear, with the workers as they are (`hang`) and with `sw-timeout=3000` (`hang-timeout`). This is one app, budget-tracker-grok, the only one with a vendored file.

## How to rerun

As root, with Go, Node and Playwright 1.63 with its Chromium installed:

```sh
cd spikes/packaging
node scripts/q3.js                                   # b (15 apps), a (2), hang and hang-timeout (1 each), about 3 minutes
node scripts/q3.js --runs b --apps quiz-grok,budget-tracker-grok
```

It writes `results/q3-<time>/results.md`, `results.json` and one log directory per run; `results/` is not committed. The run quoted here is kept, trimmed, in [`q3-chromium-evidence/`](q3-chromium-evidence/) ([the full run](q3-chromium-evidence/full-run-2026-12-09T18-53.md), `results/q3-2026-12-09T18-53-45-909Z`). See also the [spike code README](../../../spikes/packaging/README.md#run-question-3).

## Results

Setup (b), chosen tokens and hash-based `script-src`. Column notes:

- **Installs:** no installability errors, installed through CDP, launched standalone, renders.
- **Wrapper SW / frame SW:** which worker controls each document after the one online visit.
- **Frame SW cache:** what the frame's worker had cached when first read, right after the first load (so at install). "doc" is the app document and "reg" its registration script.
- **Emulated** and **host gone:** "opens, survives, reload, smoke", as defined above; the emulated step runs no smoke check ("–"). For the quizzes, which store nothing, "survives" is the marker alone. The online marker was found in both steps for every app.

| App | Online smoke check | Installs | Wrapper SW | Frame SW | Frame SW cache | `connect-src` self / wrapper | Emulated offline | Host gone (launched) | Verdict |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| todo-list-chatgpt | yes | yes | own | own | doc, reg | 200 / blocked | yes, yes, yes, – | yes, yes, yes, yes | pass |
| todo-list-claude | yes | yes | own | own | doc, reg | 200 / blocked | yes, yes, yes, – | yes, yes, yes, yes | pass |
| todo-list-grok | yes | yes | own | own | doc, reg | 200 / blocked | yes, yes, yes, – | yes, yes, yes, yes | pass |
| budget-tracker-chatgpt | yes | yes | own | own | doc, reg | 200 / blocked | yes, yes, yes, – | yes, yes, yes, yes | pass |
| budget-tracker-claude | yes | yes | own | own | doc, reg | 200 / blocked | yes, yes, yes, – | yes, yes, yes, yes | pass |
| budget-tracker-grok | yes | yes | own | own | doc, reg, Chart.js | 200 / blocked | yes, yes, yes, – | yes, yes, yes, yes | pass; pie drawn offline |
| habit-tracker-chatgpt | yes | yes | own | own | doc, reg | 200 / blocked | yes, yes, yes, – | yes, yes, yes, yes | pass |
| habit-tracker-claude | yes | yes | own | own | doc, reg | 200 / blocked | yes, yes, yes, – | yes, yes, yes, yes | pass |
| habit-tracker-grok | yes | yes | own | own | doc, reg | 200 / blocked | yes, yes, yes, – | yes, yes, yes, yes | pass |
| quiz-chatgpt | yes | yes | own | own | doc, reg | 200 / blocked | yes, yes, yes, – | yes, yes, yes, yes | pass |
| quiz-claude | yes | yes | own | own | doc, reg | 200 / blocked | yes, yes, yes, – | yes, yes, yes, yes | pass |
| quiz-grok | yes | yes | own | own | doc, reg | 200 / blocked | yes, yes, yes, – | yes, yes, yes, yes | pass |
| recipe-book-chatgpt | yes | yes | own | own | doc, reg | 200 / blocked | yes, yes, yes, – | yes, yes, yes, yes | pass |
| recipe-book-claude | yes | yes | own | own | doc, reg | 200 / blocked | yes, yes, yes, – | yes, yes, yes, yes | pass |
| recipe-book-grok | yes | yes | own | own | doc, reg | 200 / blocked | yes, yes, yes, – | yes, yes, yes, yes | pass |

"Own" means `<app>.spike.test/sw.js` for the wrapper and `<app>-app.spike.test/app-sw.js` for the frame. Both control their documents on the first visit and again after Chromium is restarted offline. The wrapper's cache in every app is the wrapper page, manifest, `wrapper.js`, `wrapper.css` and both icons. All three online steps passed for every app: loads, main action, and data kept after a reload.

**Manifest**, the same shape for every app (budget-tracker-grok as the example):

```json
{"id":"/","name":"Monthly Budget","short_name":"Monthly Budg","start_url":"/?setup=b&tokens=forms%2Cmodals&csp=hash",
 "scope":"/","display":"standalone","theme_color":"#3b6ea5","background_color":"#ffffff",
 "icons":[{"src":"/__snug/icon-192.png","sizes":"192x192","type":"image/png"},
          {"src":"/__snug/icon-512.png","sizes":"512x512","type":"image/png"}]}
```

- `Page.getAppManifest` reported no errors for any app, and `Page.getInstallabilityErrors` was empty for every app.
- The 12-character `short_name` cut keeps only 2 titles whole ("To-do", "Todo"). It ends 3 more at a word break ("Little Steps", "Wild Wonders", "Wild Animal"). The other 10 are cut mid-word, for example "Monthly Budg", "Habit Tracke" and "My to-do lis". The rule is still a placeholder; see [Known gaps](#known-gaps).
- `theme_color` came from the app for quiz-chatgpt (`#126b60`) and is the default for the rest. The icons are plain squares in that colour.
- The launched app's title is the app's `<title>` in every case.

**start_url.** Every app's `start_url` opened `sandbox="allow-scripts allow-same-origin allow-forms allow-modals"` and the same frame URL as the visited page. Fetched separately, the old `/?setup=b` gives `sandbox="allow-scripts allow-same-origin"`. That is Q2's no-token configuration, under which only the 3 quizzes work.

**Setup (a), control:**

| App | Online smoke check | Installs | Frame SW | Offline (both modes) |
| --- | --- | --- | --- | --- |
| quiz-claude | yes | yes | **none**: "Service worker is disabled because the context is sandboxed and lacks the 'allow-same-origin' flag" | **no**: the frame shows `chrome-error://chromewebdata/` |
| budget-tracker-grok | **no** (storage, as in Q2) | yes | **none**, same | **no**, same |

The wrapper's worker in (a) had the app document (`/app/?…`) and Chart.js in its cache. Its request list shows it fetched them once, at install. Offline, it served the wrapper page, but the frame's navigation never reached it. In (a), the frame's `fetch` of its own URL fails ("Failed to fetch") with no CSP report: the frame's origin is opaque, so its own host is cross-origin and the response carries no CORS header. The fetch to the wrapper's host is allowed there, because it is the frame's `'self'` by URL.

**Hang** (budget-tracker-grok, host accepts TCP and never answers):

| Workers | Wrapper page committed after | App rendered after | Connections the host accepted |
| --- | --- | --- | --- |
| Network first, cache on failure (as built) | 30.0 s | 90.1 s | 9 |
| Same, cache after 3 s without an answer (`sw-timeout=3000`) | 3.0 s | 9.2 s | 8 |

The 30 seconds per stage are consistent with Chromium giving up on a connection after 30 seconds without a TLS answer; the reason was not traced further. There are three stages one after another: the wrapper page, the frame document and Chart.js. With the timeout, each stage costs 3 seconds instead. The app works the same once it renders.

**Console.** No page errors in any app in any step. The console errors online were these:

- the wrapper's `/favicon.ico` 404, as in Q2;
- the deliberate `connect-src` block of the wrapper fetch;
- todo-list-grok's "Blocked autofocusing … in a cross-origin subframe", as in Q2.

Offline, the only errors were the failed network attempts the workers make before falling back: `ERR_INTERNET_DISCONNECTED`, `ERR_NAME_NOT_RESOLVED` and `ERR_FAILED`. Dialogs were accepted as in Q2.

## What it means for the design

- **Setup (b) delivers the plan's offline promise in Chromium:**
  - The app frame needs its own service worker, registered by a script the store injects into the app document.
  - That worker must precache the document and every vendored file at install, or a library is missing offline until the second visit. The store knows the files at upload, so it can generate the list there.
  - The wrapper's worker caches the wrapper, manifest and icons.
- **Network first must not wait for the network indefinitely.** A host that is unreachable but not refusing, such as an asleep laptop or a phone outside the tailnet, delays each request until the browser gives up. A short network timeout, as tried here, still costs 3 seconds per stage.
- **Decided 9 Dec 2026, after this run: cache first, then refresh.** Vendored files and icons are cache first: they are immutable, since the path carries the version and SRI pins the bytes. Documents (the wrapper page and the app document) open from the cache straight away and refresh in the background (stale-while-revalidate), so a change shows on the next open. That gives an instant start whatever the host does, and fits "Friendly offline screens": the wrapper can tell the host is asleep without making the user wait. **This strategy itself was not tested in Q3**; only plain network first and the 3-second timeout were. The harness still uses those.
- **start_url and id:** the store's manifest should set `start_url: "/"` and `id: "/"`, with the sandbox tokens and CSP fixed by the server, not by a query. In the spike they came from a query, and losing it on install would have silently broken 12 apps. If the product ever does put a query in `start_url`, the wrapper's precache list must name that exact URL, query included, since the workers look up the cache by exact URL.
- **Rules for the product's service workers**, from what the spike's needed:
  - precache at install every file the page needs, as the server generates the list at upload: for the frame, the app document, the injected registration script and every vendored file; for the wrapper, the wrapper page, manifest, script, style and icons;
  - look up the cache by exact URL, and keep precached URLs identical to the URLs pages request;
  - cache only complete good answers: a 200-range response other than 206 (implemented in the harness, not exercised: no run produced a 206);
  - when the network answers with an error (a 502 from a proxy, say), serve the cached copy if there is one (implemented, not exercised: no run produced an error answer for a cached URL). The consequence: *any* non-ok answer, including a 404 or 410 for an app that has been deleted, keeps serving the cached copy indefinitely. The product needs a way to retire a deleted app's cache, for example treating 410 as "delete this origin's caches and unregister the worker". Under the decided stale-while-revalidate for documents this matters more: a document is served from the cache whatever the host answers, so without such a signal a deleted app would keep opening from the cache for good. Even with it, the 410 arrives only with the background refresh, so the open that receives it still shows the cached app; the app is gone from the next open onward;
  - do not wait on the network for a document before showing the cached copy (the decision above).
- **(a) cannot open offline** in Chromium, as the plan predicted; one more reason it was dropped.

## Known gaps

- **Chromium only, headless.** No iPhone Safari, which the pass bar requires, and no WebKit. On the iPhone, still to do by hand:
  - Add to Home Screen with the right name and icon (`apple-touch-icon`; iOS ignores manifest icons in some versions);
  - full-screen opening;
  - the home-screen app's separate storage and service worker (the plan's order: add, open once online, then offline);
  - whether Safari lets a frame on a second same-site origin register a service worker at all;
  - Safari's storage eviction for script-writable storage, which spares home-screen apps.
- **Install as a person sees it was not shown:**
  - no install prompt or `beforeinstallprompt` (not listened for) and no install menu entry;
  - no app window, OS icon or splash screen;
  - installed through CDP with the display mode set to standalone by hand, because CDP's install defaults to a tab.

  Installability errors being empty is Chromium's own verdict that the prompt would be offered. A desktop Chrome check by hand would close this.
- **"Offline" is simulated two ways, neither on a real device or network:**
  - Chromium's emulation, which misses its own service worker update checks;
  - a stopped server, which fails fast.

  The hang run uses one listener that accepts and never answers TLS. A sleeping laptop on Tailscale probably drops packets instead, so the connection itself would hang. Timings will differ, but on this evidence probably not for the better.
- **The service workers are throwaway:**
  - no versioned cache names or clean-up of old caches;
  - no update flow and no friendly offline page;
  - a cache entry per query string (a spike artefact: the store has no query);
  - no behaviour checked for a vendored file that fails SRI offline.
- **Only the app's first visit was tested** for precache, not an app update (new document or library version) while installed.
- **`short_name`:** the placeholder 12-character cut ends 10 of 15 titles mid-word. The store needs a rule, or asks the user, or uses the assistant's chosen name.
- **Icons are placeholders** (solid squares), so "installs with its own icon" is shown only in the sense that each app has its own icon files. No maskable icon, which Android and newer Chrome prefer.
- **The sample:** 15 apps from our own five prompts with one library. Apps with fonts, many vendored files or large assets were not tested for precache size or quota.
- **Smoke checks** are Q2's, written by us; offline they cover each app's main action and persistence, not every feature.
- **The (a) control** covers two apps only, by design.
