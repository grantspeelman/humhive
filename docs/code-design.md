# Code design

## Introduction and goals

The store is two programs sharing one GraphQL schema: a Go backend that runs as a background service, and a Flutter app that is only a client of it. The skeleton follows this design from its first slice. Every line of code is covered by tests, with external services replaced by fakes at every test level.

## Building block view

### Shape

- **Backend (Go).** Runs as a service that starts at login (systemd user service on Linux, startup task on Windows). It owns the store, Tailscale (tsnet) and the app server, so apps stay online when the window is closed. In the skeleton it is one `humhive` binary: `humhive serve` runs the store, and `humhive mcp` is the stdio MCP server that Claude Code starts, a client of the store's API on `localhost`.
- **Frontend (Flutter).** A Flutter web build, served by the store at its address, so the same page works on the laptop and the phone. It lists the apps with their links and QR codes. The desktop app with the tray icon, for Linux and Windows and later Mac, comes later from the same Flutter project. A phone management app later is just another client of the same API.
- **One GraphQL API for every client.** The MCP server, the store page, a future desktop or phone app, Cucumber and the end-to-end tests all call the same schema at the same endpoint. No client gets tailored queries.
- **Access by Tailscale identity.** Every request is identified by the listener it arrived on and the caller's tailnet identity (WhoIs); there are no passwords or tokens ([ADR 0024](adr/0024-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md)). A request on the loopback listener is whoever is on the store's laptop, who is the admin; a request on the tailnet is whoever WhoIs says; a caller WhoIs can't place, or a tagged device with no login, is unidentified and gets nothing. The admin is the login that first joined the store to the tailnet, recorded then. Only an app's owner or the admin may change it, and only they may open a Just me app; a Family app is open to everyone the store can tell (the [family plan's](../plans/family-security-layers.md) S2 and S3, decided in the core: `Me.MayChange` and `Me.MayOpen`).
- **Uploads and progress.** HTML files arrive through the GraphQL multipart upload spec (an `Upload` scalar). The checking screen gets live progress through GraphQL subscriptions. The skeleton uploads this way; subscriptions come later, with live updates on the store page.

### Hexagonal layout

The core holds the domain logic, the GraphQL layer and SQLite. App files are stored as SQLite blobs, so the filesystem is not an external service and tests get storage in memory. Everything else sits behind a port with a real adapter and a fake.

| Port | Real adapter | Fake (Cucumber) | Mock service (end-to-end) |
| --- | --- | --- | --- |
| Tailnet: per-app ports, certificates | tsnet | In-memory fake | Tailscale test control server, wrapped with a control API |
| Identity: who is calling | Tailscale WhoIs | "Given I am signed in as Gman" | Identities added through the mock's control API |
| CDN fetcher | HTTPS client | Canned library files | Mock CDN serving files set through its control API |
| Clock and IDs | System | Fixed values, for repeatable tests | Fixed values |

The identity port works through the request context: each listener's adapter (the loopback wrapper, WhoIs on the tailnet listener, or the fake) puts a `core.Caller` in it, and the core reads it with `core.CallerOf`. The end-to-end mock's control API for adding identities is still to come. Today `fake.LocalTailnet` has two fixed identities: every caller on its address is the owner (`fake.Owner`, the admin), and every caller on a second listener, on another port, is a family member (`fake.FamilyMember`), so a test acts as either by the address it opens.

Each mock service is the Cucumber fake wrapped in a small HTTP control API (reset, add an identity, serve a library), so there is one fake per service and the two test levels cannot drift apart. Mock services and the backend's "point at mocks" settings exist only in test builds (Go build tags), so a released store can never be pointed at a fake.

Next to the fakes, `internal/storetest` wires the real core service over an in-memory SQLite store with fakes for other packages' tests. It is test-only and, like `internal/fake`, kept out of the release build.

## Cross-cutting concepts

### Libraries

| Concern | Choice | Why |
| --- | --- | --- |
| GraphQL server | gqlgen, schema-first | One `schema.graphql` is the contract; Go code is generated from it |
| Typed client | Flutter GraphQL codegen from the same schema | Type checks on both sides of the API |
| Database | modernc.org/sqlite | Pure Go (no C compiler, easy Windows builds); in-memory mode for tests |
| Go test checks | testify's `assert` and `require` ([ADR 0033](adr/0033-go-tests-use-testify-assert-and-require.md), [convention](conventions/go_tests.md)) | Each check is one readable line, in plain `go test` functions |
| Cucumber | godog | Runs in-process under `go test`, so its coverage counts |
| Branch coverage | gobco (D16 of the plan) in CI | Go's own tool measures statements only |
| End-to-end | Playwright against the Flutter web build | Drives the real UI, backend and mock services together |

### Testing levels

| Level | What it proves | Runs against | Coverage bar |
| --- | --- | --- | --- |
| Unit (Go) | Each part, including the real adapters and app serving (headers, sandboxed frame, offline files) | Test doubles, local test servers | 100% statements and branches |
| Cucumber (godog) | Every business scenario, through the GraphQL API | Real core, in-memory SQLite, fakes | Counts toward the 100% |
| Quality (godog, `quality/`, `rake quality`) | Every quality requirement (security, privacy, performance, reliability), as a quality attribute scenario tagged with its ISO 25010 quality ([ADR 0030](adr/0030-quality-requirements-are-godog-scenarios-in-their-own-suite.md)) | The served app's HTTP and headers, a real browser, the built binary or a static check; the GraphQL API for the store's own state; a test build behind a Go build tag when it needs mock services | A scenario for each quality requirement; requirements, not coverage, so it doesn't count toward the 100% (`rake go:cover` leaves `quality/` out) |
| Flutter widget tests | Every screen | A fake GraphQL client generated from the schema | 100% lines |
| End-to-end (Playwright) | 5–8 core workflows across UI, backend and served apps in a real browser | Flutter web build, real backend, mock services | Workflows, not coverage |
| Flutter desktop integration | Tray icon, drop on tray, right-click › Add to Humhive | Desktop build | The shell-only features |
| Mock services (Go) | The mocks behave as their control API promises | Unit tests | 100% statements and branches |

The serving security rules (CSP, sandboxed frame, origin isolation) are checked in unit tests against a named checklist, the quality suite checks the built store serves them, and the end-to-end suite proves them in a real browser, for example by dropping a deliberately malicious app and showing that its attempts to send data out are blocked wherever the CSP and sandbox can block them (WebRTC and host-name lookups are known gaps; see the [threat table](threat-model.md#threat-table)).

Every new business behaviour gets a godog scenario in `features/`, in the store's own language and run through the GraphQL API, alongside its unit tests, and Flutter or Playwright tests where the change reaches the page. Every new quality requirement gets a godog scenario in `quality/`, which drives the surface it measures directly rather than only through the GraphQL API (both rules in [AGENTS.md](../AGENTS.md)). The suite builds humhive itself, as released and as the end-to-end test build, runs it as its own process and checks what it serves, the binary or a static check. A `Given` may lay out files the binary reads as it starts, such as an older version's database or a state directory it can't use, but the store's state once it runs is reached only through the GraphQL API. The suite has no browser yet, so a requirement only a browser can check stays in the Playwright tests for now.

Spike code is throwaway and outside the 100% rule; it is never part of the store. Once a spike is written up in the [spike findings](spike-findings.md), its code is removed and stays in git history.

**Playwright and Flutter web:** Flutter web draws onto a canvas, so the test build enables Flutter's accessibility layer (semantics) and every control gets a label. Playwright then finds controls by role and name.

## Risks and technical debt

### Risks to prove first

- **Mock Tailscale.** End-to-end with the real tsnet adapter depends on wrapping Tailscale's test control server as a mock service. If that proves impractical, end-to-end runs with the fake tailnet adapter instead. Partly proven: tsnet runs against the test control server inside `go test` ([tsnet results](spike-findings.md#tsnet-spike)). The skeleton's end-to-end build uses a local fake tailnet instead, behind a Go build tag.
- **100% on real adapters.** Cucumber only sees fakes, so the tsnet and HTTP adapters need their own tests: the fetcher against a local test server, tsnet against the test control server. Proven for the tsnet adapter, which reached 100% of statements and branches against the test control server.
