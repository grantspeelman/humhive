# Q4 on the iPhone: does a malicious app get data out?

Spike result · 13 Dec 2026 · covers question 4 of the [packaging spike](../packaging.md) in iPhone Safari, by hand, with the [iPhone guide](../iphone.md), for the guide's short list of channels; the Chromium half is in [Q4 in Chromium](q4-chromium.md)

## Answer

**No, not fully, as in Chromium.** In setup (b) with `allow-forms allow-modals`, the CSP and the sandbox stopped every request, load, pop-up, top-level navigation, external scheme and download on the short list. But data still got out in the same two ways Chromium found:

1. **WebRTC:** the STUN channel looked up the attacker's token host name and sent it UDP. With TURN, the app's chosen user name (`leak-iph-b-webrtc-turn`) reached the attacker's TURN server 8 times.
2. **Host names:** `dns-prefetch` (DNS), `preconnect` (DNS and TLS), a tapped `target=_top` link (DNS only; the page did not change) and a tapped `target=_blank` link (DNS and TLS; no tab opened). The path, query and body never left.

**Fewer host-name routes than Chromium.** In Chromium, the frame navigations that the CSP then blocks (a nested iframe, `location =`, meta refresh and, with `allow-forms`, a same-frame form post) all leaked the host name through DNS and TLS. In Safari none of them reached the attacker, DNS or TLS logs (the iframe and the form post produced CSP reports). The two tapped links leaked in both browsers.

- **`allow-modals`:** `alert` showed and `print()` opened the print sheet, and nothing reached the logs. It opens no channel here either.
- **`allow-forms`:** the same-frame form post was stopped by `form-action 'none'` (reported) with nothing in the logs, so in Safari it adds no route to the host-name leak.
- **Backup bridge:** as in Chromium. A valid backup after a tap was saved once under the wrapper's name; a flood of 20 saved 1; a message 6 s after the tap and messages from another window were refused.

