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
| `certs.go` | Makes a CA (limited to `spike.test`, `attacker.test` and private IPs) and two leaf certificates, one for the apps and one for the attacker, so Chromium cannot reuse an app connection for the attacker. Kept in `.state/`; made again if the names change |
| `static/` | Wrapper script (service worker registration and backup bridge), service workers, attacker pages |
| `scripts/harness.js` | Shared by the browser scripts: starts the server, sends Chromium's DNS to our resolver, launches Chromium, reads the logs |
| `scripts/q4.js` | Question 4: runs the malicious app channel by channel in each setup and writes a results table |
| `scripts/vendor.js` | The packager's fetch step: fetches each approved library into `.vendor/` (git-ignored) and writes `.vendor/manifest.json`. Always takes the file from the npm tarball (checked against the registry's sha512), never the CDN, and refuses it without a matching pin. A cached copy is reused only if it still matches the current pins |
| `scripts/q2.js`, `scripts/q2-apps.js` | Question 2: runs every sample app's own smoke check (`q2-apps.js`, one per fixture) in each run, checks storage isolation, and writes a results table |

The malicious app is a fixture: [`testdata/malicious/malicious.html`](../../testdata/malicious/malicious.html).

## Hosts and URLs

Each `<app>.html` in the `-apps` directories becomes an app (default: `../../testdata/malicious`). By default everything listens on 127.0.0.1 only (`-https-addr 127.0.0.1:8443`, `-http-addr 127.0.0.1:8080`, `-udp-addrs 127.0.0.1:3478,127.0.0.1:3479,127.0.0.1:8443`). With the default port 8443:

- `https://<app>.spike.test:8443/?setup=b` – the wrapper, setup (b): frame on `https://<app>-app.spike.test:8443/` with `sandbox="allow-scripts allow-same-origin"`.
- `https://<app>.spike.test:8443/?setup=a` – the wrapper, setup (a): frame at `/app/` on the wrapper's host with `sandbox="allow-scripts"` (opaque origin).
- Add `&tokens=forms`, `&tokens=modals` or `&tokens=forms,modals` for the token variants. No other token can be added.
- `https://<app>-app.spike.test:8443/?setup=none` – the app document at top level with no sandbox and no CSP: the control.
- Add `&harden=webrtc-block`, `&harden=dns-prefetch-off` or both to try two mitigations that are not in the plan: CSP `webrtc 'block'` on the app document, and `X-DNS-Prefetch-Control: off`.
- Add `&pack=off` to serve the downloaded document unpackaged (library URLs not rewritten).
- Add `&csp=report-only` to send the app CSP as `Content-Security-Policy-Report-Only` (library discovery), or `&csp=hash` to replace `'unsafe-inline'` in `script-src` with the hashes of the served document's inline scripts (computed at serve time, after CRLF is turned into LF as the HTML parser does).
- Vendored libraries are served next to the app document, only for apps that use them: `/app/__vendor/<package>@<version>/<file>` in setup (a), `/__vendor/...` on the frame host in (b). Content type from the file's extension, `nosniff` and `Cross-Origin-Resource-Policy: same-site`; in (a) also `Access-Control-Allow-Origin: *`, because the `crossorigin` fetch from the opaque origin is cross-origin. An `integrity` the app gave itself is replaced, and noted in the `packager` log (flagged if it does not match the copy).
- Any other query parameters are passed on to the app document.

Headers are the plan's, word for word (`appCSP` and `wrapperCSP` in `apps.go`), with `Origin-Agent-Cluster: ?1` on both and `Referrer-Policy: no-referrer` on the wrapper. The wrapper injects the manifest, `apple-touch-icon`, `theme-color` and `/sw.js`; in setup (b) the app document gets one injected script that registers `/app-sw.js` on the frame origin. Both service workers are network first, falling back to the cache. The manifest's `start_url` keeps the setup the app was installed from (`/?setup=a` or `/?setup=b`); Q3 should check that an installed app opens the intended setup. Placeholders: `short_name` is the title cut to 12 characters, and the icons are plain squares in the theme colour.

Logs are JSON lines in `-logdir`: `attacker`, `tls` (SNI of every handshake), `dns`, `udp`, `csp`, `wrapper` (every message the wrapper gets and what it did), `requests` (everything else).

## Run the server by hand

```sh
cd spikes/packaging
go run . -apps ../../testdata/malicious,../../testdata/sample-apps -logdir results/manual
```

Approved libraries are rewritten only if `.vendor/` has them (`-vendor`); run `node scripts/vendor.js` first to fetch them.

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

## Extending for question 3

- `scripts/harness.js` has the server start-up, browser launch, URL helpers and log readers; `q2.js` and `q4.js` show how to use them, and `q2-apps.js` has a smoke check per sample app that a Q3 offline check could reuse after reloading with the network off.
- Vendored files are served under the app document's path (see above). The frame's service worker in (b) registers during the first load, after the library has already loaded, and is network first with only `/` precached, so it caches the library only when it next fetches it (normally the second visit). Q3 should precache the vendored files.
