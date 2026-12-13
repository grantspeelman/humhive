# Q3 on the iPhone: Add to Home Screen and offline

Spike result · 13 Dec 2026 · covers question 3 of the [packaging spike](../packaging.md) in iPhone Safari, by hand, with the [iPhone guide](../iphone.md); the Chromium half is in [Q3 in Chromium](q3-chromium.md)

## Answer

**No, not as it stands: the app installs and opens offline, but without its data.** Only budget-tracker-grok was done. The plan's Q3 bar is that the app installs with its own name and icon, opens full screen and opens offline after one online visit. On the iPhone:

- **Installs:** Add to Home Screen proposed "Monthly Budg" (the 12-character `short_name`) with a plain blue square (the placeholder icon).
- **Opens full screen**, with no Safari address bar.
- **Service workers:** the wrapper registered `/sw.js` (its `sw-registered` log entries). `/app-sw.js` on the frame's origin was fetched, so the frame called `register()`; that the app opened offline suggests the frame's worker installed (not confirmed).
- **Offline (Airplane Mode, Wi-Fi off):** the home-screen app opened from the cache and its UI rendered. iOS showed its "Turn Off Aeroplane Mode or Use Wi-Fi to Access Data" alert. **No data was there.**
- **Why no data:** not because of being offline. The home-screen app loses the data saved in its frame on every relaunch, online too ([storage finding](storage-iphone.md)). So the offline step could not show data whatever the service workers did.

So the offline shell works on iPhone: the frame on a second, same-site origin fetched its own service worker, and the app opened from the cache with the network gone. Keeping the data does not, which fails the bar in practice: an app that opens offline without its data is of little use.

**Compared with Chromium:** Chromium passed 15 of 15, including opening offline with the online visit's data, both under its offline mode and with the server stopped and Chromium restarted ([Q3 in Chromium](q3-chromium.md#results)). The parts Chromium could not show as a person sees them (the install name and icon, the full-screen window) are confirmed here for one app.

## What was tested

- **Set-up:** as in [Q2 on the iPhone](q2-iphone.md#what-was-tested): iPhone 14, iOS 27.2.1, Tailscale path, the server in a Docker sandbox, HTTPS on port 9443, commit `70ee13e`, no Web Inspector. 12 Dec 2026, about 18:26 to 18:42 UTC (the home-screen icon was fetched at 18:26:19 and 18:26:27).
- **Configuration:** setup (b), `allow-forms allow-modals`, hash-based `script-src`, as in Q2. The manifest's `start_url` carries the same query.
- **Method:** the guide's [section 9](../iphone.md#9-q3-add-to-home-screen-and-offline), for budget-tracker-grok: Add to Home Screen, open online and do the main action, wait for the workers, close the app, then open it in Airplane Mode with Wi-Fi off.
- **Evidence:** the tester's notes, the wrapper's `sw-registered` log entries and the fetches of `/sw.js` and `/app-sw.js` in the server's [report](iphone-evidence/report-2026-12-13.md) ("Apps" table), and the [storage finding](storage-iphone.md), which came out of this step.

## How to rerun

By hand, with the [iPhone guide](../iphone.md), section 9, then the report script as in [Q2](q2-iphone.md#how-to-rerun). Until the storage finding is resolved, also check the data after a close and reopen while still online.

## Results

The guide's template, filled in:

| App | Name proposed | Icon | Opens full screen | Confirm dialog in the home-screen app | Airplane: opens | Airplane: "Online 1" there | Airplane: "Offline 1" kept after reopen | Server stopped: opens | Server stopped: data there |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| budget-tracker-grok | "Monthly Budg" | plain blue square | yes | – (the app does not call `confirm`) | yes, from the cache | **no**: data is lost on every relaunch, online too | – (not meaningful while data is lost on every relaunch) | not done | not done |
| todo-list-claude | not done | | | | | | | | |
| recipe-book-claude | not done | | | | | | | | |

Optional sleeping host: not done.

- **Pie chart offline:** not shown, since there was no data to chart.
- **`allow-modals` in a home-screen app** was not checked in Q3: budget-tracker-grok deletes without asking, and the two apps that confirm were skipped.
- **Service workers:** the server's report counts 17 fetches of `/sw.js` and 23 of `/app-sw.js` for budget-tracker-grok across Q2, Q3 and the storage checks (12 Dec, 18:14 to 18:42 UTC), and the wrapper logged `sw-registered` 17 times (these entries are for the wrapper's scope only). The frame's registration itself is not logged: `/app-sw.js` was fetched, so the frame called `register()`; that the app opened offline suggests it installed (not confirmed). Which worker controls the frame was not checked (that needs Web Inspector). The frame document most likely came from the frame's own worker when offline: the wrapper's worker cannot serve a cross-origin frame document, and the server sends `Cache-Control: no-cache`. Not confirmed.
- **Skipped:** the "server stopped" and sleeping-host steps, and todo-list-claude and recipe-book-claude. None of them can pass while the frame's data is lost on every relaunch.
- **The data loss** itself, and the checks that pin it down (top-level visit keeps data, the wrapper's frame does not, online or offline), are in the [storage finding](storage-iphone.md#the-finding-data-is-lost-when-safari-or-the-app-is-closed).

## Compared with Chromium

| | Chromium ([Q3](q3-chromium.md)) | iPhone Safari |
| --- | --- | --- |
| Apps | 15 of 15 | budget-tracker-grok only |
| Install | through CDP; no prompt or icon seen | Add to Home Screen, "Monthly Budg", placeholder icon |
| Opens full screen | `display-mode: standalone` | yes, seen |
| Frame registers its own worker | yes, controls the frame on the first visit | `/app-sw.js` fetched, so `register()` was called; install and control not confirmed, but the frame opened offline from the cache |
| Opens offline | yes, emulated and with the host gone | yes, Airplane Mode with Wi-Fi off |
| Data offline | the online visit's data and marker | **none**: lost on every relaunch |
| Host gone, sleeping host | host gone passed; hang took 90 s (9 s with a 3 s timeout) | not done |

## What it means for the design

- **The offline mechanism appears to carry over to Safari.** The injected script makes the frame call `register()` for its own service worker, and the home-screen app opened with no network, as in Chromium; that this worker served the frame is likely but not confirmed. Nothing here argues against the decided "cache first, then refresh", which is still untested on either browser.
- **Storage is the blocker.** Until the frame's data survives a relaunch, setup (b) fails Q3 on the iPhone. The options are in the [storage finding](storage-iphone.md#options-to-evaluate). Q3 needs repeating once one is chosen, with all three apps and the server-stopped and sleeping-host steps.
- **iOS's own offline alert** ("Turn Off Aeroplane Mode or Use Wi-Fi to Access Data") appears over the app. The store's "friendly offline screens" will sit behind it, at least in Airplane Mode.
- **`short_name`:** iOS used the 12-character cut, so "Monthly Budg" is what a user sees under the icon. The rule is still a placeholder ([Q3 in Chromium](q3-chromium.md#known-gaps)).

## Known gaps

- **One app of the three,** and no server-stopped or sleeping-host step. The time to open against a sleeping host on a tailnet is still unmeasured.
- **No Web Inspector:** which worker controls the frame, and what the caches hold, were not read.
- **`allow-modals` in a home-screen app:** not checked here. The [backup save](backup-iphone.md) shows the wrapper and frame working in home-screen apps, but no dialog was tried there.
- **The icon:** only the placeholder (an `apple-touch-icon` in the theme colour). Real icons are still open.
- **Storage:** the data loss is shown for budget-tracker-grok; it is expected for every app that keeps data in the frame ([storage finding](storage-iphone.md)).
