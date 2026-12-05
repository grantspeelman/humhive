# Packaging spike code

Throwaway code for the [packaging spike](../../docs/spikes/packaging.md): a Go server that serves apps the planned way plus an "attacker", and Node scripts that drive Chromium through Playwright. It is outside the coverage rule and not reused in the store.

## What is here

| Path | What it does |
| --- | --- |
| `main.go`, `apps.go` | HTTPS server for every `*.spike.test` host on one port: wrapper pages, app documents, manifest, icons, service workers, CSP reports |
| `attacker.go` | `attacker.spike.test` and `*.attacker.spike.test` (HTTPS, and plain HTTP on `:8080`): logs every request. UDP listeners on `:3478` (STUN, answers binding requests) and `:8443` (QUIC) log every packet |
| `dns.go` | Resolver that answers `*.spike.test` and refuses everything else, logging every query: plain DNS (`-dns-addr`) and DNS over HTTPS at `https://127.0.0.1:8443/dns-query` |
| `certs.go` | Makes a CA (limited to `spike.test` and private IPs) and a leaf certificate on first start, kept in `.state/` |
| `static/` | Wrapper script (service worker registration and backup bridge), service workers, attacker pages |
| `scripts/harness.js` | Shared by the browser scripts: starts the server, sends Chromium's DNS to our resolver, launches Chromium, reads the logs |
| `scripts/q4.js` | Question 4: runs the malicious app channel by channel in each setup and writes a results table |

The malicious app is a fixture: [`testdata/malicious/malicious.html`](../../testdata/malicious/malicious.html).

## Hosts and URLs

Each `<app>.html` in the `-apps` directories becomes an app (default: `../../testdata/malicious`). With the default port 8443:

- `https://<app>.spike.test:8443/?setup=b` – the wrapper, setup (b): frame on `https://<app>-app.spike.test:8443/` with `sandbox="allow-scripts allow-same-origin"`.
- `https://<app>.spike.test:8443/?setup=a` – the wrapper, setup (a): frame at `/app/` on the wrapper's host with `sandbox="allow-scripts"` (opaque origin).
- Add `&tokens=forms`, `&tokens=modals` or `&tokens=forms,modals` for the token variants. No other token can be added.
- `https://<app>-app.spike.test:8443/?setup=none` – the app document at top level with no sandbox and no CSP: the control.
- Add `&harden=webrtc-block`, `&harden=dns-prefetch-off` or both to try two mitigations that are not in the plan: CSP `webrtc 'block'` on the app document, and `X-DNS-Prefetch-Control: off`.
- Any other query parameters are passed on to the app document.

Headers are the plan's, word for word (`appCSP` and `wrapperCSP` in `apps.go`), with `Origin-Agent-Cluster: ?1` on both and `Referrer-Policy: no-referrer` on the wrapper. The wrapper injects the manifest, `apple-touch-icon`, `theme-color` and `/sw.js`; in setup (b) the app document gets one injected script that registers `/app-sw.js` on the frame origin. Both service workers are network first, falling back to the cache. Placeholder: `short_name` is the title cut to 12 characters, and the icons are plain squares in the theme colour.

Logs are JSON lines in `-logdir`: `attacker`, `tls` (SNI of every handshake), `dns`, `udp`, `csp`, `wrapper` (every message the wrapper gets and what it did), `requests` (everything else).

## Run the server by hand

```sh
cd spikes/packaging
go run . -apps ../../testdata/malicious,../../testdata/sample-apps -logdir results/manual
```

Chromium needs: `--ignore-certificate-errors-spki-list=$(cat .state/spki.txt)` (unlike Playwright's `ignoreHTTPSErrors`, this also lets service workers register), `--no-proxy-server` if a proxy is set in the environment, and a way to resolve `*.spike.test`: either `--host-resolver-rules="MAP *.spike.test 127.0.0.1"` (simple, but then lookups that only resolve, such as dns-prefetch, never show up anywhere) or our resolver, as the scripts do. For a phone, run with `-dns-addr :53 -dns-answer <this machine's LAN IP>`, point the phone's DNS at this machine and install `.state/ca.pem` (the resolver refuses non-`spike.test` names, so the phone has no other internet while it uses it).

## Run question 4

As root (the script makes a private mount namespace so Chromium's `/etc/resolv.conf` points at our resolver on `127.0.0.1:53`; nothing outside the script changes):

```sh
cd spikes/packaging
node scripts/q4.js                                   # all runs, about 20 minutes
node scripts/q4.js --runs none,b --channels fetch,webrtc   # a subset
node scripts/q4.js --runs none,b-hardened                  # the two mitigations
```

Runs: `none` (control), `a`, `b`, `b-forms-modals`, `a-forms-modals` (the default set) and `b-hardened`. A channel only counts as blocked if the control run saw it; the script also checks, before each run, that a request from an attacker page outside the sandbox reaches the HTTP, DNS, TLS, UDP and net logs.

It writes `results/q4-<time>/results.md` (the table and evidence), `results.json`, the logs and one Chromium net log per run. Needs Go, Node with `playwright` and its Chromium; it uses Playwright's full Chromium (`channel: 'chromium'`) with a persistent profile, because Chromium skips dns-prefetch and preconnect in Playwright's default incognito-like contexts.

## Extending for questions 2 and 3

- Serve the sample apps with `-apps ../../testdata/sample-apps` (treat them as untrusted; they are only fixtures).
- `scripts/harness.js` has the server start-up, browser launch, URL helpers and log readers; a Q2 or Q3 script can reuse them as `q4.js` does.
- Vendored files would sit next to the app document: under `/app/` in setup (a), at the root of the frame host in (b). Neither host serves anything else yet.
