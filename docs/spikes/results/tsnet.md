# tsnet: under test and on a real tailnet

Spike result · 13 Dec 2026 · Spike S3 of the [first workflow plan](../../../plans/first-workflow-skeleton.md). The tests ran in the cloud container; the real-tailnet checks ran by hand on the Linux laptop. No code is kept

## Answer

- **tsnet works against `testcontrol` inside `go test` (A3 confirmed).** Two in-process nodes join a fake tailnet, and one fetches a page over HTTPS from the other, in under 0.2 s. No outside network is needed, only the Go module proxy to download modules. **An adapter sketch reached 100% of statements, and every error branch is reachable, so no exception to D7 looks needed** for S4's thin adapter. Branch coverage is measured with gobco (S1 chose it, D16) when S4 builds the adapter. The adapter has to be built this way:
  - the certificate function is injected (`GetCertificate`), so tests use a self-signed certificate and never reach Let's Encrypt;
  - it listens with `Server.Listen` and wraps that in `tls.NewListener`, rather than using `ListenTLS`;
  - it calls `LocalClient()` before `Up()`, so a start failure shows up there and every error branch can be reached in a test.
- **On the real tailnet, HTTPS certificates are on (A1 confirmed).** First run prints a login link; clicking it was easy, with nothing else to approve. The first certificate took **36.6 s**. A restart with the same state directory needs no login: up in 548 ms, certificate from cache in 591 ms. The login link goes to the standard logger by default, so S4 must make sure it reaches stderr.
- **Network allowlist:** tests need only the Go module proxy (`proxy.golang.org`, `sum.golang.org`), which S1 already adds to the dev sandbox. For this cloud environment, no allowlist change is proposed, for the same reason. Running a real tailnet node in the dev sandbox is not recommended; the real-tailnet checks stay on the host, as A2 already allows.

## What was tested

| Item | Value |
| --- | --- |
| Date | 13 Dec 2026 |
| tsnet | `tailscale.com` v1.106.5 |
| Go | 1.27.4. `tailscale.com` v1.106.5 needs Go 1.27.4 or later; `mise.toml` pins 1.27.4, so it fits. Tailscale raises its minimum Go often, so upgrading `tailscale.com` can force a Go upgrade |
| Part 1 | Throwaway Go tests in the cloud container, against `testcontrol` |
| Part 2 | A throwaway program on the user's Linux laptop, on the real tailnet |
| Part 3 | The network rules of this cloud environment and of the dev sandbox |

## Part 1: tsnet against testcontrol in go test

### Setup

The same as tsnet's own tests (`startControl` in `tsnet/tsnet_test.go`):

- `integration.RunDERPAndSTUN` starts an in-process DERP and STUN server on `127.0.0.1`.
- A `testcontrol.Server`, behind `httptest`, with that DERP map, `DNSConfig{Proxied: true}` and `MagicDNSDomain: "tail-test.ts.net"`.
- `netns.SetEnabled(false)`.
- Each node is a `tsnet.Server` with `Dir: t.TempDir()`, the test `ControlURL`, a `Hostname`, `Store: new(mem.Store)` and `Ephemeral: true`.

All the packages (`tstest/integration`, `tstest/integration/testcontrol`, `ipn/store/mem`, `net/netns`, `tailcfg`, `types/logger`) can be imported from outside the tailscale module.

### Results

All tests pass, also with `-race -count=5`.

