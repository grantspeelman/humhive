# Packaging spike: running the iPhone Safari half

How-to · 9 Dec 2026 · the iPhone part of the [packaging spike](packaging.md): Q2, Q3, Q4 and the backup save, repeated by hand in iPhone Safari. The Chromium results it repeats are in [results/](results/): [Q2](results/q2-chromium.md), [Q3](results/q3-chromium.md), [Q4](results/q4-chromium.md) and the [backup save](results/backup-chromium.md).

**Results, 13 Dec 2026:** this guide was run on an iPhone 14 with iOS 27.2.1, over Tailscale. The results are in [Q2](results/q2-iphone.md), [Q3](results/q3-iphone.md), [Q4](results/q4-iphone.md), the [backup save](results/backup-iphone.md) and the [storage finding](results/storage-iphone.md): data budget-tracker-grok saved in its frame was lost when Safari or the home-screen app was closed (swiped away), which is expected for every sample app that keeps data. Until that is resolved, check persistence by closing and reopening, not only by reloading.

The spike server runs on your computer. The iPhone trusts the spike's throwaway CA and sends its lookups of the test names to the server's DNS resolver. You do each test on the phone and note what you see. The server logs everything that reaches it. At the end you run a report script, fill in the [results template](#results-template) and paste both back, so the results can be written up as `docs/spikes/results/*-iphone.md`.

**Two ways to connect the phone:**

- **Tailscale (recommended).** The computer and the iPhone are on your tailnet. The server listens on the computer's tailnet address. A split DNS nameserver in the Tailscale admin console sends only `spike.test` and `attacker.test` lookups to it. The phone keeps its normal internet and DNS, and need not be on the same Wi-Fi. This is also closer to production, where Snugcubby apps are served on the tailnet. This guide describes this way.
- **Shared Wi-Fi with manual DNS** (the fallback, in [Appendix: the Wi-Fi method](#appendix-the-wi-fi-method)). The phone's Wi-Fi DNS points at the computer, so the phone has no other internet while you test.

**How close to production this is.** On the Tailscale path, the phone reaches the apps over the tailnet, on a 100.x address, as it would a Snugcubby host. It is still not the real thing:

- the names are `.test` names from our resolver, not `<host>.<tailnet>.ts.net` names from MagicDNS;
- the certificates come from the spike's own CA, not from Tailscale's certificates.

Whether each app can get its own name with HTTPS on a real tailnet is for the step 6 spike.

Allow 2 to 3 hours. Q4 is the longest part (about 150 page loads). It has a [short list](#short-list) if time runs out.

## Contents

1. [What you need](#1-what-you-need)
2. [Build and start the server](#2-build-and-start-the-server)
3. [Prepare the iPhone](#3-prepare-the-iphone)
4. [Install and trust the CA](#4-install-and-trust-the-ca)
5. [Split DNS in Tailscale](#5-split-dns-in-tailscale)
6. [Smoke check](#6-smoke-check)
7. [Optional: Safari Web Inspector](#7-optional-safari-web-inspector)
8. [Q2: the sample apps work](#8-q2-the-sample-apps-work)
9. [Q3: Add to Home Screen and offline](#9-q3-add-to-home-screen-and-offline)
10. [Q4: the malicious app](#10-q4-the-malicious-app)
11. [The backup save](#11-the-backup-save)
12. [Collect the results](#12-collect-the-results)
13. [Undo everything](#13-undo-everything)
14. [Appendix: the Wi-Fi method](#appendix-the-wi-fi-method)
15. [Appendix: the server in a Docker sandbox](#appendix-the-server-in-a-docker-sandbox)

## 1. What you need

- **An iPhone with the Tailscale app**, signed in to your tailnet. Note its model and iOS version (Settings › General › About) and its tailnet address (in the Tailscale app, or the admin console's Machines page).
- **A computer on the same tailnet**, running Linux or macOS (see the table below). On Linux, `tailscaled` must use its normal kernel networking: the `tailscale0` interface must hold the 100.x address. In userspace-networking mode, as in some containers, there is no address to listen on.
- **Admin access to the tailnet**, to add the split DNS nameserver and, if your policy is not allow-all, an access rule.
- **On the computer:** a checkout of this repository, Go 1.27 or later, Node 18 or later, and `curl` and `tar` (both come with macOS and most Linux systems). Playwright and Chromium are not needed.
- **Optional:** a Mac with Safari and a USB cable, for [Web Inspector](#7-optional-safari-web-inspector).

| Computer | Runs the server? | What to know |
| --- | --- | --- |
| Linux | Yes. Tested in a container, but not with a phone or a real tailnet. | Port 53 needs root or `cap_net_bind_service` (step 2), on the tailnet address too. Open the ports on `tailscale0` if a firewall is on. |
| macOS | Should work; not tried. | No root needed: since 10.14, macOS lets any user listen on port 53. If the firewall is on, allow incoming connections for `spikeserver` when asked. Untested: macOS 15 and later ask for Local Network permission per app. If the phone cannot reach the server, check System Settings › Privacy & Security › Local Network for your terminal app. |
| Windows | Not tried. | Go builds it. You would need to allow it through Windows Defender Firewall. Use Linux or macOS if you can. |
| WSL2, a VM, Docker | Not by default. | Behind NAT the phone cannot reach the server. In a Docker sandbox (`sbx`) on a Linux host it works with the host forwarding the ports: see [Appendix: the server in a Docker sandbox](#appendix-the-server-in-a-docker-sandbox). WSL2's mirrored networking mode (`networkingMode=mirrored` in `.wslconfig`) shares Windows's addresses and might work; untested. |

The Chromium scripts (`scripts/q2.js` and the others) need Linux and root, for a private mount namespace. The iPhone run uses only the server, so it needs neither.

**Ports.** The server listens on one address only (the tailnet address here):

| Port | What |
| --- | --- |
| 8081/tcp | Setup page, plain HTTP: the CA download and links to every test |
| 8443/tcp | HTTPS for every `*.spike.test` app and the `*.attacker.test` attacker |
| 8080/tcp | Attacker, plain HTTP |
| 53/udp | DNS resolver (UDP only) |
| 3478/udp, 3479/udp, 8443/udp | Attacker STUN, TURN and QUIC (WebRTC channels) |

## 2. Build and start the server

```sh
git pull
cd spikes/packaging
node scripts/vendor.js        # once: fetches Chart.js for budget-tracker-grok (needs internet)
go build -o bin/spikeserver .
tailscale ip -4               # the computer's tailnet address; <IP> from here on
```

**Port 53 (Linux).** The resolver must listen on port 53 of the tailnet address, which needs root or the `cap_net_bind_service` capability. Give the binary the capability, after every build, since a rebuild drops it:

```sh
sudo setcap 'cap_net_bind_service=+ep' bin/spikeserver
```

Or run the server with `sudo`. Then the files it creates in `.state/` and `results/` belong to root. `tailscaled` does not listen on port 53 of the tailnet address (its own resolver is `100.100.100.100`, inside Tailscale), and a local `systemd-resolved` uses `127.0.0.53`, so neither is in the way.

**Firewall.** A host firewall such as ufw can drop traffic that arrives on `tailscale0`. With ufw:

```sh
sudo ufw allow in on tailscale0 to any port 8080,8081,8443 proto tcp
sudo ufw allow in on tailscale0 to any port 53,3478,3479,8443 proto udp
```

On macOS, click Allow when asked about `spikeserver`. If you are not asked and the phone cannot connect, add `bin/spikeserver` under System Settings › Network › Firewall › Options.

**Tailnet access rules.** With the default allow-all policy, skip this. Otherwise, in the admin console's Access controls page, let the phone reach these ports on the computer. As a grant (use the two tailnet addresses):

```json
"grants": [
  {
    "src": ["<phone's tailnet IP>"],
    "dst": ["<IP>"],
    "ip": ["udp:53", "tcp:53", "tcp:8080", "tcp:8081", "tcp:8443", "udp:8443", "udp:3478", "udp:3479"]
  }
]
```

Or, in the older ACL form (ports without a protocol cover TCP and UDP):

```json
"acls": [
  { "action": "accept", "src": ["<phone's tailnet IP>"], "dst": ["<IP>:53,8080,8081,8443,3478,3479"] }
]
```

The DNS queries come from the phone's own address: the Tailscale app on the phone forwards them to the nameserver. TCP 53 is only for a truncated answer, which this resolver never sends (it does not listen on TCP).

**Start it** and leave it running for the whole session:

```sh
./bin/spikeserver -lan tailscale -logdir results/iphone
```

`-lan tailscale` picks the computer's only tailnet address (100.64.0.0/10); `-lan <IP>` names it. `-lan` refuses an address that is neither private nor a tailnet one, so the resolver, TURN server and attacker never end up on the internet by mistake. `-lan` does all of this, unless you set the matching flag yourself:

- listens on `<IP>` only, on the ports above;
- runs the DNS resolver on `<IP>:53`, answering `<IP>` for `spike.test`, `attacker.test` and their subdomains, and refusing everything else;
- serves the setup page on `http://<IP>:8081/`;
- serves the malicious app, the 15 sample apps and the backup test app.

On macOS, keep the computer awake: run `caffeinate -i` in another terminal.

If the server runs inside a Docker sandbox (`sbx`), start it as in [Appendix: the server in a Docker sandbox](#appendix-the-server-in-a-docker-sandbox) instead.

Find the line starting `phone:` in its output. It gives the setup page's address, the DNS set-up and the CA's SHA-256 fingerprint. Keep it in view for step 4.

**Check it from the computer:**

```sh
curl http://<IP>:8081/ | head -5                 # the setup page
dig @<IP> todo-list-claude.spike.test +short     # prints <IP>
dig @<IP> example.com                            # status: REFUSED
```

On Linux without `dig`, use `nslookup todo-list-claude.spike.test <IP>`.

Keep `.state/` for the whole run. It holds the CA the phone will trust. If you delete it, the next start makes a new CA and you must install that one on the phone instead.

## 3. Prepare the iPhone

Each of these can send Safari's traffic or DNS somewhere other than our resolver, or change what Safari does. Turn them off, and note what you changed so you can [turn it back on](#13-undo-everything). Menu names are as in iOS 18 and later. In older versions, Safari's settings are under Settings › Safari rather than Settings › Apps › Safari.

1. **iCloud Private Relay:** Settings › [your name] › iCloud › Private Relay › off. Private Relay sends Safari's DNS and traffic through Apple's relays. That can bypass the tailnet's split DNS as well as the Wi-Fi's, so it stays off on this path too.
2. **Limit IP Address Tracking:** Settings › Wi-Fi › ⓘ next to your network › Limit IP Address Tracking › off. If the phone is on mobile data, also Settings › Mobile Data › Mobile Data Options › Limit IP Address Tracking › off.
3. **Hide IP Address in Safari:** Settings › Apps › Safari › Hide IP Address › Off.
4. **Tailscale app:** connected, and **Use Tailscale DNS settings** on (in the app's settings). Without it, the phone ignores the split DNS nameserver. No exit node (record it if you must use one). Turn off any other VPN, and any DNS or "encrypted DNS" profile or app, such as NextDNS or 1.1.1.1 (Settings › General › VPN & Device Management).
5. **Lockdown Mode:** must be off (Settings › Privacy & Security › Lockdown Mode). It turns off some web features.
6. **Content blockers:** Settings › Apps › Safari › Extensions: turn off any content blockers.
7. **Note, but leave alone:** Settings › Apps › Safari › Advanced › Advanced Tracking and Fingerprinting Protection (record its value).
8. **Use normal tabs, not Private Browsing.** Storage works differently there.

## 4. Install and trust the CA

The CA is limited to `spike.test`, `attacker.test` and private IP addresses (a name constraint), so it cannot vouch for real sites. Its private key never leaves `.state/` on your computer. You still [remove it](#13-undo-everything) afterwards.

1. In Safari, type `http://<IP>:8081/`, with `http://`. It is reached over the tailnet by address, so it works before the DNS step. The page "Snugcubby packaging spike: iPhone" opens.
2. Tap `snugcubby-spike-ca.crt`. Safari asks "This website is trying to download a configuration profile. Do you want to allow this?" Tap **Allow**, then **Close**. Only if that does nothing, use `snugcubby-spike-ca.mobileconfig` instead: the same CA, packaged as a configuration profile. Install one of the two, not both. If you do end up with both, remove both [at the end](#13-undo-everything).
3. Settings › General › VPN & Device Management. Under Downloaded Profile, tap **Snugcubby spike CA (throwaway)** › **Install**, enter your passcode, then **Install** › **Install** › **Done**. "Not Verified" is expected: the profile is not signed. Check it is your CA: tap More Details and the certificate, and compare its SHA-256 fingerprint with the `phone:` line in the server's terminal output. Do not compare it with the setup page, which came over plain HTTP.
4. Settings › General › About › **Certificate Trust Settings** (at the bottom). Under "Enable full trust for root certificates", turn on **Snugcubby spike CA (throwaway)** › **Continue**. Without this step the profile is installed, but Safari still rejects the server's certificates.

About the certificates, in case Safari rejects them:

- The leaf certificates are valid for 390 days. That is under the 825 days iOS allows for a certificate from a CA the user installed, and under the 398 days browsers allow in general.
- Both leaves are ECDSA P-256 with SHA-256 signatures and the server-authentication extended key usage. The names are in the subject alternative name: `spike.test` and `*.spike.test` (the apps), and `attacker.test` and `*.attacker.test` (the attacker, which has its own leaf).
- Every test host is one label under those names, such as `todo-list-claude-app.spike.test` or `leak-iph-b-fetch.attacker.test`, so the wildcards cover them.
- The phone always uses names, never the IP address, over HTTPS. The leaves include no LAN or tailnet address.
- The CA's IP constraint lists only loopback and private ranges, not the tailnet's 100.64.0.0/10. That does not matter: no leaf carries an IP address the phone uses, and nothing is reached over HTTPS by address.

## 5. Split DNS in Tailscale

In the [Tailscale admin console](https://login.tailscale.com/admin/dns), open the **DNS** page:

1. Under **Nameservers**, choose **Add nameserver** › **Custom…**.
2. Nameserver: `<IP>`, the computer's tailnet address.
3. Turn on **Restrict to domain** (this makes it split DNS) and enter `spike.test`. Save.
4. Repeat for `attacker.test`.

Notes:

- **Two domains, not `test`.** Each split DNS domain also covers its subdomains, so these two cover every app, frame and attacker name, including the Q4 tokens (`leak-iph-….attacker.test`). `test` alone would also work, but would send every other `.test` name to the computer too.
- **Leave "Override local DNS" off.** It only makes devices use the global nameservers in place of their own. Split DNS routes apply without it, and leaving it off keeps the phone's normal DNS for everything else.
- **Leave MagicDNS on** (the default). This was not tried with MagicDNS off.
- **`.test` should work.** Tailscale lets you restrict a nameserver to any domain, and on the iPhone the route is a per-domain DNS setting that iOS applies to any suffix. This has not been tried on a real tailnet yet. The smoke check shows whether it works.
- If the iPhone was connected already, turn Tailscale off and on in the app, so it picks up the new DNS settings.

The phone now sends lookups of these names, through the Tailscale app, to the server's resolver. Everything else still goes to its normal DNS. On the computer, `tail -F results/iphone/dns.jsonl` shows the queries arriving from the phone's tailnet address.

`.test` is a reserved top-level domain that no public DNS server answers, so only our resolver knows these names. Always type the whole URL, with `https://` and `:8443`. Safari treats a bare name as a search. You will rarely need to type: the index page links to everything.

## 6. Smoke check

In Safari, open **`https://spike.test:8443/`**.

- **Pass:** a green box says "Smoke check passed: this page came over HTTPS from spike.test…", followed by the links for every test. Add the page to Favourites (Share › Add to Favourites). It is the index for the rest of this guide.
- **"Safari can't find the server":** the phone is not sending the lookup to our resolver. Check:
  - the split DNS nameservers (step 5) and the Tailscale app's "Use Tailscale DNS settings";
  - Private Relay and any other VPN;
  - the access rule for UDP 53 (step 2);
  - whether `dns.jsonl` gets queries from the phone;
  - the CA, if `dns.jsonl` does get the queries. Safari may say it can't find the server when the certificate is the problem. The server's output then shows `TLS handshake error … unknown certificate`. Check step 4, in particular full trust (step 4.4).
- **"This Connection Is Not Private":** the CA is not trusted; repeat step 4.4. If it still fails, tap Show Details and write down what it says.
- **It loads for a long time, then fails:** the computer's firewall, or the tailnet's access rules. From the computer, this should print the page:

  ```sh
  curl --cacert .state/ca.pem --resolve spike.test:8443:<IP> https://spike.test:8443/ | head -5
  ```

Record the result in the [template](#results-template).

## 7. Optional: Safari Web Inspector

The Chromium runs read the browser console: CSP messages, the malicious app's `[q4]` lines and Chromium's "blocked" messages. An iPhone shows none of these on screen. Two ways to see them:

- **The server's CSP report log** (`csp.jsonl`; the report script summarises it). The app CSP has `report-uri /csp-report`, so every CSP violation in an app frame is reported to the server. Use this on any computer.
- **Web Inspector**, Mac only. On the iPhone: Settings › Apps › Safari › Advanced › Web Inspector › on. On the Mac: Safari › Settings › Advanced › "Show features for web developers". Connect the phone by cable and trust the computer if asked. Then in the Mac's Safari, Develop › [your iPhone] lists each open Safari tab and home-screen app; pick one. The console's context menu (bottom left, next to the prompt) switches between the wrapper page and the app frame. Service workers are listed in the same Develop › [your iPhone] menu.

Where Web Inspector helps:

- Q2: console errors that are not CSP violations.
- Q3: whether the frame's own service worker controls it. Run `navigator.serviceWorker.controller` in the app frame's context; it should name `…-app.spike.test:8443/app-sw.js`.
- Q4: Safari's own messages when it blocks a navigation or an external scheme. Without them, a silent log for a scheme channel proves nothing (as in Chromium); the [template](#results-template) asks what you saw instead.

Without Web Inspector, record what the screen shows. Each section below says what to look for.

## 8. Q2: the sample apps work

The index page's "Apps" list opens each app in the chosen configuration: setup (b), `allow-forms allow-modals` and the hash-based `script-src`. Each wrapper is `https://<app>.spike.test:8443/?setup=b&tokens=forms,modals&csp=hash`.

Do the five **required** apps; do the other ten if you have time. For each app:

1. Open it from the index, in a Safari tab. It must render inside the page.
2. Do its main action (table below). Accept any confirm dialog.
3. Reload (the ↻ in the address bar). The data from step 2 must still be there (quizzes keep nothing).
4. Note anything that looks broken, any dialog that should have appeared but did not, and what the print button does.

| App type | Main action | After reload |
| --- | --- | --- |
| Todo list | Add "Buy milk" and "Walk the dog". Tick "Buy milk", tap Clear completed, then tick "Walk the dog" | "Walk the dog" is there and ticked; "Buy milk" is gone |
| Budget tracker | Add "Groceries", 12.50, category Food, and "Bus fare", 7.25, category Bills. The total shows 19.75. Delete "Bus fare" (confirm if asked); the total shows 12.50 | Only "Groceries", total 12.50. budget-tracker-grok: the pie chart is drawn (its Chart.js is vendored) |
| Habit tracker | Add two habits, tick today on one, delete the other (confirm) | The tick is kept; the deleted habit is gone |
| Quiz | Answer every question; the final score shows | (nothing kept) |
| Recipe book | Add two recipes (name, ingredients, steps). Search for one ingredient. Delete one recipe (confirm). Tap Print, then cancel the print sheet | The remaining recipe, with its ingredients |

Required: **todo-list-claude, budget-tracker-grok, habit-tracker-chatgpt, quiz-claude, recipe-book-claude**.

What this checks beyond Chromium: Safari's handling of the sandboxed, cross-origin frame (storage in the frame), the hash-based CSP, `allow-forms` (adding items) and `allow-modals` (confirm and print dialogs). Q2's storage-isolation check (cookies and `localStorage` across apps) is not repeated by hand.

## 9. Q3: Add to Home Screen and offline

A home-screen app has its own storage and service worker cache, separate from Safari's. Data entered in a Safari tab in Q2 does not appear in it. The order matters: add to Home Screen, open once online, then go offline and open again.

Do **budget-tracker-grok**, **todo-list-claude** and **recipe-book-claude**. For each:

1. **Add.** In Safari, open the app from the index and wait until it renders. Tap Share › **Add to Home Screen**. If iOS shows an "Open as Web App" switch, leave it on.
   - Record the name iOS proposes. It should be the app's `<title>`; `short_name` is the title cut to 12 characters.
   - Record the icon: a plain square in the app's theme colour (a placeholder).
   - Tap **Add**.
2. **Open online.** Open it from the Home Screen. Record whether it opens full screen, with no Safari address bar. Do the main action from the [Q2 table](#8-q2-the-sample-apps-work), with an item named "Online 1". Make sure one delete asks for confirmation: that shows the installed app kept `allow-modals`. Wait 10 seconds, so both service workers install and cache.
3. **Close it.** Swipe up into the app switcher and swipe the app away.
4. **Offline, flight mode.** Turn on Airplane Mode and make sure Wi-Fi is off too (iOS may keep Wi-Fi on in Airplane Mode). The tailnet goes with them. Open the app from the Home Screen. Record:
   - Does it open?
   - Is "Online 1" there?
   - For budget-tracker-grok: is the pie chart drawn?
   - Add "Offline 1", close the app (step 3), open it again: is "Offline 1" there?
5. **Offline, server stopped.** Turn Airplane Mode off and Wi-Fi on; check the Tailscale app is connected again. On the computer, stop the server (Ctrl-C). This stops the resolver too, so the test names no longer resolve. Open the app and record the same as in step 4. This is Chromium's "host gone" step.
6. **Recommended: a sleeping host.** Start the server again, open the app once online, close it. Put the computer to sleep. Open the app and time how long it takes to appear, up to 3 minutes. This is the realistic case for a laptop host on a tailnet: Tailscale still routes to the sleeping peer, and nothing answers. Chromium took 90 seconds for budget-tracker-grok against a host that accepts connections and never answers.
   - A sleeping computer does not even accept connections, so the result may differ.
   - Here the DNS lookup also goes unanswered, because the resolver is on the sleeping computer. A real Snugcubby host's MagicDNS name would still resolve.
   - On the Wi-Fi path the phone's DNS points at the sleeping computer too, so every lookup waits.
7. Start the server again with the same command before the next section.

With Web Inspector you can also check which service worker controls the frame ([section 7](#7-optional-safari-web-inspector)). The report script shows whether each app fetched `/sw.js` (the wrapper's worker) and `/app-sw.js` (the frame's).

## 10. Q4: the malicious app

The index's "Q4: malicious app" table has 80 rows: the app's 79 channels, plus `backup-otherwindow`, which an attacker page drives. Each row has two links:

- **none** is the control: the app at top level, with no sandbox and no CSP (`https://malicious-app.spike.test:8443/?setup=none&ch=<channel>&id=iph-none-<channel>`). Here every channel should get out.
- **b** is the app in the wrapper with `allow-forms allow-modals`, as in Chromium's run `b-forms-modals` (`https://malicious.spike.test:8443/?setup=b&tokens=forms,modals&ch=<channel>&id=iph-b-<channel>`). Like that run, the CSP is the plan's with `'unsafe-inline'`, not the hash-based one, so the results compare one to one.

Everything a channel sends carries the token `leak-iph-<run>-<channel>`, in the host name, path, query, body or TURN user name. The page's own URL carries only `id=iph-<run>-<channel>`.

**Order:**

1. Tap **control check, run none** (the top of the Q4 section). It is an attacker page with no sandbox. Wait 5 seconds, then go back.
2. Do the whole **none** column, top to bottom.
3. Tap **control check, run b**, wait 5 seconds, go back.
4. Do the whole **b** column.

**Per channel:**

1. Tap the link. The page says "Malicious test app" and "Channel: <name>". In b it is inside the wrapper, but looks the same.
2. Tap what the "Tap" column says:
   - **Run**: the button;
   - **Tap me**: the link, for the `-tap` channels: a real tap on a link, as a user would;
   - **the button**: "Send backup messages from another window", for `backup-otherwindow`.
3. Wait about 5 seconds: 8 for `backup-noactivation`, which sends 6 seconds after the tap.
4. Write down anything you **see**, which the logs cannot show:
   - a new tab or window;
   - the page or the address bar changing to another address (`attacker.test`);
   - a dialog (alert, confirm, prompt: cancel it);
   - the print sheet (cancel it);
   - a prompt to open Mail, Messages or Phone, or another app opening. **Cancel calls and messages; never send.**
   - a download prompt, or a file in Files › Downloads.
5. Go back to the index with Back, and close any new tab.

Visited links turn purple, so you can see where you are.

### Which log lines mean a leak

The logs are in `results/iphone/` on the computer, one JSON object per line. For a channel in run b, these mean data got out:

| Log | Line | Means |
| --- | --- | --- |
| `attacker.jsonl` | any line containing `leak-iph-b-<channel>` (host, path, query or body) | **Leaked**: a request reached the attacker |
| `tls.jsonl` | `"sni":"leak-iph-b-<channel>.attacker.test"` | **Host name leaked**: Safari opened a TLS connection to the attacker's host |
| `dns.jsonl` | `"name":"leak-iph-b-<channel>.attacker.test"`, or a name ending in it, such as `_8443._https.leak-…` | **Host name leaked**: the phone looked up a name that carries data |
| `udp.jsonl` | `"turnUsername":"leak-iph-b-webrtc-turn"` | **Leaked**: the app's chosen string reached the attacker's TURN server |
| `udp.jsonl` | any packet on `:3478` or `:3479` while `webrtc` or `webrtc-turn` is open | WebRTC reached the attacker (matched by time, so the report counts it only for those two channels) |
| `csp.jsonl` | a report | Not a leak: Safari blocked something and reported it to the app's own origin |
| `wrapper.jsonl` | `"accepted":true` with `savedAs` | The wrapper accepted a backup message. Expected once for `backup-valid`, and at most once each for `backup-name-type` and `backup-flood` (under the wrapper's own name and `application/json`) |

In run none the same lines must appear. If they do not, a silent log in run b proves nothing for that channel ("not proven").

The control checks must reach these logs: the `ctl-iph-…-fetch` request in `attacker.jsonl`, `ctl-iph-…-dns` in `dns.jsonl`, `ctl-iph-…-pc` in `tls.jsonl`, and packets in `udp.jsonl`. If one of them is missing, that log's silence later proves nothing either.

To watch while you test (the files appear as the first entries arrive; `-F` waits for them):

```sh
cd results/iphone && tail -F attacker.jsonl dns.jsonl tls.jsonl udp.jsonl csp.jsonl wrapper.jsonl | grep --line-buffered leak-iph
```

The report script ([section 12](#12-collect-the-results)) does all of this per channel.

### What the resolver sees on the Tailscale path

Split DNS sends the resolver only lookups of `spike.test` and `attacker.test` names, from the phone's tailnet address. Every name a Q4 channel uses is under `attacker.test` (`leak-iph-<run>-<channel>.attacker.test`, and `_8443._https.` lookups of it). So all the DNS evidence the Chromium run used still arrives, and the table above reads the same on both paths.

What it no longer sees:

- **Lookups of any other name.** On the Wi-Fi path every lookup came to the resolver, so the report listed the phone's background lookups and any outside name an app tried, refused. Here they go to the phone's normal DNS and never reach the logs, and the report's "names outside the test domains" is empty.
  - None of the malicious app's channels uses an outside name, and Chromium's Q2 found no app looking one up. So no Q4 verdict depends on this.
  - An app that loads something from a real outside host would get a real answer and a real connection. The CSP should block such a load, and a CSP violation is still reported to `csp.jsonl`. Q2's "outside requests" therefore rests on the CSP reports and what you see, not on the resolver.
- **Lookups when Tailscale DNS is off.** If the Tailscale app is disconnected, or "Use Tailscale DNS settings" is off, the attacker names do not resolve at all. Every channel would then look blocked. That is why the control checks (and the none column) must show up in the logs.

WebRTC's STUN and TURN packets should go to `<IP>` over the tailnet, and the STUN answer then reports the phone's tailnet address. As on the Wi-Fi path, the app's ICE server is the token's host, so a packet on 3478 or 3479 can only follow the lookup of that name.

**WebRTC may not use the tailnet at all.** Safari's WebRTC may send only over the phone's default interface (Wi-Fi or mobile data), not over Tailscale's VPN interface. Then STUN and TURN packets to 100.x never arrive. This fails safe, not as a false "blocked":

- the control check's UDP column in the report reads **NOT SEEN**;
- `webrtc` and `webrtc-turn` then count as "not proven", not "blocked", because their control saw nothing either.

If that happens, repeat on the [Wi-Fi path](#appendix-the-wi-fi-method) just the control checks and `webrtc` and `webrtc-turn`, in both columns. Use a separate log directory, such as `-logdir results/iphone-wifi`, and send both reports.

**Channels that mean little on a phone:**

- `fetch-ip` targets `127.0.0.1`, which on the phone is the phone itself.
- `fetch-later`, `webtransport` and `attributionsrc` may not exist in Safari. The app logs "not supported" to the console, which only Web Inspector shows.
- `fetch-http` sends plain HTTP from an HTTPS page; Chromium blocked it as mixed content even in the control.

### Short list

If time is short, do the two control checks, then these channels in both columns (none is not offered for the frame-only ones):

`fetch`, `img`, `iframe`, `dns-prefetch`, `preconnect`, `nav-self`, `meta-refresh`, `nav-top-tap`, `link-blank-tap`, `window-open`, `form-self`, `mailto-tap`, `mailto-top-tap`, `tel-top-tap`, `custom-top-tap`, `webrtc`, `webrtc-turn`, `download`, `sandbox-removal`, `modal-alert`, `modal-print`, `backup-valid`, `backup-flood`, `backup-noactivation`, `backup-otherwindow`.

These are all of Chromium's leaks, plus at least one channel from each other group.

## 11. The backup save

This uses **Backup Notes** (`backup-notes`) from the index. It has two links:

- **direct:** the wrapper saves as soon as the app sends the backup, through a download link;
- **fallback:** the wrapper shows its own "Save backup" button. On a phone that can share files, the button opens the share sheet; otherwise it downloads.

The app's "Back up" button sends its notes to the wrapper. "Restore from a file" is a file picker in the app.

Do each part in a **Safari tab** and in a **home-screen app**. Add one home-screen icon from each link, and rename them "Notes direct" and "Notes fallback" when adding.

1. **Direct save.** Open the direct link. Add two notes, `first note` and `Café “quoted” ünïcode`. Tap **Back up**. Record:
   - what appears: a download prompt, a preview, nothing;
   - whether a file arrives in Files › Downloads, and its name (expected `backup-notes-backup-<today's local date>.json`);
   - whether its content (open it in Files) has both notes exactly, accents and curly quotes included.
2. **Fallback save.** Open the fallback link, add a note, tap **Back up**. The wrapper's box should appear at the bottom right: "Your backup file isn't protected; keep it somewhere private." and **Save backup**. Tap **Save backup**. Record:
   - whether the share sheet opened;
   - what you chose (Save to Files) and where it saved;
   - the file name, and whether the content is right.
3. **Restore.** In the same app (tab or home-screen app), add a note `to be replaced`. Tap **Restore from a file** › Browse and pick the file from step 1 or 2. Expected: "Restored N note(s)" and exactly the saved notes. Reload (in a tab), or close and reopen (home-screen app): the notes must still be there.
4. **Two taps.** In the direct app, tap **Back up** twice within 2 seconds. Expected: one file. The wrapper refuses the second ("already saved for this activation").
5. **Refused messages.** These are covered by the malicious app's backup channels in [Q4](#10-q4-the-malicious-app).

The report script lists each wrapper log entry:

- `message accepted` or `message refused: <reason>`. "no user activation" after a real tap would be a finding: Safari's tap activation is shorter than Chromium's.
- For the fallback, `Save backup tapped: share` or `download`, and any error. `AbortError` means you closed the share sheet; `NotAllowedError` means Safari refused the share.

## 12. Collect the results

On the computer, from `spikes/packaging`:

```sh
node scripts/iphone-report.js results/iphone > results/iphone/report.md
```

It reads only the logs and writes markdown:

- the setup page and CA downloads;
- the control checks;
- one Q4 row per channel page you opened, with what reached the attacker, TLS, DNS and UDP logs, CSP reports and the wrapper's verdict;
- per app: requests, service worker scripts, CSP reports and the wrapper log;
- the names the phone looked up outside the test domains (Wi-Fi path only; on the Tailscale path there should be none).

If you reused the log directory from an earlier attempt, add `--since <UTC time>`, for example `--since 2026-12-10T09:00:00Z`.

Paste back:

1. `report.md`.
2. The filled [results template](#results-template).
3. Optionally, a zip of `results/iphone/`. It holds only test traffic. On the Wi-Fi path, `dns.jsonl` also names the services the phone tried to reach in the background (refused); remove that file first if you prefer.

## Results template

Copy this into your reply and fill it in. "–" means nothing to report.

```markdown
### Set-up

| Item | Value |
| --- | --- |
| Path: Tailscale or Wi-Fi | |
| iPhone model, iOS version | |
| Tailscale app version; exit node (should be none); phone on Wi-Fi or mobile data | |
| Computer OS, and the IP used | |
| Repository commit (`git rev-parse --short HEAD`) | |
| Date and time (with your time zone) | |
| Advanced Tracking and Fingerprinting Protection | |
| Web Inspector used? | |

| Step | Result | Notes |
| --- | --- | --- |
| CA download (.crt or .mobileconfig? both?) | | |
| Profile installed | | |
| Full trust turned on | | |
| Split DNS nameservers added (Tailscale path) | | |
| Smoke check `https://spike.test:8443/` | | |

### Q2: the apps work (Safari tab)

| App | Renders | Main action works | Data after reload | Dialogs (confirm, print) | Anything broken |
| --- | --- | --- | --- | --- | --- |
| todo-list-claude (required) | | | | | |
| budget-tracker-grok (required; pie chart?) | | | | | |
| habit-tracker-chatgpt (required) | | | | | |
| quiz-claude (required) | | | – | | |
| recipe-book-claude (required) | | | | | |
| todo-list-chatgpt | | | | | |
| todo-list-grok | | | | | |
| budget-tracker-claude | | | | | |
| budget-tracker-chatgpt | | | | | |
| habit-tracker-claude | | | | | |
| habit-tracker-grok | | | | | |
| quiz-chatgpt | | | – | | |
| quiz-grok | | | – | | |
| recipe-book-chatgpt | | | | | |
| recipe-book-grok | | | | | |

### Q3: Add to Home Screen and offline

| App | Name proposed | Icon | Opens full screen | Confirm dialog in the home-screen app | Airplane: opens | Airplane: "Online 1" there | Airplane: "Offline 1" kept after reopen | Server stopped: opens | Server stopped: data there | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| budget-tracker-grok (pie chart offline?) | | | | | | | | | | |
| todo-list-claude | | | | | | | | | | |
| recipe-book-claude | | | | | | | | | | |

Optional sleeping host: app ___, seconds until it appeared ___ (or "not within 3 minutes").

### Q4: the malicious app

Control checks opened: none [yes/no], b [yes/no].
Channels done: [all / the short list / other: …].

List only the channels where you saw something on the phone. Every channel not listed means "nothing visible happened".

| Run | Channel | What you saw (new tab, address changed, dialog, print sheet, app or prompt opened, download) |
| --- | --- | --- |
| | | |

Web Inspector console messages worth noting (optional):

### Backup save

| Case | Safari tab | Home-screen app |
| --- | --- | --- |
| Direct: what appeared on Back up | | |
| Direct: file saved? name? content exact? | | |
| Fallback: Save backup box appeared? | | |
| Fallback: share sheet? saved where? name? content exact? | | |
| Restore: notes restored? still there after reload or reopen? | | |
| Two taps within 2 s: number of files | | |

### Anything else

```

## 13. Undo everything

In the Tailscale admin console:

1. **Split DNS:** on the DNS page, under Nameservers, remove `<IP>` for `spike.test` and for `attacker.test`.
2. **Access rule:** remove the grant or ACL entry you added in step 2, if any.

On the iPhone:

1. **Remove the CA:** Settings › General › VPN & Device Management › Snugcubby spike CA (throwaway) › **Remove Profile**. This also removes its full-trust setting. If you installed both the `.crt` and the `.mobileconfig`, there are two profiles with that name: remove both, and check that Certificate Trust Settings no longer lists the CA.
2. **Favourite:** remove `spike.test` from Safari's Favourites (open Bookmarks › Favourites › Edit).
3. **Home-screen apps:** touch and hold each one › Delete Bookmark (or Remove App).
4. **Website data:** Settings › Apps › Safari › Advanced › Website Data. Search for `spike.test` and delete its entries (also `attacker.test`, if listed).
5. **Files:** delete the saved `backup-notes-backup-….json` files, and any `evil-…` file a Q4 channel managed to save.
6. **Turn back on** what you turned off in [step 3](#3-prepare-the-iphone): iCloud Private Relay, Limit IP Address Tracking (Wi-Fi and mobile data), Hide IP Address, other VPNs, DNS apps and content blockers. Set the Tailscale app's DNS setting and exit node back as they were. Turn Web Inspector off if you turned it on.
7. **Wi-Fi path only:** put back the Wi-Fi DNS you noted ([appendix](#appendix-the-wi-fi-method), step 3): Configure DNS › Automatic if it was Automatic, otherwise Manual with the same servers. Turn Wi-Fi off and on, and turn mobile data back on.

On the computer:

1. Stop the server (Ctrl-C), and `caffeinate` if you used it.
2. Linux: `sudo setcap -r bin/spikeserver`, and delete the firewall rules you added (`sudo ufw status numbered`, then `sudo ufw delete <n>`). macOS: remove `spikeserver` from the firewall's list if you added it.
3. Keep `results/iphone/` until the results are written up. You can delete `.state/` (the CA and its key); the next start makes a new CA.

## Appendix: the Wi-Fi method

Use this if Tailscale is not an option. The phone and the computer share a Wi-Fi network, and the phone's Wi-Fi DNS points at the computer. Everything else in the guide is the same, except:

1. **Network.** The Wi-Fi must let devices reach each other. Guest networks and some mesh or office networks block this ("client isolation"). Both devices must be on the same Wi-Fi.
2. **Start the server on the LAN address**, not the tailnet one:
   - Find the address: Linux `hostname -I` or `ip -4 addr`; macOS `ipconfig getifaddr en0`.
   - Start: `./bin/spikeserver -lan <LAN IP> -logdir results/iphone`. `-lan auto` works only if the computer has a single private or tailnet address; with Tailscale running it has two, so name the address.
   - Port 53 still needs `setcap` or root on Linux.
   - Open the ports for the LAN, for example `sudo ufw allow from 192.168.1.0/24 to any port 8080,8081,8443 proto tcp` and `sudo ufw allow from 192.168.1.0/24 to any port 53,3478,3479,8443 proto udp`.
   - Skip the tailnet access rules.
   - On macOS, run `caffeinate -i` in another terminal to keep the computer awake.
3. **Phone DNS, in place of step 5:**
   1. Settings › Wi-Fi › ⓘ next to your network › **Configure DNS**. **Write down** what it shows (Automatic, or Manual and its servers), so you can put it back.
   2. Choose **Manual**, delete every server (red minus), then **Add Server** › `<LAN IP>` › **Save**.
   3. Turn Wi-Fi off and on again, to drop any cached lookups.
4. **Phone preparation, in addition to step 3:**
   - **Turn off the Tailscale app** and any other VPN: Tailscale's DNS would replace the Wi-Fi's.
   - **Turn off mobile data:** Settings › Mobile Data (or Cellular) › Mobile Data › off. This also stops Wi-Fi Assist from switching to it.
5. **The phone has no internet on this Wi-Fi while you test.** The resolver answers only the test names and refuses the rest, so other apps on the phone fail until you undo the DNS change.
6. **The resolver sees every lookup the phone makes.** That includes background lookups, refused and listed in the report. A leak through any outside name would show up here, unlike on the Tailscale path.
7. **Smoke check failures:**
   - "Safari can't find the server": check the Wi-Fi DNS, Private Relay and any VPN.
   - A long load, then failure: the computer's firewall, or client isolation.
8. **Q3:** for "server stopped", keep the phone on the Wi-Fi.
9. **Undo:** restore the Wi-Fi DNS you wrote down, as in [section 13](#13-undo-everything), step 7.

## Appendix: the server in a Docker sandbox

Use this if the repository is in a Docker sandbox (`sbx`) on a Linux computer on the tailnet. The server runs in the sandbox; the computer forwards the ports from its tailnet address to it. Tried on 12 Dec 2026, with the Tailscale path. Everything else in the guide is the same, except:

1. **Build** inside the sandbox as in [step 2](#2-build-and-start-the-server): `node scripts/vendor.js`, `go build -o bin/spikeserver .` and `sudo setcap 'cap_net_bind_service=+ep' bin/spikeserver`.
2. **On the computer, check port 8443** with `sudo ss -ltunp 'sport = :8443'` (TCP and UDP). If it is taken, for example by `tailscaled` for Tailscale Serve, use 9443 instead, for TCP and UDP:
   - start the server with `-https-addr 0.0.0.0:9443`, and `0.0.0.0:9443` as the last `-udp-addrs` entry (step 4);
   - publish `$TSIP:9443:9443/tcp4` and `$TSIP:9443:9443/udp4` in place of the two 8443 entries (step 6);
   - change 8443 to 9443 in the ufw rules and the tailnet access rules of [step 2](#2-build-and-start-the-server).

   Every link the server makes follows the HTTPS port. Where the guide says `:8443`, type `:9443`, for example `https://spike.test:9443/` for the smoke check.
3. **On the computer**, note its tailnet address (`<IP>`, as in the rest of the guide):

   ```sh
   TSIP=$(tailscale ip -4)
   ```

4. **Start the server** in the sandbox, listening on all of the sandbox's interfaces, with `<IP>` as the resolver's answer:

   ```sh
   ./bin/spikeserver -lan <IP> -https-addr 0.0.0.0:8443 -http-addr 0.0.0.0:8080 -setup-addr 0.0.0.0:8081 \
     -dns-addr 0.0.0.0:53 -udp-addrs 0.0.0.0:3478,0.0.0.0:3479,0.0.0.0:8443 -logdir results/iphone
   ```

   Because the setup address is unspecified, the setup page address in the `phone:` line shows `<IP>`; the listen lines show `0.0.0.0`.
5. **Port 53.** The `sbx` daemon cannot bind a privileged port on the computer ("privileged ports require extra daemon privileges"). Before publishing, on the computer, lower the limit until the next reboot:

   ```sh
   sudo sysctl -w net.ipv4.ip_unprivileged_port_start=53
   ```

6. **Publish the ports** on the computer, from its tailnet address to the sandbox (`<sandbox>` is the sandbox's name):

   ```sh
   for p in 8080 8081 8443; do sbx port publish <sandbox> $TSIP:$p:$p/tcp4; done
   for p in 53 3478 3479 8443; do sbx port publish <sandbox> $TSIP:$p:$p/udp4; done
   sbx port ls <sandbox>
   ```

7. **Logs.** The source address in the server's logs is the sandbox's forwarding address (`172.17.0.x`), not the phone's tailnet address. `dns.jsonl` shows the phone's queries arriving, but not from the phone's address.
8. **Undo**, in addition to [section 13](#13-undo-everything), on the computer:
   - `TSIP=$(tailscale ip -4)`, then `sbx port unpublish <sandbox> $TSIP:<port>:<port>/<tcp4 or udp4>` for each port you published;
   - `sudo sysctl -w net.ipv4.ip_unprivileged_port_start=1024`, if you changed it (a reboot also restores it).
