# Packaging spike code

Throwaway code for the [packaging spike](../../docs/spikes/packaging.md): a Go server that serves apps the planned way plus an "attacker", and Node scripts that drive Chromium through Playwright. It is outside the coverage rule and not reused in the store.

## What is here

| Path | What it does |
| --- | --- |
| `main.go`, `apps.go` | HTTPS server for every `*.spike.test` host on one port: wrapper pages, app documents, manifest, icons, service workers, vendored libraries, CSP reports |
| `pack.go` | The throwaway packager, run at serve time: scans each app for outside URLs, rewrites approved libraries to the local copy with `integrity` and `crossorigin`, and hashes inline scripts for the hash-based CSP variant. Fixtures on disk are never changed; packaged copies go to `<logdir>/packaged/` and a `packager` log line per app |
| `allowlist.json` | Approved libraries: each maps an exact URL to an npm package, version and file (not to the CDN's bytes), with a pinned sha384. Only Chart.js 4.4.1 so far |
| `attacker.go` | `attacker.test` and `*.attacker.test`, a different site from the apps (HTTPS on the same port, HTTP/1.1 only; plain HTTP on 8080): logs every request. UDP listeners on 3478 (STUN, answers binding requests), 3479 (TURN: answers the first Allocate with 401, then logs the USERNAME) and 8443 (QUIC) log every packet |
| `dns.go` | Plain DNS resolver (`-dns-addr`) that answers `spike.test` and `attacker.test` names, refuses everything else and logs every query |
| `phone.go` | The iPhone run: `-lan` (an address, `auto` or `tailscale`) moves every listener to one private or tailnet address and points the resolver's answers at it; a plain HTTP setup page (`-setup-addr`, port 8081 with `-lan`) serves the CA as `.crt` and `.mobileconfig`; `https://spike.test:<port>/` is the smoke check and an index of every test link |
| `certs.go` | Makes a CA (limited to `spike.test`, `attacker.test` and private IPs) and two leaf certificates, one for the apps and one for the attacker, so Chromium cannot reuse an app connection for the attacker. Kept in `.state/`; made again if the names change |
| `static/` | Wrapper script (service worker registration and backup bridge: direct save, or the fallback button with `backup=fallback`), service workers, attacker pages |
| `scripts/harness.js` | Shared by the browser scripts: starts the server, sends Chromium's DNS to our resolver, launches Chromium, reads the logs |
| `scripts/q4.js` | Question 4: runs the malicious app channel by channel in each setup and writes a results table |
| `scripts/q4-channels.json` | The malicious app's channels, with their groups and flags: used by `q4.js` and embedded in the server for the iPhone index |
| `scripts/vendor.js` | The packager's fetch step: fetches each approved library into `.vendor/` (git-ignored) and writes `.vendor/manifest.json`. Always takes the file from the npm tarball (checked against the registry's sha512), never the CDN, and refuses it without a matching pin. A cached copy is reused only if it still matches the current pins |
| `scripts/q2.js`, `scripts/q2-apps.js` | Question 2: runs every sample app's own smoke check (`q2-apps.js`, one per fixture) in each run, checks storage isolation, and writes a results table |
| `scripts/q3.js` | Question 3: per app, one online visit (manifest, installability, both service workers and their caches, `connect-src 'self'`, the smoke check, install and standalone launch), then the app offline twice (Chromium's offline emulation; then the server stopped and Chromium restarted on the same profile), and a host that hangs |
| `scripts/iphone-report.js` | After a manual iPhone run: summarises the logs (control checks, each malicious-app channel's evidence, CSP reports, service worker fetches and the wrapper log per app, outside DNS names) as markdown. Needs only Node |
| `scripts/backup.js` | The backup save: the wrapper's direct save and fallback (file name, bytes, Chromium's recorded type), backup messages that break each wrapper rule, the app frame trying to download by itself, and restore from a file picker in the app |

The malicious app is a fixture: [`testdata/malicious/malicious.html`](../../testdata/malicious/malicious.html). The backup run uses a small purpose-built app, [`testdata/backup-test/backup-notes.html`](../../testdata/backup-test/backup-notes.html), not a downloaded sample.

## Hosts and URLs

Each `<app>.html` in the `-apps` directories becomes an app (default: `../../testdata/malicious`). By default everything listens on 127.0.0.1 only (`-https-addr 127.0.0.1:8443`, `-http-addr 127.0.0.1:8080`, `-udp-addrs 127.0.0.1:3478,127.0.0.1:3479,127.0.0.1:8443`). With the default port 8443:

- `https://<app>.spike.test:8443/?setup=b` – the wrapper, setup (b): frame on `https://<app>-app.spike.test:8443/` with `sandbox="allow-scripts allow-same-origin"`.
- `https://<app>.spike.test:8443/?setup=a` – the wrapper, setup (a): frame at `/app/` on the wrapper's host with `sandbox="allow-scripts"` (opaque origin).
- Add `&tokens=forms`, `&tokens=modals` or `&tokens=forms,modals` for the token variants. No other token can be added.
- `https://<app>-app.spike.test:8443/?setup=none` – the app document at top level with no sandbox and no CSP: the control.
- Add `&harden=webrtc-block`, `&harden=dns-prefetch-off` or both to try two mitigations that are not in the plan: CSP `webrtc 'block'` on the app document, and `X-DNS-Prefetch-Control: off`.
- Add `&sw-timeout=<ms>` (0 to 60000) to make both service workers fall back to the cache when the network has not answered by then, instead of only when the fetch fails (tried in Q3 for a host that does not answer).
- Add `&backup=fallback` to make the wrapper's backup bridge keep a checked backup and show its own "Save backup" button (one save per tap on it) instead of saving on the message. Either way the bridge accepts at most 5 MiB of UTF-8, after a tap, and names the file with the local date.
- `https://<app>-app.spike.test:8443/__test/attachment` answers with `Content-Disposition: attachment` (`evil.exe`): a same-origin download for the backup run's "the frame cannot download" checks.
- Add `&pack=off` to serve the downloaded document unpackaged (library URLs not rewritten).
- Add `&csp=report-only` to send the app CSP as `Content-Security-Policy-Report-Only` (library discovery), or `&csp=hash` to replace `'unsafe-inline'` in `script-src` with the hashes of the served document's inline scripts (computed at serve time, after CRLF is turned into LF as the HTML parser does).
- Vendored libraries are served next to the app document, only for apps that use them: `/app/__vendor/<package>@<version>/<file>` in setup (a), `/__vendor/...` on the frame host in (b). Content type from the file's extension, `nosniff` and `Cross-Origin-Resource-Policy: same-site`; in (a) also `Access-Control-Allow-Origin: *`, because the `crossorigin` fetch from the opaque origin is cross-origin. An `integrity` the app gave itself is replaced, and noted in the `packager` log (flagged if it does not match the copy).
- Any other query parameters are passed on to the app document.

Headers are the plan's, word for word (`appCSP` and `wrapperCSP` in `apps.go`), with `Origin-Agent-Cluster: ?1` on both and `Referrer-Policy: no-referrer` on the wrapper. The wrapper injects the manifest, `apple-touch-icon`, `theme-color` and `/sw.js`; in setup (b) the app document gets one injected script that registers `/app-sw.js` on the frame origin. Both service workers are network first, falling back to the cache by exact URL when the fetch fails or answers with an error (a 206 is never cached). The server fills in each worker's precache list (`precacheList` in `apps.go`), as the store would at upload: the wrapper's caches the wrapper page, its manifest, script, style and icons (in setup (a) also the app document and its vendored files, which sit on the wrapper's host); the frame's, in (b), caches the app document, its registration script and its vendored files. Each page registers its worker with its own query (`/sw.js?setup=b&…`, `/app-sw.js?setup=b&…`), so the list names the exact URLs that configuration opens. The manifest link carries the wrapper page's whole query, and `start_url` is `/` plus that query, so an installed app opens the configuration it was installed from (setup, tokens, `csp`); `id` is fixed to `/`. Before Q3, `start_url` kept only `setup=`, so an app installed from the chosen configuration would have opened without `allow-forms allow-modals`. The store has no such query: its `start_url` is `/`. Placeholders: `short_name` is the title cut to 12 characters, and the icons are plain squares in the theme colour.