- **Serving:** node `humhive` is up in under 50 ms. A second node, `phone`, dials humhive's tailnet address with `phone.Dial` and does an HTTPS GET with `Host` set to `humhive.tail-test.ts.net`. The whole test takes under 0.2 s. There is no MagicDNS resolver in tests, so the client dials the tailnet address and sets SNI and `Host` to the `ts.net` name.
- **Cert domains:** under `testcontrol`, `CertDomains` is `[<hostname>.<MagicDNSDomain>]`. With `MagicDNSDomain` empty, `CertDomains` is empty, which simulates "HTTPS certificates off".
- **Certificates:** tsnet's own tests fake certificates through an unexported field (`s.lb`), which code outside package tsnet can't use. The real certificate path (`LocalClient().CertPair`, or `ListenTLS` on a handshake) tries real ACME even under `testcontrol`: the test tried to reach `acme-v02.api.letsencrypt.org`, which the proxy blocked here. So tests must never take the real certificate path.
- **The design that works:** the adapter listens with `Server.Listen("tcp", ":443")` and `tls.NewListener`, with an injectable `GetCertificate`. Production passes `LocalClient().GetCertificate`; tests pass a self-signed certificate for `humhive.tail-test.ts.net` and trust it in the client. `ListenTLS` isn't used. `ListenTLS` also refuses to start when MagicDNS or `CertDomains` are missing; since the adapter doesn't use it, the adapter needs its own check for an empty `CertDomains`.
- **Coverage:** an adapter sketch of about 30 lines reached 100% of statements. Its shape:

  ```go
  lc, err := t.Server.LocalClient() // starts the server, so a start failure surfaces here
  st, err := t.Server.Up(ctx)
  getCert := t.GetCert              // nil means lc.GetCertificate
  ln, err := t.Server.Listen("tcp", ":443")
  tln := tls.NewListener(ln, &tls.Config{GetCertificate: getCert})
  go http.Serve(tln, h)
  ```

  Every error branch was reached:
  - start or `LocalClient` failure: `Dir` is a file, with a file store;
  - `Up` failure: a cancelled context;
  - `Listen` failure: `:443` already taken on the node.

  Calling `LocalClient()` before `Up()` is the trick. Called after a successful `Up`, its error branch can't be reached. Choosing the production certificate function needs no network; ACME only runs on a TLS handshake. Branch coverage wasn't measured with a tool here; S1 has since chosen gobco (D16), and S4 measures it. By hand:
  - the three error branches (start or `LocalClient`, `Up`, `Listen`) were each run both ways;
  - `getCert == nil` was run both ways: the serving test injects a certificate, the others don't;
  - `len(st.CertDomains) > 0` was only run true by the adapter tests. A separate test showed that `MagicDNSDomain` set to `""` gives an empty `CertDomains`, so the false side can be tested.
- **Login under test:** with `testcontrol`'s `RequireAuth = true`, control returns a login link. tsnet logs "To start this tsnet server, restart with TS_AUTHKEY set, or go to: …" through `UserLogf`, the test calls `control.CompleteAuth` with the link, and `Up` returns. That took about 5 s, because tsnet only checks for the link every 5 s. The backend log (`Logf`) has "control: AuthURL is …" at once.
- **Gotcha:** `mem.Store` only works with ephemeral nodes ("tsnet: in-memory store is only supported for Ephemeral nodes").
- **Cost:** `tailscale.com` pulls in about 130 modules (262 lines of `go.sum`; 674 in the full module graph), about 600 packages in the test build and a 44 MB test binary. A cold build and test with an empty build cache took about 2 minutes (7 minutes of CPU). Warm runs of the whole suite take about 6 s.

## Part 2: a real tailnet

A throwaway program on the laptop: a `tsnet.Server` with hostname `humhive-spike` and its state in `~/.local/state/humhive-spike/tsnet`. It brings the node up, prints `CertDomains`, fetches the certificate with `LocalClient().CertPair`, then serves a hello page with `ListenTLS` on `:443`.

