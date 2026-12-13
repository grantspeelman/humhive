# Storage on iPhone: data in the app frame

Spike result · 12 Dec 2026 · a finding from the iPhone half of the [packaging spike](../packaging.md), run by hand with the [iPhone guide](../iphone.md). It is part of the iPhone results, with [Q2](q2-iphone.md), [Q3](q3-iphone.md), [Q4](q4-iphone.md) and the [backup save](backup-iphone.md)

## Answer

**In iPhone Safari, setup (b) does not keep the app's data.** Observed with budget-tracker-grok: data the app saves in its frame is lost when Safari or the home-screen app is closed (swiped away), online as well as offline. The same app opened directly, at top level on the frame's origin, keeps its data. This is expected to apply to every app, since all the sample apps that keep data use `localStorage` in the frame.

- Q2's "data after reload" check passed on the iPhone, probably because the page stayed alive; a reload within one page does not test persistence.
- **Interpretation, not proven:** Safari gives the cross-origin app frame inside the wrapper storage that is partitioned under the wrapper and kept in memory only (session-only), not the frame origin's own persistent storage. That may fit WebKit's handling of storage in third-party frames (not checked against WebKit's documentation), even though the wrapper and the frame share one site (`spike.test`).
- **Consequence:** as it stands, setup (b) does not keep users' data on iPhone. Q2 on the iPhone passes only within one Safari session ([Q2 on the iPhone](q2-iphone.md)), and Q3 fails for lack of data ([Q3 on the iPhone](q3-iphone.md)). It probably affects the setup decision recorded on 9 Dec 2026 ([Q2 results](q2-chromium.md#what-it-means-for-the-setup-choice)).

## What was tested

All observed on 12 Dec 2026, by hand, on an iPhone.

| Item | Value |
| --- | --- |
| Phone | iPhone 14, iOS 27.2.1. Safari's user agent says "iPhone OS 18_7 … Version/27.2": the OS token in the user agent is frozen and does not give the real iOS version |
| Browser | Safari, normal tabs, and a home-screen app |
| Path | Tailscale: a split DNS nameserver for `spike.test` and `attacker.test`, pointing at the computer's tailnet address |
| Server | The spike server in a Docker sandbox (`sbx`) on the Linux computer, its ports forwarded from the computer's tailnet address ([guide appendix](../iphone.md#appendix-the-server-in-a-docker-sandbox)). HTTPS on port 9443, not 8443, because `tailscaled` already listened on 8443 on the computer (Tailscale Serve) |
| Repository commit | `70ee13e` |
| Configuration | Setup (b), `allow-forms allow-modals`, hash-based `script-src`. Wrapper `https://<app>.spike.test:9443/?setup=b&tokens=forms,modals&csp=hash`, app frame on `<app>-app.spike.test` |

**Smoke check:** passed on the second try. On the first, the CA was not yet fully trusted. Safari said it could not find the server, while the server logged `tls: unknown certificate`. The message is misleading; the [guide](../iphone.md#6-smoke-check) now mentions it.

## Results

### Q2 in a Safari tab, the five required apps

The full write-up is [Q2 on the iPhone](q2-iphone.md).

| App | Renders | Main action | Data after reload | Dialogs |
| --- | --- | --- | --- | --- |
| todo-list-claude | yes | yes | yes | none expected (deletes without asking) |
| budget-tracker-grok | yes; pie chart drawn | yes | yes | none expected (deletes without asking) |
| habit-tracker-chatgpt | yes | yes | yes | confirm appeared |
| quiz-claude | yes | yes | – | – |
| recipe-book-claude | yes | yes | yes | confirm appeared; print worked as expected |

- budget-tracker-grok's Chart.js was served from the app origin's `__vendor` path.
- The server logged no CSP reports.
- `confirm()` appeared in the two apps that call it, so `allow-modals` works in Safari.
- "After reload" here means within one live page. See the finding below.

### Q3, budget-tracker-grok only

The full write-up is [Q3 on the iPhone](q3-iphone.md).

- **Add to Home Screen:** iOS proposed the name "Monthly Budg" (the 12-character `short_name`). The icon was a plain blue square (the placeholder).
- **Opens** full screen.
- **Service workers:** both were fetched, `/sw.js` on the wrapper and `/app-sw.js` on the frame.
- **Airplane Mode, Wi-Fi off:** the home-screen app opened from the cache. The UI rendered, and iOS showed its "Turn Off Aeroplane Mode or Use Wi-Fi to Access Data" alert. No data was there.

### The finding: data is lost when Safari or the app is closed

All with budget-tracker-grok.

| Where the app runs | Data after Safari or the app is closed (swiped away) |
| --- | --- |
| The frame's origin opened directly at top level (`https://budget-tracker-grok-app.spike.test:9443/`) | kept |
| Inside the wrapper, Safari tab | lost (even Q2's "Groceries" entry was gone) |
| Inside the wrapper, home-screen app | lost on every relaunch, with Wi-Fi on |
| Inside the wrapper, after a direct top-level visit to the frame's origin | still lost |
| Data entered directly at top level, then the wrapper opened | not visible inside the wrapper |

So the Q3 offline result above ("no data") is not about offline: the home-screen app loses its data online too.

**Interpretation, not proven.** The frame inside the wrapper does not use the frame origin's own storage. Its storage is partitioned under the wrapper (top-level data is not visible in the frame) and kept in memory only (it does not survive closing Safari or the app). A top-level visit to the frame's origin does not change this. This may fit WebKit's handling of storage in third-party frames (not checked against WebKit's documentation), although both names are under `spike.test`.

**Logs.** The source addresses in the server's logs are the sandbox's forwarding address (`172.17.0.x`), not the phone's tailnet address.

## Options to evaluate

None of these was tested.

- **Storage Access API:** the frame calls `document.requestStorageAccess()`, with the sandbox token `allow-storage-access-by-user-activation`. To check: whether it gives the frame its own persistent storage, what the user sees, and whether a home-screen app keeps the grant.
- **The wrapper holds the data** for the frame, for example over `postMessage`. The wrapper is the top-level page, so its storage should persist. This changes how apps store data, and the wrapper becomes part of every app's storage.
- **Different naming** of wrapper and frame. In particular, whether real `<host>.<tailnet>.ts.net` names behave differently; that is the step 6 spike.
- **Which storage APIs are affected.** These apps used only `localStorage`. IndexedDB, the Cache API and cookies were not checked.

## Known gaps

- **One app.** The persistence table is for budget-tracker-grok only. The other Q3 apps were skipped, since they cannot pass while the frame's data is lost ([Q3 on the iPhone](q3-iphone.md)). The [backup save](backup-iphone.md) did not check its restored notes after closing the home-screen app.
- **The cause is inferred**, from what the phone showed. Web Inspector was not used, and Safari's storage was not inspected directly.
- **Chromium was not checked for this.** Its Q2 run reloaded within one browser session, the same blind spot as the iPhone's reload check. Q3's host-gone step did close Chromium and start it again on the same profile, and the marker the script had written into the frame's `localStorage` online was still there ([Q3 results](q3-chromium.md#what-was-tested)). That suggests Chromium keeps the frame's storage, but it was not looked at further here.
- **The methods should change.** Q2 should add a close-and-reopen check: close Safari completely, reopen the app, and check the data is still there. Q3 already closes and reopens the home-screen app (guide steps 9.3 and 9.4), which is how this was found, but only before going offline; it should also check the data after a close-and-reopen while still online.
