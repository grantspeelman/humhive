# Q2 on the iPhone: do the apps still work?

Spike result · 13 Dec 2026 · covers question 2 of the [packaging spike](../packaging.md) in iPhone Safari, by hand, with the [iPhone guide](../iphone.md); the Chromium half is in [Q2 in Chromium](q2-chromium.md)

## Answer

**Partly. On the iPhone, Q2 passes for rendering, actions, dialogs and the CSP, and fails for keeping data.** In setup (b) with `allow-forms allow-modals` and the hash-based `script-src`, all five required apps rendered in the sandboxed frame, did their main action and showed their data after a reload. No CSP report and no outside request. But the data lasts only as long as Safari keeps the page: when Safari is closed and reopened, the data the app saved in its frame is gone ([storage finding](storage-iphone.md)). So on the iPhone, Q2 passes only within one Safari session.

- **Rendering and main action:** 5 of 5 required apps. The 10 optional apps were not done.
- **Data after a reload:** yes for the 4 apps that keep data, but a reload within one live page does not test persistence. Closing Safari loses it (checked with budget-tracker-grok; see the [storage finding](storage-iphone.md)).
- **Vendoring:** budget-tracker-grok drew its pie chart with Chart.js served from the app origin's `/__vendor/` path, as in Chromium.
- **Hash-based `script-src`:** works in Safari for these five apps, with no CSP report.
- **Tokens:** `allow-modals` works in Safari. `confirm()` appeared in the two required apps that call it (habit-tracker-chatgpt and recipe-book-claude), and recipe-book-claude's Print opened the print sheet. `allow-forms` works: every app with a form added items.

