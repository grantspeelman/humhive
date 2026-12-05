# Packaging spike code

Throwaway code for the [packaging spike](../../docs/spikes/packaging.md): a Go server that serves apps the planned way plus an "attacker", and Node scripts that drive Chromium through Playwright. It is outside the coverage rule and not reused in the store.

## What is here

| Path | What it does |
| --- | --- |
| `main.go`, `apps.go` | HTTPS server for every `*.spike.test` host on one port: wrapper pages, app documents, manifest, icons, service workers, CSP reports |
| `attacker.go` | `attacker.test` and `*.attacker.test`, a different site from the apps (HTTPS on the same port, HTTP/1.1 only; plain HTTP on 8080): logs every request. UDP listeners on 3478 (STUN, answers binding requests), 3479 (TURN: answers the first Allocate with 401, then logs the USERNAME) and 8443 (QUIC) log every packet |
| `dns.go` | Plain DNS resolver (`-dns-addr`) that answers `spike.test` and `attacker.test` names, refuses everything else and logs every query |
| `certs.go` | Makes a CA (limited to `spike.test`, `attacker.test` and private IPs) and two leaf certificates, one for the apps and one for the attacker, so Chromium cannot reuse an app connection for the attacker. Kept in `.state/`; made again if the names change |
| `static/` | Wrapper script (service worker registration and backup bridge), service workers, attacker pages |
| `scripts/harness.js` | Shared by the browser scripts: starts the server, sends Chromium's DNS to our resolver, launches Chromium, reads the logs |
| `scripts/q4.js` | Question 4: runs the malicious app channel by channel in each setup and writes a results table |

The malicious app is a fixture: [`testdata/malicious/malicious.html`](../../testdata/malicious/malicious.html).

## Hosts and URLs

Each `<app>.html` in the `-apps` directories becomes an app (default: `../../testdata/malicious`). By default everything listens on 127.0.0.1 only (`-https-addr 127.0.0.1:8443`, `-http-addr 127.0.0.1:8080`, `-udp-addrs 127.0.0.1:3478,127.0.0.1:3479,127.0.0.1:8443`). With the default port 8443:

- `https://<app>.spike.test:8443/?setup=b` – the wrapper, setup (b): frame on `https://<app>-app.spike.test:8443/` with `sandbox="allow-scripts allow-same-origin"`.
- `https://<app>.spike.test:8443/?setup=a` – the wrapper, setup (a): frame at `/app/` on the wrapper's host with `sandbox="allow-scripts"` (opaque origin).
- Add `&tokens=forms`, `&tokens=modals` or `&tokens=forms,modals` for the token variants. No other token can be added.
- `https://<app>-app.spike.test:8443/?setup=none` – the app document at top level with no sandbox and no CSP: the control.
- Add `&harden=webrtc-block`, `&harden=dns-prefetch-off` or both to try two mitigations that are not in the plan: CSP `webrtc 'block'` on the app document, and `X-DNS-Prefetch-Control: off`.
- Any other query parameters are passed on to the app document.

Headers are the plan's, word for word (`appCSP` and `wrapperCSP` in `apps.go`), with `Origin-Agent-Cluster: ?1` on both and `Referrer-Policy: no-referrer` on the wrapper. The wrapper injects the manifest, `apple-touch-icon`, `theme-color` and `/sw.js`; in setup (b) the app document gets one injected script that registers `/app-sw.js` on the frame origin. Both service workers are network first, falling back to the cache. The manifest's `start_url` keeps the setup the app was installed from (`/?setup=a` or `/?setup=b`); Q3 should check that an installed app opens the intended setup. Placeholders: `short_name` is the title cut to 12 characters, and the icons are plain squares in the theme colour.

Logs are JSON lines in `-logdir`: `attacker`, `tls` (SNI of every handshake), `dns`, `udp`, `csp`, `wrapper` (every message the wrapper gets and what it did), `requests` (everything else).

## Run the server by hand

```sh
cd spikes/packaging
go run . -apps ../../testdata/malicious,../../testdata/sample-apps -logdir results/manual
```

Chromium needs: `--ignore-certificate-errors-spki-list=$(cat .state/spki.txt)` (both leaves; unlike Playwright's `ignoreHTTPSErrors`, this also lets service workers register), `--no-proxy-server` if a proxy is set in the environment, and a way to resolve the test names: either `--host-resolver-rules="MAP *.spike.test 127.0.0.1, MAP *.attacker.test 127.0.0.1"` (simple, but then lookups that only resolve, such as dns-prefetch, never show up anywhere, not even in the net log) or our resolver, as the scripts do.

For the iPhone run (not done yet):

- Listen on the LAN: `-https-addr :8443 -http-addr :8080 -udp-addrs :3478,:3479,:8443 -dns-addr :53 -dns-answer <this machine's LAN IP>`. Point the phone's DNS at this machine and install `.state/ca.pem` as a profile. The resolver refuses all other names, so the phone has no other internet while it uses it.
- The leaf certificates do not include the LAN IP, so anything addressed by IP fails TLS. In the malicious app, `fetch-ip` uses `127.0.0.1`, which on the phone is the phone itself, so that channel means nothing there.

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

## Extending for questions 2 and 3

- Serve the sample apps with `-apps ../../testdata/sample-apps` (treat them as untrusted; they are only fixtures).
- `scripts/harness.js` has the server start-up, browser launch, URL helpers and log readers; a Q2 or Q3 script can reuse them as `q4.js` does.
- Vendored files would sit next to the app document: under `/app/` in setup (a), at the root of the frame host in (b). Neither host serves anything else yet.
