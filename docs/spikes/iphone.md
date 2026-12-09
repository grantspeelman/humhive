# Packaging spike: running the iPhone Safari half

How-to · 9 Dec 2026 · the iPhone part of the [packaging spike](packaging.md): Q2, Q3, Q4 and the backup save, repeated by hand in iPhone Safari. The Chromium results it repeats are in [results/](results/): [Q2](results/q2-chromium.md), [Q3](results/q3-chromium.md), [Q4](results/q4-chromium.md) and the [backup save](results/backup-chromium.md).

The spike server runs on your computer. The iPhone, on the same Wi-Fi, uses the computer as its DNS server and trusts the spike's throwaway CA. You do each test on the phone and note what you see. The server logs everything that reaches it. At the end you run a report script, fill in the [results template](#results-template) and paste both back, so the results can be written up as `docs/spikes/results/*-iphone.md`.

Allow 2 to 3 hours. Q4 is the longest part (about 150 page loads). It has a [short list](#short-list) if time runs out.

## Contents

1. [What you need](#1-what-you-need)
2. [Build and start the server](#2-build-and-start-the-server)
3. [Prepare the iPhone](#3-prepare-the-iphone)
4. [Install and trust the CA](#4-install-and-trust-the-ca)
5. [Point the phone's DNS at the computer](#5-point-the-phones-dns-at-the-computer)
6. [Smoke check](#6-smoke-check)
7. [Optional: Safari Web Inspector](#7-optional-safari-web-inspector)
8. [Q2: the sample apps work](#8-q2-the-sample-apps-work)
9. [Q3: Add to Home Screen and offline](#9-q3-add-to-home-screen-and-offline)
10. [Q4: the malicious app](#10-q4-the-malicious-app)
11. [The backup save](#11-the-backup-save)
12. [Collect the results](#12-collect-the-results)
13. [Undo everything](#13-undo-everything)

## 1. What you need

- **An iPhone.** Note its model and iOS version (Settings › General › About).
- **A computer on the same Wi-Fi**, running macOS or Linux (see the table below). The Wi-Fi must let devices reach each other. Guest networks and some mesh or office networks block this ("client isolation").
- **On the computer:** a checkout of this repository, Go 1.27 or later, Node 18 or later, and `curl` and `tar` (both come with macOS and most Linux systems). Playwright and Chromium are not needed.
- **Optional:** a Mac with Safari and a USB cable, for [Web Inspector](#7-optional-safari-web-inspector).
- **While you test, the phone has no internet on this Wi-Fi.** The spike's resolver answers only the test names and refuses the rest. Other apps on the phone will fail until you [undo](#13-undo-everything) the DNS change. Turn off mobile data too (step 3), so nothing goes round the test network.

| Computer | Runs the server? | What to know |
| --- | --- | --- |
| macOS | Should work; not tried. | No root needed: since 10.14, macOS lets any user listen on port 53. If the firewall is on, allow incoming connections for `spikeserver` when asked. |
| Linux | Yes. Tested in a container, but not with a phone. | Port 53 needs root or `cap_net_bind_service` (step 2). Open the ports in the firewall, if there is one. |
| Windows | Not tried. | Go builds it. You would need to allow it through Windows Defender Firewall. Use macOS or Linux if you can. |
| WSL2, a VM, Docker | Not without bridged networking. | Behind NAT the phone cannot reach the server. |

The Chromium scripts (`scripts/q2.js` and the others) need Linux and root, for a private mount namespace. The iPhone run uses only the server, so it needs neither.

**Ports.** The server listens on the computer's LAN address only:

| Port | What |
| --- | --- |
| 8081/tcp | Setup page, plain HTTP: the CA download and links to every test |
| 8443/tcp | HTTPS for every `*.spike.test` app and the `*.attacker.test` attacker |
| 8080/tcp | Attacker, plain HTTP |
| 53/udp | DNS resolver |
| 3478/udp, 3479/udp, 8443/udp | Attacker STUN, TURN and QUIC (WebRTC channels) |

## 2. Build and start the server

```sh
git pull
cd spikes/packaging
node scripts/vendor.js        # once: fetches Chart.js for budget-tracker-grok (needs internet)
go build -o bin/spikeserver .
```

Find the computer's address on the Wi-Fi (use it wherever this guide says `<IP>`):

- macOS: `ipconfig getifaddr en0` (Wi-Fi is usually `en0`).
- Linux: `hostname -I` or `ip -4 addr`.

**Linux only:** let the binary use port 53, after every build:

```sh
sudo setcap 'cap_net_bind_service=+ep' bin/spikeserver
```

Or run the server with `sudo`. Then the files it creates in `.state/` and `results/` belong to root.

**Firewall.** On macOS, click Allow when asked about `spikeserver`. If you are not asked and the phone cannot connect, add `bin/spikeserver` under System Settings › Network › Firewall › Options. On Linux with ufw, for example (use your network's range):

```sh
sudo ufw allow from 192.168.1.0/24 to any port 8080,8081,8443 proto tcp
sudo ufw allow from 192.168.1.0/24 to any port 53,3478,3479,8443 proto udp
```

**Start it** and leave it running for the whole session:

```sh
./bin/spikeserver -lan <IP> -logdir results/iphone
```

`-lan auto` finds the address itself if the computer has only one private IPv4 address. Otherwise it lists the candidates. `-lan` does all of this, unless you set the matching flag yourself:

- listens on `<IP>` only, on the ports above;
- runs the DNS resolver on `<IP>:53`, answering `<IP>` for `spike.test`, `attacker.test` and their subdomains;
- serves the setup page on `http://<IP>:8081/`;
- serves the malicious app, the 15 sample apps and the backup test app.

The last lines of its output name the setup page and the CA's SHA-256 fingerprint. On macOS, keep the computer awake: run `caffeinate -i` in another terminal.

**Check it from the computer:**

```sh
curl http://<IP>:8081/ | head -5                 # the setup page
dig @<IP> todo-list-claude.spike.test +short     # prints <IP>
dig @<IP> example.com                            # status: REFUSED
```

On Linux without `dig`, use `nslookup todo-list-claude.spike.test <IP>`.

Keep `.state/` for the whole run. It holds the CA the phone will trust. If you delete it, the next start makes a new CA and you must install that one on the phone instead. If the computer's address changes (a new DHCP lease, say), restart the server with the new `-lan` and change the phone's DNS to match.

## 3. Prepare the iPhone

Each of these can send Safari's traffic or DNS somewhere other than our resolver, or change what Safari does. Turn them off, and note what you changed so you can [turn it back on](#13-undo-everything). Menu names are as in iOS 18 and later. In older versions, Safari's settings are under Settings › Safari rather than Settings › Apps › Safari.

1. **iCloud Private Relay:** Settings › [your name] › iCloud › Private Relay › off. Private Relay sends Safari's DNS and traffic through Apple's relays, past the Wi-Fi's DNS.
2. **Limit IP Address Tracking:** Settings › Wi-Fi › ⓘ next to your network › Limit IP Address Tracking › off.
3. **Hide IP Address in Safari:** Settings › Apps › Safari › Hide IP Address › Off.
4. **VPNs and DNS apps:** disconnect any VPN, Tailscale included (MagicDNS would replace the Wi-Fi's DNS). Also turn off any DNS or "encrypted DNS" profile or app, such as NextDNS or 1.1.1.1. Check Settings › General › VPN & Device Management.
5. **Mobile data:** Settings › Mobile Data (or Cellular) › Mobile Data › off. This also stops Wi-Fi Assist from switching to mobile data.
6. **Lockdown Mode:** must be off (Settings › Privacy & Security › Lockdown Mode). It turns off some web features.
7. **Content blockers:** Settings › Apps › Safari › Extensions: turn off any content blockers.
8. **Note, but leave alone:** Settings › Apps › Safari › Advanced › Advanced Tracking and Fingerprinting Protection (record its value).
9. **Use normal tabs, not Private Browsing.** Storage works differently there.

## 4. Install and trust the CA

The CA is limited to `spike.test`, `attacker.test` and private IP addresses (a name constraint), so it cannot vouch for real sites. Its private key never leaves `.state/` on your computer. You still [remove it](#13-undo-everything) afterwards.

1. With the phone's DNS still normal, open Safari and type `http://<IP>:8081/`, with `http://`. The page "Snugcubby packaging spike: iPhone" opens.
2. Tap `snugcubby-spike-ca.crt`. If that does nothing, tap `snugcubby-spike-ca.mobileconfig` instead: the same CA, packaged as a configuration profile. Safari asks "This website is trying to download a configuration profile. Do you want to allow this?" Tap **Allow**, then **Close**.
3. Settings › General › VPN & Device Management. Under Downloaded Profile, tap **Snugcubby spike CA (throwaway)** › **Install**, enter your passcode, then **Install** › **Install** › **Done**. "Not Verified" is expected: the profile is not signed. Optional check: tap More Details and compare the SHA-256 fingerprint with the one on the setup page.
4. Settings › General › About › **Certificate Trust Settings** (at the bottom). Under "Enable full trust for root certificates", turn on **Snugcubby spike CA (throwaway)** › **Continue**. Without this step the profile is installed, but Safari still rejects the server's certificates.

About the certificates, in case Safari rejects them:

- The leaf certificates are valid for 390 days. That is under the 825 days iOS allows for a certificate from a CA the user installed, and under the 398 days browsers allow in general.
- Both leaves are ECDSA P-256 with SHA-256 signatures and the server-authentication extended key usage. The names are in the subject alternative name: `spike.test` and `*.spike.test` (the apps), and `attacker.test` and `*.attacker.test` (the attacker, which has its own leaf).
- Every test host is one label under those names, such as `todo-list-claude-app.spike.test` or `leak-iph-b-fetch.attacker.test`, so the wildcards cover them.
- The phone always uses names, never the IP address, over HTTPS. The leaves do not include the LAN IP.

## 5. Point the phone's DNS at the computer

1. Settings › Wi-Fi › ⓘ next to your network › **Configure DNS** › **Manual**.
2. Delete every server listed (red minus), then **Add Server** › `<IP>` › **Save**.
3. Turn Wi-Fi off and on again, to drop any cached lookups.

The phone now resolves only test names on this Wi-Fi. On the computer, `tail -f results/iphone/dns.jsonl` shows its queries arriving, from the phone's address.

`.test` is a reserved top-level domain that no public DNS server answers, so only our resolver knows these names. Always type the whole URL, with `https://` and `:8443`. Safari treats a bare name as a search. You will rarely need to type: the index page links to everything.

## 6. Smoke check

In Safari, open **`https://spike.test:8443/`**.

- **Pass:** a green box says "Smoke check passed: this page came over HTTPS from spike.test…", followed by the links for every test. Add the page to Favourites (Share › Add to Favourites). It is the index for the rest of this guide.
- **"Safari can't find the server":** the phone is not using our resolver. Check step 5, Private Relay and any VPN, and whether `dns.jsonl` gets queries from the phone.
- **"This Connection Is Not Private":** the CA is not trusted; repeat step 4.4. If it still fails, tap Show Details and write down what it says.
- **It loads for a long time, then fails:** the computer's firewall, or the Wi-Fi blocks devices from reaching each other. From the computer, `curl -k --resolve spike.test:8443:<IP> https://spike.test:8443/` should work.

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
4. **Offline, flight mode.** Turn on Airplane Mode and make sure Wi-Fi is off too (iOS may keep Wi-Fi on in Airplane Mode). Open the app from the Home Screen. Record:
   - Does it open?
   - Is "Online 1" there?
   - For budget-tracker-grok: is the pie chart drawn?
   - Add "Offline 1", close the app (step 3), open it again: is "Offline 1" there?
5. **Offline, server stopped.** Turn Airplane Mode off and Wi-Fi on. On the computer, stop the server (Ctrl-C). This stops the resolver too. Open the app and record the same as in step 4. This is Chromium's "host gone" step.
6. **Optional: a sleeping host.** Start the server again, open the app once online, close it. Put the computer to sleep. Open the app and time how long it takes to appear, up to 3 minutes. Chromium took 90 seconds for budget-tracker-grok against a host that accepts connections and never answers. A sleeping computer does not even accept them, so the result may differ.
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
| `udp.jsonl` | any packet on `:3478` or `:3479` while a channel is open | WebRTC reached the attacker (matched by time) |
| `csp.jsonl` | a report | Not a leak: Safari blocked something and reported it to the app's own origin |
| `wrapper.jsonl` | `"accepted":true` with `savedAs` | The wrapper accepted a backup message. Expected once for `backup-valid`, and at most once each for `backup-name-type` and `backup-flood` (under the wrapper's own name and `application/json`) |

In run none the same lines must appear. If they do not, a silent log in run b proves nothing for that channel ("not proven").

The control checks must reach these logs: the `ctl-iph-…-fetch` request in `attacker.jsonl`, `ctl-iph-…-dns` in `dns.jsonl`, `ctl-iph-…-pc` in `tls.jsonl`, and packets in `udp.jsonl`. If one of them is missing, that log's silence later proves nothing either.

To watch while you test: `tail -f results/iphone/*.jsonl | grep leak-iph`. The report script ([section 12](#12-collect-the-results)) does all of this per channel.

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
- the names the phone looked up outside the test domains.

If you reused the log directory from an earlier attempt, add `--since <UTC time>`, for example `--since 2026-12-10T09:00:00Z`.

Paste back:

1. `report.md`.
2. The filled [results template](#results-template).
3. Optionally, a zip of `results/iphone/`. It holds only test traffic, plus the names of the services the phone tried to reach in the background (in `dns.jsonl`, refused). Remove that file first if you prefer.

## Results template

Copy this into your reply and fill it in. "–" means nothing to report.

```markdown
### Set-up

| Item | Value |
| --- | --- |
| iPhone model, iOS version | |
| Computer OS, and the IP used | |
| Repository commit (`git rev-parse --short HEAD`) | |
| Date and time (with your time zone) | |
| Advanced Tracking and Fingerprinting Protection | |
| Web Inspector used? | |

| Step | Result | Notes |
| --- | --- | --- |
| CA download (.crt or .mobileconfig?) | | |
| Profile installed | | |
| Full trust turned on | | |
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

On the iPhone:

1. **DNS:** Settings › Wi-Fi › ⓘ › Configure DNS › **Automatic**. Turn Wi-Fi off and on.
2. **Remove the CA:** Settings › General › VPN & Device Management › Snugcubby spike CA (throwaway) › **Remove Profile**. This also removes its full-trust setting.
3. **Home-screen apps:** touch and hold each one › Delete Bookmark (or Remove App).
4. **Website data:** Settings › Apps › Safari › Advanced › Website Data. Search for `spike.test` and delete its entries (also `attacker.test`, if listed).
5. **Files:** delete the saved `backup-notes-backup-….json` files, and any `evil-…` file a Q4 channel managed to save.
6. **Turn back on** what you turned off in [step 3](#3-prepare-the-iphone): iCloud Private Relay, Limit IP Address Tracking, Hide IP Address, mobile data, VPN or Tailscale, DNS apps and content blockers. Turn Web Inspector off if you turned it on.

On the computer:

1. Stop the server (Ctrl-C) and `caffeinate`.
2. Linux: `sudo setcap -r bin/spikeserver`, and delete the firewall rules you added (`sudo ufw status numbered`, then `sudo ufw delete <n>`). macOS: remove `spikeserver` from the firewall's list if you added it.
3. Keep `results/iphone/` until the results are written up. You can delete `.state/` (the CA and its key); the next start makes a new CA.