**Compared with Chromium:** Chromium passed 15 of 15 and kept data across a reload ([Q2 in Chromium](q2-chromium.md#results)). Its reload was also within one browser session, but its Q3 host-gone step restarted Chromium on the same profile and the frame's `localStorage` marker was still there ([Q3 in Chromium](q3-chromium.md#what-was-tested)). Safari is the one that loses it. Safari also showed what headless Chromium could not: the `confirm` dialog and the print sheet, as a person sees them.

## What was tested

Set-up, as asked for by the guide's [results template](../iphone.md#results-template). The same set-up holds for [Q3](q3-iphone.md), [Q4](q4-iphone.md) and the [backup save](backup-iphone.md).

| Item | Value |
| --- | --- |
| Path | Tailscale |
| iPhone model, iOS version | iPhone 14, iOS 27.2.1. Safari's user agent says "iPhone OS 18_7 … Version/27.2": the OS token in the user agent is frozen and does not give the real iOS version |
| Tailscale app; exit node; network | Tailscale 1.106.5; no exit node; phone on Wi-Fi. Split DNS nameserver `<IP>` for `spike.test` and `attacker.test` |
| Computer | Linux. The spike server ran in a Docker sandbox (`sbx`), its ports forwarded from the computer's tailnet address `<IP>` ([guide appendix](../iphone.md#appendix-the-server-in-a-docker-sandbox)). HTTPS on port 9443, not 8443, because `tailscaled` already listened on 8443 |
| Repository commit | `70ee13e` |
| Date and time | 12 Dec 2026, about 17:27 to 18:42 UTC (UK time) for the set-up, Q2 and Q3 |
| Advanced Tracking and Fingerprinting Protection | "Private Browsing" (so not active in the normal tabs used) |
| Web Inspector | Not used |

| Step | Result | Notes |
| --- | --- | --- |
| CA download | `.crt` | Downloaded once (17:37 UTC); no `.mobileconfig` |
| Profile installed | yes | |
| Full trust turned on | yes | |
| Split DNS nameservers added | yes | `spike.test` and `attacker.test` |
| Smoke check `https://spike.test:9443/` | passed, on the second try | The first time Safari said it could not find the server, while the server logged `tls: unknown certificate`: trust was not yet complete |

- **Configuration:** setup (b), `sandbox="allow-scripts allow-same-origin allow-forms allow-modals"`, the app CSP with hash-based `script-src`. Wrapper `https://<app>.spike.test:9443/?setup=b&tokens=forms,modals&csp=hash`, frame on `<app>-app.spike.test`. The apps are the fixtures in `testdata/sample-apps/`, packaged at serve time as in Chromium.
- **Method:** the guide's [section 8](../iphone.md#8-q2-the-sample-apps-work): in a Safari tab, open each app from the index, do its main action, reload, and note what is broken and which dialogs appear.
- **Evidence:** the tester's notes, and the server's report ([report](iphone-evidence/report-2026-12-13.md), "Apps" table): requests, service worker fetches, vendored files and CSP reports per app.
- **The logs' source address** is the sandbox's forwarding address (`172.17.0.x`), not the phone's.

## How to rerun

By hand, with the [iPhone guide](../iphone.md), steps 1 to 8. Then, on the computer, `node scripts/iphone-report.js results/iphone > results/iphone/report.md` in `spikes/packaging`. The report of this run is kept in [`iphone-evidence/`](iphone-evidence/report-2026-12-13.md); the logs are not committed. Add a close-and-reopen check to step 8 (see [Known gaps](#known-gaps)).

## Results

| App | Renders | Main action | Data after reload | Data after closing Safari | Dialogs | CSP reports | Outside requests |
| --- | --- | --- | --- | --- | --- | --- | --- |
| todo-list-claude | yes | yes | yes | not checked; expected lost | none expected (deletes without asking) | none | none |
| budget-tracker-grok | yes; pie chart drawn | yes | yes | **lost** ([storage finding](storage-iphone.md)) | none expected (deletes without asking) | none | none |
| habit-tracker-chatgpt | yes | yes | yes | not checked; expected lost | `confirm` appeared | none | none |
| quiz-claude | yes | yes | – | – | – | none | none |
| recipe-book-claude | yes | yes | yes | not checked; expected lost | `confirm` appeared; Print opened the print sheet | none | none |

The 10 optional apps (the other todo lists, budget trackers, habit trackers, quizzes and recipe books) were not done.

"Expected lost": all four apps keep their data in `localStorage` in the frame, like budget-tracker-grok.

- **Vendored Chart.js:** the server served budget-tracker-grok's vendored files 26 times, from the frame's origin (`/__vendor/`), across Q2, Q3 and the storage checks (12 Dec, 18:14 to 18:42 UTC).
- **Service workers:** every app fetched both `/sw.js` (the wrapper's, whose registration the wrapper logged) and `/app-sw.js` (the frame's). The frame's registration is not logged, but the fetch of `/app-sw.js` shows the frame on the second, same-site origin called `register()`. Whether its worker installed and controls the frame is in [Q3](q3-iphone.md) (suggested by the offline open, not confirmed).
- **CSP reports:** none from any app. The app CSP has `report-uri /csp-report`, so a violation in a frame would have been reported to the server.
- **Outside requests:** none seen. On the Tailscale path only test names reach the spike's resolver, which saw 0 names outside the test domains, so it cannot show outside lookups (see the [guide](../iphone.md#what-the-resolver-sees-on-the-tailscale-path)). "None" therefore rests on the absence of CSP reports, and on nothing looking broken, not on DNS.
- **Console errors** were not read (no Web Inspector).

## Compared with Chromium

| | Chromium ([Q2](q2-chromium.md)) | iPhone Safari |
| --- | --- | --- |
| Apps | 15 of 15, scripted | 5 required, by hand |
| Renders, main action | 15 of 15 | 5 of 5 |
| Data after reload | 15 of 15 | 4 of 4 that keep data |
| Data after the browser is closed | kept (marker survived Chromium's restart in [Q3](q3-chromium.md#what-was-tested)) | **lost** ([storage finding](storage-iphone.md)) |
| Hash-based `script-src` | 15 of 15, no report | 5 of 5, no report |
| `confirm` with `allow-modals` | accepted by the script | shown to the user |
| `print()` | call goes through, no dialog (headless) | print sheet opened |
| Vendored Chart.js | pie drawn | pie drawn |
| Outside requests | none (Playwright, resolver, CSP) | none (CSP reports only) |

## What it means for the setup choice

- **Setup (b) as built does not keep data on iPhone.** Everything else Q2 checks works in Safari as in Chromium. The data loss is the [storage finding](storage-iphone.md): the frame's storage inside the wrapper appears to be partitioned under the wrapper and kept in memory only. It probably affects the setup decision of 9 Dec 2026 ([Q2 in Chromium](q2-chromium.md#what-it-means-for-the-setup-choice)). The options to evaluate (the Storage Access API, the wrapper holding the data, different naming) are listed in the [storage finding](storage-iphone.md#options-to-evaluate). None was tested.
- **Setup (a) would not help:** in (a) the frame has an opaque origin and no storage at all ([Q2 in Chromium](q2-chromium.md#results)). It was not tried on the iPhone.
- **`allow-forms` and `allow-modals`** behave in Safari as the decisions assumed: needed and working. [Q4 on the iPhone](q4-iphone.md) checks that they open no new way out.
- **Hash-based `script-src`** costs nothing in Safari for these apps.

## Known gaps

- **Five apps, by hand.** The 10 optional apps were not done. The smoke checks were the guide's, done by a person; Q2's storage-isolation check (cookies and `localStorage` across apps) was not repeated.
- **Persistence was checked by reload only.** Closing Safari was checked for budget-tracker-grok alone (in the [storage finding](storage-iphone.md)). The guide's Q2 step should add: close Safari completely, reopen the app, check the data.
- **No Web Inspector:** console errors that are not CSP violations, and Safari's own messages, were not seen.
- **Outside requests rest on CSP reports.** On the Tailscale path the resolver sees only test names; a load from a real outside host that the CSP allowed would not show. None of these apps has one after vendoring.
- **Safari's 7-day deletion** of script-writable storage for sites not visited was not tested, and is moot until the data survives closing Safari.
- **Not tested here:** storage other than `localStorage`, `beforeunload`, and the ChatGPT apps that write storage on first load.