- **First run:** the login link appeared at once in the backend log, and every 5 s through `UserLogf` ("To start this tsnet server, restart with TS_AUTHKEY set, or go to: …"). By default tsnet sends that line to `log.Printf`.
- **Login:** the user opened the link and added the machine. It was "really easy", with nothing else to approve. `Up` returned 3 min 29 s after start; that was the user's time to get to the link.
- **HTTPS certificates:** MagicDNS is on, and `CertDomains` was `[humhive-spike.<tailnet>.ts.net]`, so **HTTPS certificates are on** for the tailnet. A1 is confirmed.
- **First certificate** (Let's Encrypt, through Tailscale's DNS-01): **36.6 s**.
- **Opening it:** `curl -sS https://humhive-spike.<tailnet>.ts.net/` on the laptop, through its own Tailscale app, worked without `-k`. A second tailnet device, presumably the iPhone, also loaded the page (the server saw a request from a second tailnet address, with a favicon fetch).
- **Restart** with the same state directory: no login, `Up` in 548 ms, certificate from cache in 591 ms. The state and the cached certificate live in the state directory.
- **Cleanup:** the user removes the machine in the Tailscale admin console and deletes the state directory.
- **Not checked:** node key expiry, and auth keys (`TS_AUTHKEY`) as an alternative to the login link.

## Part 3: the network allowlist

- **This cloud environment:** the Go module proxy (`proxy.golang.org`, `sum.golang.org`) works. Real-tailnet traffic is refused: `controlplane.tailscale.com:443` and `log.tailscale.com:443` (403 from the proxy), and `acme-v02.api.letsencrypt.org:443`. tsnet does honour `HTTPS_PROXY`. No change is proposed: the tests need only the module proxy, and the real-tailnet checks run on the host.
- **Dev sandbox** (`.sandbox/humhive/humhive.yaml`): tests need only `proxy.golang.org:443` and `sum.golang.org:443`, which S1 already adds. Running a real tailnet node in the sandbox is not recommended. It would need:
  - `controlplane.tailscale.com`;
  - `log.tailscale.com`, unless the log upload is off. Setting `TS_NO_LOGS_NO_SUPPORT=true` doesn't turn it off for tsnet, which starts its log uploader regardless; S4 turns the upload off in code (D26 in the plan);
  - the DERP relays (`derpN.tailscale.com`, many hosts, from the DERP map);
  - `acme-v02.api.letsencrypt.org`, since the node itself makes the ACME request;
  - UDP (STUN on 3478, WireGuard), which an HTTPS allowlist can't express, so it would be relay-only at best.

  This wasn't tried in the sandbox. S4's real-tailnet checks (the `curl` and the iPhone) stay on the host, as A2 already allows.

## What it means for S4

- **Inject the certificate function.** Use `Server.Listen` and `tls.NewListener` with a `GetCertificate` that production sets to `LocalClient().GetCertificate` and tests set to a self-signed certificate. Don't use `ListenTLS`.
- **Never reach Let's Encrypt in tests.** Any call to the real certificate path under `testcontrol` tries real ACME.
- **Give a clear error when `CertDomains` is empty**, such as "turn on HTTPS certificates in the Tailscale admin console". Test it with `MagicDNSDomain` set to `""`.
- **Call `LocalClient()` before `Up()`,** so every error branch can be tested.
- **Put the `testcontrol` tests in the adapter's own package.** gobco (D16) counts only a package's own tests, so the adapter's branches only count if its tests live next to it.
- **Don't block startup on the first certificate.** It took 36.6 s on the real tailnet (one run). Fetch it in the background, or say what's happening; otherwise the first HTTPS request waits that long.
- **Send the login link to stderr** (and, from S8, the service log and the store page). Rather than scrape tsnet's log, watch for the link through the `LocalClient` (`Status().AuthURL` or the IPN bus); this wasn't tried in the spike.
- **`mem.Store` needs `Ephemeral: true`** in tests. Production uses the state directory at `$XDG_STATE_HOME/humhive/tsnet/`, which also caches the certificate.
- **Cache the Go build cache in CI.** A cold build takes about 2 minutes; a warm run about 6 s.
- **Watch the Go version:** upgrading `tailscale.com` can force a Go upgrade in `mise.toml`.
- **Later, key expiry:** Tailscale's default node key expiry (180 days) would log the humhive machine out. S8 or the install docs may want to disable key expiry for it, or document it.