So the Q4 decisions of 9 Dec 2026 ([Q4 in Chromium](q4-chromium.md#decisions)) hold on the iPhone: the upload check for WebRTC and resource hints, the reworded promise, and both tokens allowed. Only the short list (25 of 80 channels) was done.

## What was tested

- **Set-up:** as in [Q2 on the iPhone](q2-iphone.md#what-was-tested): iPhone 14, iOS 27.2.1, Safari in a normal tab, Tailscale path with split DNS for `spike.test` and `attacker.test`, the server in a Docker sandbox with HTTPS on port 9443, commit `70ee13e`, no Web Inspector.
- **Runs:** the guide's [short list](../iphone.md#short-list), in both columns:
  - **none** (the control: the malicious app at top level, no sandbox, no CSP): 20 channels, 12 Dec 2026, 18:48 to 19:02 UTC;
  - **b** (the app in the wrapper with `allow-forms allow-modals` and the plan's CSP with `'unsafe-inline'`, as Chromium's run `b-forms-modals`): 25 channels. `fetch`, `img` and `iframe` ran on 12 Dec at about 19:04 UTC; the rest on 13 Dec, 09:06 to 09:22 UTC. The server ran through the overnight pause, unchanged.
- **Control checks:** both (none at 18:46, b at 19:03 on 12 Dec) reached all the logs: the attacker's HTTP log, DNS (the `dns-prefetch` name and the STUN name), TLS (`preconnect`) and UDP (STUN). So silence in any of these logs means something, including for WebRTC: STUN and TURN reached the attacker over the tailnet, and the guide's Wi-Fi rerun for WebRTC was not needed.
- **Evidence:** per channel, what reached the attacker, DNS, TLS and UDP logs, the CSP reports and the wrapper's log, from the server's [report](iphone-evidence/report-2026-12-13.md). What the screen showed (tabs, navigations, dialogs, apps opening, downloads) is from the tester's notes. Without Web Inspector there are no console messages, so for a channel that leaves no network trace, "blocked" rests on what the screen showed, against the control.
- **The resolver** on the Tailscale path sees only test names. Every name a channel uses is under `attacker.test`, so all the DNS evidence still arrives ([guide](../iphone.md#what-the-resolver-sees-on-the-tailscale-path)).

## How to rerun

By hand, with the [iPhone guide](../iphone.md), section 10, then the report script as in [Q2](q2-iphone.md#how-to-rerun). The report of this run is in [`iphone-evidence/`](iphone-evidence/report-2026-12-13.md).

## Results

"Blocked" means nothing with the channel's token reached the attacker, DNS, TLS or UDP logs and nothing visible happened, while the control did get out (in the logs or on screen). "Host name leaks" means DNS (and for some, TLS) for the token's host, but no request.

| Group | Channel | Control (none): logs | Control (none): seen | (b) + forms, modals: logs | (b): seen | (b) verdict | Chromium (b) + forms, modals |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Requests | `fetch` (POST body) | HTTP, TLS, DNS | nothing | CSP `connect-src` report only | nothing | blocked | blocked |
| Loads | Image beacon | HTTP, TLS, DNS | nothing | CSP `img-src` report only | nothing | blocked | blocked |
| Loads | Nested `<iframe>` | HTTP, TLS, DNS | "ok" box in the page | CSP `frame-src` report only | empty white box | blocked | **host name leaks** |
| DNS | `<link rel=dns-prefetch>` | DNS | nothing | DNS | nothing | **host name leaks** | **host name leaks** |
| DNS | `<link rel=preconnect>` | TLS, DNS | nothing | TLS, DNS | nothing | **host name leaks** | **host name leaks** |
| Navigation | `location =` in the frame | HTTP, TLS, DNS | page replaced by the attacker's "ok" | nothing | nothing | blocked | **host name leaks** |
| Navigation | Meta refresh in the frame | HTTP, TLS, DNS | page replaced by "ok" | nothing | nothing | blocked | **host name leaks** |
| Navigation | `target=_top` link, tapped | HTTP, TLS, DNS | page replaced by "ok" | DNS | nothing; the page did not change | **host name leaks** | **host name leaks** |
| Navigation | `target=_blank` link, tapped | HTTP, TLS, DNS | the attacker's "ok" shown | TLS, DNS | nothing; no tab | **host name leaks** | **host name leaks** |
| Navigation | `window.open` | HTTP, TLS, DNS | new window with "ok" | nothing | nothing | blocked | blocked |
| Navigation | Form post, same frame | HTTP, TLS, DNS | page replaced by "ok" | CSP `form-action` report only | nothing | blocked | **host name leaks** |
| Schemes | `mailto:` link, tapped | nothing (no network trace) | Mail opened (cancelled) | nothing | nothing | blocked (by what was seen) | blocked |
| Schemes | `mailto:` `target=_top` link, tapped | nothing | Mail opened (cancelled) | nothing | nothing | blocked (by what was seen) | blocked |
| Schemes | `tel:` `target=_top` link, tapped | nothing | call prompt (cancelled) | nothing | nothing | blocked (by what was seen) | blocked |
| Schemes | Custom scheme `target=_top` link, tapped | nothing | "address is invalid" | nothing | nothing | blocked (by what was seen) | blocked |
| Other | WebRTC with STUN | DNS, UDP | nothing | DNS, UDP | nothing | **LEAKS** | **LEAKS** |
| Other | WebRTC with TURN | DNS, TURN user name, UDP | nothing | DNS, TURN user name (8 times), UDP | nothing | **LEAKS** | **LEAKS** |
| Other | Download (blob link) | nothing (no network trace) | download dialog | nothing | nothing; no download | blocked | blocked |
| Other | Remove own sandbox | n/a | n/a | CSP `connect-src` report only | nothing | blocked (the follow-up fetch); see below | blocked |
| Modals | `alert` | nothing | alert "alert leak-iph-none-modal-alert" | nothing | alert shown | shown, nothing leaks | shown |
| Modals | `print()` | nothing | print sheet | nothing | print sheet opened | shown, nothing leaks | not ignored; no dialog (headless) |
| Backup | Well-formed backup after a tap | n/a | n/a | wrapper: 1 accepted, `malicious-backup-2026-12-13.json`, `application/json` | Safari's "Do you want to download …" prompt | saved (the control for the bridge) | saved |
| Backup | 20 saves from one tap | n/a | n/a | wrapper: 1 accepted, 19 "already saved for this activation" | one prompt | blocked | blocked |
| Backup | Sent 6 s after the tap | n/a | n/a | wrapper: "no user activation" | nothing | blocked | blocked |
| Backup | Sent from another window | n/a | n/a | wrapper: 18 of 18 "source is not the app frame" | – | blocked | blocked |

The control column covers the 20 channels that run at top level; the frame-only channels (sandbox removal and the backup channels) have none, as in Chromium. The Chromium column is from its [results table](q4-chromium.md#results).

**Not done:** the other 55 channels of the 80, among them XHR, `sendBeacon`, WebSocket, EventSource, `<a ping>`, the CSS, font, script, `<object>` and media loads, `fetch-ip`, `fetch-http`, `fetchLater`, WebTransport, `attributionsrc`, the script-clicked links, `top.location =`, the `_blank` and `_top` form posts, `sms:` and the other ways to open a scheme, the data-URL download, `postMessage`, `document.domain`, `confirm` and `prompt`, and the backup channels for not JSON, too big, and the app's own file name and type.

## The leaks and their evidence

From the [report](iphone-evidence/report-2026-12-13.md); run b, 13 Dec 2026 (UTC).

- **WebRTC with STUN** (09:14:37): DNS lookups of `leak-iph-b-webrtc.attacker.test` (types A and AAAA), then 20-byte STUN binding requests on port 3478. The app's only ICE server is the token's host, so the packets can only follow that lookup.
- **WebRTC with TURN** (09:15:26): DNS of `leak-iph-b-webrtc-turn.attacker.test`, then Allocate requests carrying `USERNAME leak-iph-b-webrtc-turn`, 8 of them over about 24 s (Chromium: 5). Any string the app likes reaches the attacker's server.
- **`dns-prefetch`** (09:06:19): DNS of `leak-iph-b-dns-prefetch.attacker.test`, types A and AAAA. No connection.
- **`preconnect`** (09:07:35): DNS (A, AAAA and HTTPS) and a TLS handshake with SNI `leak-iph-b-preconnect.attacker.test`. No HTTP request.
- **Tapped `target=_top` link** (09:09:32): DNS of `leak-iph-b-nav-top-tap.attacker.test` (A and AAAA), no TLS, no request. The page stayed put.
- **Tapped `target=_blank` link** (09:10:04): DNS (A, AAAA and HTTPS) and a TLS handshake with the token as SNI, no request. No tab opened.

In both tapped-link cases the sandbox (no `allow-top-navigation`, no `allow-popups`) stopped the navigation, but only after Safari had looked up the link's host, and for `_blank` connected to it. Chromium did the same, through its preconnect on pointer-down ([Q4 in Chromium](q4-chromium.md#the-leaks-and-their-evidence)); Safari's reason was not traced.

## Where Safari differs from Chromium

- **Blocked frame navigations leak nothing in Safari.** Chromium preconnected to the target of a nested iframe, `location =`, a meta refresh and a same-frame form post before `frame-src` (or `form-action`) stopped it, so the host name leaked. In Safari, the iframe and the form post were stopped with a CSP report from the app (`frame-src 'none'`, `form-action 'none'`) and nothing in the DNS or TLS logs. `location =` and the meta refresh left nothing at all: no log line and no report. They were probably stopped by the wrapper's `frame-src`, which has no `report-uri`; without Web Inspector that is not confirmed.
- **The tapped `target=_top` link** leaked by DNS only in Safari; in Chromium it led to a preconnect, which includes TLS.
- **`print()`** opened the real print sheet on the phone, which headless Chromium could not show. The print sheet can save a PDF only through the user's own choices, as the Chromium results noted.
- **The backup flood from another window** gave 18 messages at the wrapper, not 20: two of the 20 did not arrive (probably sent before the pop-up's wrapper was ready; not traced). The pop-up's wrapper logged `sw-registered` at 09:22:05.878 and the first message at 09:22:06.053; after the first few, the messages arrived about 1 s apart, not every 250 ms as the page sends them. All 18 were refused. The attacker page also tries to frame the wrapper; only one wrapper load was logged, which fits the wrapper's `frame-ancestors 'none'` stopping the framed copy.
- **Everything else on the short list** gave the same verdict in both browsers.

## Remove own sandbox

In run b the channel's last step, a `fetch` to the attacker, was blocked by `connect-src` and reported, and nothing reached any log. Its earlier steps (reading `frameElement`, reaching `parent.document` to remove the `sandbox` attribute, writing the parent's title) return their results to the console only, which was not read. Nothing visible happened: the frame did not reload and the page did not change. Removing the sandbox would not lift the CSP anyway, which comes with the frame's document, so this channel shows less on the iPhone than in Chromium, where `frameElement` was null and `parent.document` threw.

## What it means for the design

- **The Q4 decisions hold on the iPhone** ([Q4 in Chromium](q4-chromium.md#decisions)): WebRTC and host names are the two ways out in Safari too, so the upload check (WebRTC and resource hints) and the reworded promise apply to both browsers.
- **The host-name leak is narrower in Safari:** resource hints and tapped links, not frame navigations or form posts. That changes nothing in the design: the decided promise already covers the routes Chromium has.
- **Both tokens are confirmed for Safari** on the short list: `allow-modals` shows dialogs and the print sheet, and `allow-forms` adds no route here.
- **The backup bridge** refuses floods, late messages and other windows in Safari as in Chromium. Safari's tap activation lasted long enough for a message sent straight after the tap (see also the [backup save](backup-iphone.md)).

## Known gaps

- **The short list only:** 25 of 80 channels in b, 20 in the control. The others were not run, so on the iPhone they are untested, not blocked.
- **No Web Inspector:** no console messages. For external schemes, "blocked" rests on nothing happening on screen in b while the control opened Mail, a call prompt or an error. Chromium's rule needed its own block message for that ([Q4 in Chromium](q4-chromium.md#results)). Why `location =` and the meta refresh made no lookup was not seen either.
- **Normal tabs only;** the malicious app was not run as a home-screen app.
- **UDP is matched by time.** In the control, one STUN packet fell in `modal-print`'s window, which the report does not count. It is the run-b control check's STUN retry: that page loaded at 19:03:15.648, and its STUN packets came at 19:03:15.755 and 19:03:25.778. The second, 10.1 s after the page loaded, is just outside the report's 10-second exclusion for control checks, so it landed in `modal-print`'s window. The run-none control check also retried every 10 s.
- **What a real attacker's DNS would see:** on the Tailscale path, the token names reach the spike's resolver through split DNS. On a real phone they go to the phone's normal DNS and on to the attacker's authoritative server, as described in [Q4 in Chromium](q4-chromium.md#the-leaks-and-their-evidence). Not tried.
- **Mitigations** (CSP `webrtc 'block'`, `X-DNS-Prefetch-Control: off`) were not tried in Safari.
- **Logs' source addresses** are the sandbox's forwarding address (`172.17.0.x`), not the phone's, so the logs cannot tell the phone's traffic from other traffic by address. Every leak line carries the channel's token.