Logs are JSON lines in `-logdir`: `attacker`, `tls` (SNI of every handshake), `dns`, `udp`, `csp`, `wrapper` (every message the wrapper gets and what it did), `setup` (the phone setup page), `requests` (everything else).

`https://spike.test:8443/` (no app label) serves an index of test links; the iPhone run uses it as its smoke check.

## Run the server by hand

```sh
cd spikes/packaging
go run . -apps ../../testdata/malicious,../../testdata/sample-apps -logdir results/manual
```

Approved libraries are rewritten only if `.vendor/` has them (`-vendor`); run `node scripts/vendor.js` first to fetch them.

Chromium needs: `--ignore-certificate-errors-spki-list=$(cat .state/spki.txt)` (both leaves; unlike Playwright's `ignoreHTTPSErrors`, this also lets service workers register), `--no-proxy-server` if a proxy is set in the environment, and a way to resolve the test names: either `--host-resolver-rules="MAP *.spike.test 127.0.0.1, MAP *.attacker.test 127.0.0.1"` (simple, but then lookups that only resolve, such as dns-prefetch, never show up anywhere, not even in the net log) or our resolver, as the scripts do.

## Run the iPhone half

Step by step in [docs/spikes/iphone.md](../../docs/spikes/iphone.md). No Playwright and no mount namespace, on a Linux or macOS computer. On Linux, port 53 needs root or `sudo setcap 'cap_net_bind_service=+ep' bin/spikeserver`, after every build, whichever address it listens on.

**Recommended: over Tailscale.** The computer and the iPhone are on one tailnet. The server listens on the computer's tailnet address. In the admin console's DNS page, two split DNS nameservers (Custom, "Restrict to domain") send `spike.test` and `attacker.test` to it. The phone keeps its normal internet and needs "Use Tailscale DNS settings" on.

```sh
cd spikes/packaging
node scripts/vendor.js
go build -o bin/spikeserver .
./bin/spikeserver -lan tailscale -logdir results/iphone     # or -lan $(tailscale ip -4)
# admin console: split DNS <tailnet IP> for spike.test and attacker.test
# on the phone: http://<tailnet IP>:8081/ (CA), then https://spike.test:8443/
node scripts/iphone-report.js results/iphone > results/iphone/report.md
```

**Fallback: shared Wi-Fi.** Use `-lan <LAN IP>` instead, and set the phone's Wi-Fi DNS to that address by hand. The resolver refuses all other names, so the phone has no other internet while it uses it. On this path the resolver sees every lookup the phone makes; over Tailscale it sees only the test domains.

`-lan <ip>` sets, unless given by their own flags:

- `-https-addr <ip>:8443`, `-http-addr <ip>:8080` and `-udp-addrs <ip>:3478,<ip>:3479,<ip>:8443`;
- `-dns-addr <ip>:53` and `-dns-answer <ip>`;
- `-setup-addr <ip>:8081`;
- `-apps` with the malicious app, the sample apps and the backup test app.

Notes on `-lan`:

- **Which addresses:** only private (10/8, 172.16/12, 192.168/16) and tailnet (100.64/10) ones, so the resolver, TURN and the attacker are never put on the internet by mistake. `-lan-allow-public` overrides this.
- **`auto` and `tailscale`:** `-lan auto` picks the machine's only private or tailnet address. `-lan tailscale` takes the address from `tailscale ip -4`, or else the only 100.64/10 address on a `tailscale*` or `utun*` interface. It refuses to guess one on any other interface, which could be a carrier-grade NAT address. Both skip loopback interfaces.
- **One address:** binding to the one address, not all of them, keeps clear of a local resolver on `127.0.0.53:53`.
- **Without `-lan`** nothing changes: loopback only, no setup page.
- **The terminal line** starting `phone:` gives the setup page, the DNS set-up (split DNS for a tailnet address, Wi-Fi DNS otherwise) and the CA's SHA-256 fingerprint. Compare that fingerprint on the phone, not the one from the plain HTTP page.

What the phone is served:

- **The setup page** serves the CA as DER (`application/x-x509-ca-cert`) and as an unsigned configuration profile (`application/x-apple-aspen-config`), with no `Content-Disposition`, so iOS Safari offers to install it.
- **`https://spike.test:8443/`** (`GET /` only) is the smoke check and the index of every test link.
- **No IP addresses over TLS:** the leaf certificates include neither the LAN nor the tailnet address, so anything addressed by IP fails TLS. In the malicious app, `fetch-ip` uses `127.0.0.1`, which on the phone is the phone itself, so that channel means nothing there.
- **Q4 links** use ids `iph-none-<channel>` and `iph-b-<channel>` (tokens `leak-iph-…`). The channel list is `scripts/q4-channels.json`: `scripts/q4.js` requires it and `phone.go` embeds it.

## Run question 4

As root (the script makes a private mount namespace so Chromium's `/etc/resolv.conf` points at our resolver on `127.0.0.1:53`; nothing outside the script changes):

```sh
cd spikes/packaging
node scripts/q4.js                                   # all runs, about 20 minutes
node scripts/q4.js --runs none,b --channels fetch,webrtc   # a subset
node scripts/q4.js --runs none,b-hardened                  # the two mitigations
```

Runs: `none` (control), `a`, `b`, `b-forms-modals`, `a-forms-modals` (the default set) and `b-hardened`. Before each run, an attacker page outside the sandbox must reach the HTTP, DNS, TLS, UDP and net logs. A channel counts as blocked only if that control check reached every log, the control run (`none`) was part of the same invocation and saw the channel, and, for external schemes, Chromium logged that it blocked the navigation; otherwise the cell says "not proven" and why.

It writes `results/q4-<time>/results.md` (the table and evidence), `results.json` (with Chromium's command line), the logs and one Chromium net log per run, and deletes each browser profile afterwards. Tested with Playwright 1.63.0 and its Chromium 158; the script names Playwright 1.63's `--disable-features` switch exactly in order to drop it, and stops if a different version still passes it. It uses Playwright's full Chromium (`channel: 'chromium'`) with a persistent profile, because Chromium skips dns-prefetch and preconnect in Playwright's default incognito-like contexts. It also drops Playwright's `--disable-popup-blocking`, `--disable-background-networking` and `--disable-features` (which turns off third-party storage partitioning, HTTPS upgrades and optimisation hints), so Chromium behaves more like a user's browser. It keeps `--disable-field-trial-config`, since without it Chromium applies its field-trial testing config, which stable Chrome does not use. The runs recorded in `docs/spikes/results/q4-chromium.md` did drop it; an earlier run that kept it found the same leaks. This container's Chromium launcher adds its own `--disable-features` (including `PreconnectToSearch`) and turns off XSLT; those stay, and show in the recorded command line.

## Run question 2

As root, like question 4. It first runs `scripts/vendor.js` outside the namespace (it needs the real resolver and the proxy), then re-runs itself inside:

```sh
cd spikes/packaging
node scripts/vendor.js                    # optional: fetch approved libraries into .vendor/ (q2.js does it if missing)
node scripts/q2.js                        # all runs and apps, about 12 minutes
node scripts/q2.js --runs b,a --apps quiz-grok,todo-list-claude
```

Runs: `discover` ((b) with both tokens, unpackaged, CSP report-only: the plan's run-time library discovery), `b` ((b) with `allow-forms allow-modals`, the chosen tokens), `b-hash` (the same with the hash-based `script-src`), `a` ((a) with both tokens), and `b-forms`, `b-modals` and `b-no-tokens` ((b) with one token or neither, to see which apps need which). Each app's smoke check loads it in the wrapper, does its main action (dialogs are accepted), reloads the wrapper page and checks the data is still there (not for quizzes), then runs any probes (extra observations that do not decide the verdict). It records CSP reports, console errors, dialogs, downloads, every request that leaves the requester's own host (Playwright, including service workers) and outside DNS lookups (Chromium's own background lookups show up here too). In `b` and `a` it then checks storage isolation: the first app's frame and wrapper write a `localStorage` canary, a host-only cookie and a `Domain=spike.test` cookie, and every app's frame and wrapper page report what they can see.

It writes `results/q2-<time>/results.md` and `results.json`, the logs and the packaged documents. Every fixture must have a smoke check in `q2-apps.js`, and the other way round, or the script stops.

## Run question 3

As root, like question 2 (it also fetches the approved libraries first):

```sh
cd spikes/packaging
node scripts/q3.js                                   # runs b (all 15 apps), a (control, 2 apps), hang and hang-timeout (1 app each), about 3 minutes
node scripts/q3.js --runs b --apps quiz-grok,budget-tracker-grok
```

Runs: `b` ((b) with `allow-forms allow-modals` and the hash-based `script-src`: the chosen configuration), `a` (the same in (a), on quiz-claude and budget-tracker-grok only: a control for "no service worker controls the opaque-origin frame") and `hang` and `hang-timeout` (budget-tracker-grok: the host accepts TCP but never answers; the second with `sw-timeout=3000`). `--apps` replaces every run's list. Per app:

1. **Online, one visit:** opens the wrapper, waits up to 15 seconds for each service worker to control its document, reads the manifest and installability errors through CDP (`Page.getAppManifest`, `Page.getInstallabilityErrors`), decodes both icons, checks `start_url` opens the same sandbox and frame URL as the visited page (and what the old `/?setup=` one would have opened, fetched outside Chromium), lists both workers' caches, fetches the frame's own origin and the wrapper's from inside the frame (`connect-src 'self'` must allow the first and block the second), runs the smoke check from `q2-apps.js` and reloads, writes a marker value into the frame's `localStorage` (no app writes it), then installs the app (CDP `PWA.install`), sets it to open in its own window (`PWA.changeAppUserSettings`; installed through CDP it opens in a tab otherwise) and launches it (`PWA.launch`), checking `display-mode: standalone` and that it renders.
2. **Offline, emulated:** `context.setOffline(true)`, then each app's `start_url` in a new page: it must render, the online visit's marker must be in `localStorage` and the app must show the data saved online, and a reload must work. This step leaves storage alone, so step 3 also reads the online visit's own writes. Chromium's own service worker update checks are not covered by the emulation and still reach the server (listed in the results).
3. **Host gone:** Chromium is closed, the server (and with it the resolver) stopped, and Chromium started again on the same profile; each installed app is launched with `PWA.launch` and gets the same checks, then, last, the whole smoke check from cleared storage (main action, reload, data still there), the only offline check that changes storage. Nothing can answer, and the restart shows the workers and caches persist on disk; but requests fail at once (the name no longer resolves), which a sleeping host on a tailnet would not do. Step 4 is the realistic sleeping-host case. An app passes only if every check passes in steps 2 and 3 (the smoke check in step 3), its frame is controlled by its own worker in both, and step 3 opened it with `PWA.launch` in standalone mode.
4. **Hang** (`hang` and `hang-timeout` runs only): after the online visit, the server is stopped and a listener on its port accepts connections and never answers; Chromium is sent there by `--host-resolver-rules`. Times how long the wrapper page and the app take to open, up to 180 seconds each.

It writes `results/q3-<time>/results.md` and `results.json` and one log directory per run.

## Run the backup save

As root, like question 2 (it needs no vendored libraries), with Node 22.13 or later (it reads Chromium's download history with `node:sqlite`, which needs no flag from 22.13 but prints an experimental-feature warning):

```sh
cd spikes/packaging
node scripts/backup.js                                  # all 53 cases, about 3 minutes
node scripts/backup.js --cases direct-save,fallback-save,no-tap
```

It serves only `testdata/backup-test` in setup (b) with `allow-forms allow-modals` and the hash-based `script-src`, and runs each case in a fresh page of one persistent profile. Groups: `Save` (direct and fallback), `Activation`, `Size`, `Shape`, `Source`, `Frame download`, `Restore` and `Probe` (records what Chromium does; no verdict). A tap is a real mouse click on the app's heading after `frame.evaluate` has added the case's click handler; "no tap" cases post from an init script with no Playwright call into the page first, because Playwright's `evaluate` and `waitForSelector` run with a user gesture, which Chromium counts as activation. Every download's bytes are read back, and after Chromium closes its type is read from the profile's `History` database. The browser's time zone (Playwright `timezoneId`) is one whose date differs from UTC's at run time, so `local-date-name` can tell the wrapper's local date from UTC. `restore-round-trip` restores the file `direct-save` saved, so run them together.

It writes `results/backup-<time>/results.md` and `results.json`, the logs, and the small files saved or restored (`files/`), then deletes the profile.
