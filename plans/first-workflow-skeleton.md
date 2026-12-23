# First workflow: a running skeleton

**Status:** Done · **Last revised:** 19 Dec 2026

## Outcome

A person using Claude Code on their Linux laptop can install Humhive, ask Claude to build an app and put it on their phone, and then open that app on the laptop and on their iPhone (from a QR code, over their tailnet). They can also ask Claude to update it or remove it. The point is a loop that runs end to end, built on the planned code design, which later slices make secure and widen to other platforms and assistants.

**Real problem:** the project has spent its time on spikes and design, but has no running product. Without one, nothing can be tried with real users or improved step by step. Drag and drop is not the main path any more. The users already build apps with an AI assistant, so the assistant should deploy for them.

**Done when:** in a fresh Claude Code session on the laptop, after `humhive install`:

1. "build me a todo app and put it on my phone" → Claude builds it, deploys it and replies with a link and QR code.
2. The link opens on the laptop.
3. The iPhone scans the QR code and adds the app to the Home Screen with its own name and icon.
4. "change the colour" → Claude gets the app's slug (from `list_apps` or the deploy reply) and redeploys with it, which updates the app at the same link.
5. "remove it" removes it.

The store page lists the apps throughout.

## Repo context

As when the plan was agreed (13 Dec 2026).

- **Stack and layout:**
  - No product code yet. The only Go module is the packaging spike's (Go 1.27), since removed; see [Full record](../docs/spike-findings.md#full-record).
  - The toolchain is pinned in `mise.toml`: Go, lefthook, Node, Playwright, Ruby (and Flutter since S6a, D20).
  - Project scripts are Rake tasks (`Rakefile`, `rakelib/`).
  - The spike plans and results are in the docs (since condensed into [spike-findings.md](../docs/spike-findings.md)). BRAINSTORM.md holds the design.
- **Commands:**
  - Go tests: `go test ./...` per module.
  - Tooling: `rake test` for the Rake specs, `rake -T` to list tasks.
  - The pre-commit hook (`lefthook.yml`) runs `gofmt -w` and then `go vet` for each Go module. Every new module needs its own `go vet` entry.
  - CI: `.github/workflows/ci.yml`, whose `ci` job is the single required check. Path filters (the `changes` job) decide which jobs run.
  - There's no Flutter toolchain, no coverage tool and no product build command yet. The slices below add them.
- **Sandbox:** the Docker Sandboxes kit in `.sandbox/humhive/` sets the network allowlist (`humhive.yaml`) and installs the toolchain on start (`files/setup.sh`). Since S1, the allowlist has the Go module proxy (`proxy.golang.org`, `sum.golang.org`), `setup.sh` runs `go mod download` for the root module, and the smoke test (`rakelib/lib/humhive/sandbox_smoke_test.rb`) vets and builds that module from the module cache. Since S6a, it also allows `storage.googleapis.com` (the Flutter SDK) and `pub.dev` (Dart packages), and `setup.sh` installs Flutter and runs `flutter pub get` in `frontend/`, on amd64 only (D20).
- **Relevant areas:**
  - [`spikes/packaging/`](https://github.com/grantspeelman/humhive/tree/bd56134266bbfa8fd672ffe158803cc8c4957038/spikes/packaging) (removed since; the link is to the last commit that had it): code to borrow ideas from, but it's throwaway and never part of the store. It covers packing an app (`pack.go`), manifests and icons (`apps.go`), the service workers (`static/`) and certificates (`certs.go`).
  - [Code design](../docs/code-design.md) (from BRAINSTORM.md): the design this plan follows. That's GraphQL with gqlgen, SQLite through modernc, hexagonal ports with fakes, godog, 100% coverage, Flutter (web build per D8) and Playwright. BRAINSTORM's frontend is a Flutter desktop app, with a web build for Playwright.

## Requirements and constraints

- It runs on Linux (Omarchy) with Claude Code.
- The store joins the tailnet itself through tsnet, so it doesn't need the host's Tailscale app to serve. (Viewing is separate: see D13.)
- The code design is the full one from the start (D7):
  - one GraphQL schema for every client (the MCP server and Flutter);
  - ports with a real adapter and a fake for each external service;
  - godog for the business scenarios;
  - 100% statement and branch coverage for the Go code;
  - 100% line coverage for the Flutter widget tests;
  - Playwright for end-to-end tests against the Flutter web build.
- Spike code isn't imported by the store.
- When a manual check in Claude Code shows a gap, look at the raw tool output first (Ctrl+O, or the MCP result itself) before deciding why; D37 fixed the wording for a cause that D38 later showed was wrong.
- Security layers are deliberately left out of this plan: CSP (since the family plan's S6), the sandboxed frame, per-app origins, the dependency allowlist and caller identity (WhoIs). Nothing in the skeleton should make them harder to add. The local API is still guarded against cross-site requests and DNS rebinding (S1).

## Decisions

| # | Decision | Chosen | Over | Who |
|---|---|---|---|---|
| D1 | First platform and client | Linux (Omarchy) and Claude Code | Claude desktop on macOS or Windows; an unofficial Linux build of Claude desktop | User |
| D2 | Where the store runs | On the same machine as Claude Code. One `humhive` binary does both jobs: `humhive serve` runs the store, and `humhive mcp` is a stdio MCP server that Claude Code starts. Recorded as [ADR 0012](../docs/adr/0012-one-binary-store-and-local-mcp-server-for-now.md) | A separate host on the tailnet | User |
| D3 | How apps are reached | tsnet as **one** tailnet node, with apps at `https://humhive.<tailnet>.ts.net/apps/<slug>/` and a real `ts.net` certificate. All apps share one origin for now. Recorded as [ADR 0013](../docs/adr/0013-one-tsnet-node-and-one-origin-for-now.md) | The host's `tailscale serve`; one tailnet node per app | User |
| D4 | What the store does to an app's HTML | Serves it as-is, plus an injected web manifest and a generated icon (name from `<title>`). The stored HTML stays as uploaded and the tags are injected when serving, so later slices can change them and nothing is injected twice. No CSP, wrapper or service worker (CSP since the family plan's S6) | Serving it fully as-is; adding a service worker now | User |
| D5 | How Claude learns the rules | The MCP server's instructions and tool descriptions, plus one minimal `SKILL.md`. Recorded as [ADR 0014](../docs/adr/0014-claude-learns-the-rules-from-the-mcp-server-and-one-skill.md) | MCP instructions only; a Claude Code plugin | User |
| D6 | What "install" means | `go build`, then `humhive install`. That command runs `claude mcp add`, installs the skill into `~/.claude/skills`, and sets up a systemd user service for `humhive serve`. The first run prints the Tailscale login link. Recorded as [ADR 0015](../docs/adr/0015-humhive-install-sets-up-a-systemd-user-service.md) | Manual steps in a README; a curl install script | User |
| D7 | Code bar | The full design from BRAINSTORM ([Code design](../docs/code-design.md)), from the first slice. Recorded as [ADR 0016](../docs/adr/0016-ports-and-adapters-with-fakes-and-the-testing-bar.md), its GraphQL part as [ADR 0005](../docs/adr/0005-one-graphql-schema-is-the-api-contract.md) | Go only with plain tests; ports and 100% without GraphQL or Flutter | User |
| D8 | Flutter's job | A Flutter **web** build, served by the store at its address, so the same page works on the laptop and the phone. It lists the apps with their links and QR codes. The tray app comes later. Recorded as [ADR 0017](../docs/adr/0017-the-store-page-is-a-flutter-web-build.md) | A Flutter Linux desktop app; both from the start | User |
| D9 | Done | The full loop, including update and remove | Add and open only; full loop plus offline | User |
| D10 | Who `localhost` callers are | The MCP server reaches the store on `localhost`, and so does the laptop's own browser before S4; both are treated as the owner. From S4, the laptop's browser is a tailnet caller (D13, A4). In the skeleton, tailnet callers are trusted like `localhost` callers; identifying them with Tailscale WhoIs comes later, with sharing. Recorded as [ADR 0018](../docs/adr/0018-localhost-and-tailnet-callers-are-the-owner-for-now.md) | Sending every call through the tailnet | Delegated |
| D11 | How `deploy_app` gets the app | A **path** to the HTML file Claude wrote; the MCP server is local, so it reads the file and uploads it. Recorded as [ADR 0012](../docs/adr/0012-one-binary-store-and-local-mcp-server-for-now.md) | The HTML inline in the tool call | Delegated |
| D12 | App identity | On the first deploy, the slug comes from `<title>`, made unique with a suffix if it's taken (in S1, a duplicate title gets a suffixed slug). HTML without a `<title>` is rejected, and `deploy_app` returns an error telling Claude to add one. From S7, `deploy_app` and `deployApp` take an optional `slug`: an existing one updates that app, and an unknown one is an error ("no app with that slug; omit slug to create one"). The MCP instructions tell Claude to get the slug from `list_apps`, or from the deploy reply, when it updates an app | Slug from a separate name argument; updating by matching names | Delegated |
| D13 | Which link replies carry | Before S4, the `localhost` link. From S4, only the `ts.net` link; the laptop opens it through its own Tailscale app, which this user has. Recorded as [ADR 0013](../docs/adr/0013-one-tsnet-node-and-one-origin-for-now.md) | Both links in every reply | Delegated |
| D14 | Layout and defaults for S1 | See "Starting S1" below | – | Delegated |
| D15 | Manifest names | `name` is the full `<title>`; `short_name` is the title cut to 12 characters, dropping any trailing space left by the cut (a better `short_name` rule is still open: see the [architecture doc](../docs/architecture.md#when-the-store-runs-on-a-laptop)) | Asking Claude for a short name | Delegated |
| D16 | Branch coverage tool | gobco v1.3.4 in branch mode (`-branch`), pinned in `go.mod`'s `tool` block and run as `go tool gobco` by `rake go:cover`, once per package. It works with Go 1.27. It counts only a package's own tests, so the godog scenarios count toward statements (`-coverpkg=./...`) but not branches. Packages whose files are all marked `Code generated ... DO NOT EDIT.` (gqlgen's) are left out of both bars | gobco's default condition mode, which counts each operand of `&&` and `\|\|` (stricter than D7 asks) | Delegated |
| D17 | Slug rules | The `<title>` lower-cased, compatibility forms unfolded and accents dropped (NFKD, so "ﬁle" is "file" and "Café" is "cafe"), ß, æ, œ and ø spelled out as ss, ae, oe and o, letters and digits a–z and 0–9 kept, every other run made one `-`, cut to 40 characters. A title with nothing left (for example only emoji or another script) gets the slug `app`. An empty `<title>` counts as none | Keeping non-ASCII letters in the address; rejecting such titles | Delegated |
| D18 | MCP library and layout for `humhive mcp` | The official Go SDK, `github.com/modelcontextprotocol/go-sdk` v1.9.1, over stdio. It finds the store through `--store`, then `HUMHIVE_URL`, defaulting to `http://127.0.0.1:4747`. `internal/mcpserver` holds the server, its instructions and tools, and a `Store` port (deploy, list; from S7, deploy takes an optional slug and there is remove, D33); its real adapter, `internal/storeclient`, is a GraphQL client of the running store, and `fake.StoreAPI` is its fake. `deploy_app` takes an absolute path to a regular `.html` or `.htm` file up to 8 MiB (under the store's 10 MiB request limit). No godog scenario: the MCP is an adapter, covered by unit tests and a stdio test against the real store | mark3labs/mcp-go; calling the core directly | Delegated |
| D19 | Home-screen icon | The slug's first letter, upper-cased, in white (Go Bold) on a colour from a fixed palette picked by a hash of the slug, generated as 192 and 512 pixel PNGs on request | A plain colour square; asking Claude for an icon | User |
| D20 | Flutter, the GraphQL client and the one schema | Flutter 3.50.3 (stable, Dart 3.14.3), pinned in `mise.toml` through mise's `http` backend with SHA-256 in `mise.lock`, and limited to linux/x64, macOS and Windows: Flutter has no Linux arm64 SDK, so an arm64 sandbox has no Flutter and its checks run in CI or on the host. The client is generated by graphql_codegen 3 (for the `graphql` package) through build_runner, committed and checked in CI. `frontend/lib/graphql/schema.graphql` is a symlink to the root `schema.graphql`, which build_runner follows, so there is no copy | A copy kept in step by a Rake task and a CI check; Ferry; a hand-written client | Delegated |
| D21 | Store page shape | `frontend/` (package `humhive`, web only for now; it grows into the desktop app). One page in a plain `StatefulWidget` and `FutureBuilder` (the `FutureBuilder` replaced by state the page keeps, D39), behind two ports with fakes: `AppsSource` (real: the generated client over `/graphql`, relative, with `X-Humhive: 1`) and `LinkOpener` (real: url_launcher, opening the link in a new tab, as the user chose; replaced by url_launcher's `Link` in D34). QR codes come from qr_flutter. Each link has the link role and a label ("Open <name>"), for Playwright | A state-management package; opening the link in the same tab | Delegated |
| D22 | Flutter coverage rule | `rake flutter:cover` needs 100% of the lines of every hand-written Dart file under `frontend/lib/`, `main.dart` and `part` files included. A file is generated, and left out, only if it is named `*.graphql.dart` or `*.g.dart` and starts with build_runner's `// GENERATED CODE - DO NOT MODIFY BY HAND`. The run adds a test that imports every measured library; a measured file still missing from the report (no executable code counts too) fails, as does any `coverage:ignore` comment | Counting the generated client's lines | Delegated |
| D23 | Links before the store joins the tailnet | GraphQL's `link` is nullable. Until the store has joined the tailnet (before the owner's Tailscale login), and since the [family plan's](family-security-layers.md) S8 also while HTTPS certificates are off, replies carry no link: `link` is null, and the MCP replies say the app has no link yet and ask the user to log in to Tailscale with the link `humhive serve` printed (from S8, the "Log in to Tailscale" link on the store page, D39, at the address `humhive mcp` calls the store on, with the service log as the fallback), or, since the family plan's S8, to turn on HTTPS with the store page's "Turn on HTTPS" link, then call `list_apps` | Falling back to the `localhost` link | Delegated |
| D24 | When the tailnet fails | `humhive serve` exits 1 when the tailnet fails (for example, HTTPS certificates are off), with a message saying what to do. Since the [family plan's](family-security-layers.md) S8, HTTPS certificates being off is no longer a failure: the store prints the link to turn them on, waits and carries on once they're on. The systemd unit of this plan's S8 should set a restart delay (for example `RestartSec`) so a failing tailnet doesn't make a fast restart loop | Keep serving on `localhost` only | Delegated |
| D25 | Terminal QR code | Drawn from `rsc.io/qr` at error correction level L, in half blocks (two rows of modules a line) with a quiet zone of 4 modules, light modules drawn. Only `deploy_app` replies carry one, as a second text block; `list_apps` doesn't | mdp/qrterminal | Delegated |
| D26 | tsnet logging | The login link is read from the node's IPN bus (`BrowseToURL`) and printed to stderr once per link. tsnet's own logs are discarded, and the upload of Tailscale's logs to `log.tailscale.com` is turned off in code with `logtail.Disable`, as tsnet ignores `TS_NO_LOGS_NO_SUPPORT`. The no-logs-no-support setting itself is deliberately not used: on a tailnet with network flow logs it stops the node from running, so the store would never join. `humhive serve` discards the standard logger, which only Tailscale's code writes to. The first certificate is fetched in the background once the node is up, and stopping ends the fetch. Recorded as [ADR 0019](../docs/adr/0019-the-store-sends-no-logs-to-tailscale.md) | Scraping tsnet's log; keeping Tailscale's default log upload | Delegated |
| D27 | How the store serves the page | The Flutter web build is embedded in the binary with `go:embed`, from `internal/storepage/dist/`. `rake page:build` builds it there; git ignores the directory except a committed `placeholder.txt`, which the build never writes and the store doesn't serve, so `go build` and `go test` work without Flutter and building leaves `git status` clean. A real binary is built with `rake build`, which runs `rake page:build` and then `go build -o bin/humhive ./cmd/humhive`; S8's install builds with it. A plain `go build` (CI's go job, which has no Flutter) embeds only the placeholder, and that binary answers `/` with a 404 saying to use `rake build`. The build is dart2js on CanvasKit only, with one CanvasKit (the full one, which every browser is told to use, so the tests load what the iPhone loads); the other variants, debug symbols and source maps are left out, so the page adds about 11 MB to the binary (33 MB with everything). Every file is served with its content type from a fixed list, `nosniff`, `Cache-Control: no-cache` and an `ETag` (worked out once per file), so a new build shows on the next load, and every page response forbids framing (`X-Frame-Options: DENY`, `frame-ancestors 'none'`). Recorded as [ADR 0017](../docs/adr/0017-the-store-page-is-a-flutter-web-build.md) | Serving a directory beside the binary; content-hashed file names with long caching | Delegated |
| D28 | Where the page loads its code and fonts from | Only the store: CanvasKit and the rest are bundled (`flutter build web --no-web-resources-cdn`), never loaded from Google's CDN; only the full `canvaskit/canvaskit.{js,wasm}` ships (about 7 MB of the page's 11 MB). `rake page:build` fails a build that would load CanvasKit from the CDN, build anything but dart2js on CanvasKit, register a service worker, skip the full CanvasKit or leave fallback fonts on Google's servers. No service worker (offline is deferred, D4): `web/flutter_bootstrap.js` loads the page without one. Flutter's fallback fonts point at the store instead of `fonts.gstatic.com`, so characters the bundled Roboto lacks (emoji, other scripts) show as boxes. The Playwright test fails on any request to another host. Recorded as [ADR 0020](../docs/adr/0020-the-store-page-loads-code-and-fonts-only-from-the-store.md) | The CDN, which is Flutter's default | User |
| D29 | The end-to-end test build | `go build -tags e2e` swaps the real tailnet for `fake.LocalTailnet`, which serves the same handler over HTTPS on a free port of `127.0.0.1` with httptest's self-signed certificate and joins as `127.0.0.1:<port>`, so links are `https://127.0.0.1:<port>/apps/<slug>/` and the Host check accepts them unchanged. Only `internal/cli/tailnet_e2e.go` is tagged (an `init` that swaps `newTailnet`), so a released binary doesn't import the fake package; an untagged test in `cmd/humhive` fails if it ever depends on `internal/fake` or `net/http/httptest`. `rake go:cover` measures both builds: statements merged from a run with and without the tag, and gobco run again with the tag, sharing its stats file, for packages whose files differ. gobco type-checks every file in a package whatever its tags, so tagged files can't redefine untagged names or use another package's tagged code. Playwright (`e2e/`, `@playwright/test` pinned to mise's Playwright) runs the tests in Chromium (the laptop) and WebKit as an iPhone (Safari), starts the binary on port 0 and reads the store page's address from its output; `rake e2e` runs it, and `e2e.yml` in CI | A plain-HTTP test listener, which `core.Link` can't build links for without changing the core | Delegated |
| D30 | How an update keeps the old version | The app's row in `apps` holds only its current version, so serving and the list don't change. An update copies the version it replaces (name, HTML and when it was replaced) into a `versions` table, keyed by the app's ID, in the same transaction as the update. Nothing is pruned yet, and there's no restore API or UI yet. `fake.StoreAPI` keeps each app's versions too. The new table and trigger are added with `CREATE … IF NOT EXISTS`, so a database from before S7 gains them when opened; there's no schema version (`user_version`) or migration step yet, so a later change to an existing table, such as a new column, will need one (since the family plan's S1, the store migrates its schema with goose, [ADR 0026](../docs/adr/0026-schema-migrations-with-goose.md)) | One table of every version with a pointer to the current one; keeping only the last version | Delegated |
| D31 | Update and remove in the API | `deployApp(file, slug)` with a slug calls `Service.Update` (the core's `Store` port gains `Replace` and `Remove`). An update keeps the app's ID, slug, link, creation time and place in the list; its name follows the new `<title>`, which it still needs. An unknown slug is `core.ErrNoAppToUpdate`, an `ErrNotFound` whose message is "no app with that slug; omit slug to create one". In GraphQL an empty slug is a slug like any other (so unknown); `deploy_app` treats an empty slug as none. `removeApp(slug: String!): App!` returns the removed app as it was (its link is where it opened), and an unknown slug is `ErrNotFound` ("no app with that slug"). Removal needs no change in `internal/web`: the app is gone from the store, so its page, manifest and icons 404 | `removeApp` returning a Boolean; `null` for an unknown slug | Delegated |
| D32 | What removing does to kept versions | Removing an app deletes it and every version kept of it (D30), through an `AFTER DELETE` trigger in SQLite, so nothing of it stays on disk. Undoing a removal is left for later. A removed app's slug is free again, so a new app with the same title gets it, and a Home Screen icon of the removed app would open the new one. That's accepted for now | Keeping a removed app's versions for an undo | Delegated |
| D33 | The MCP tools for update and remove | `deploy_app` takes an optional `slug`; an update replies "Updated … It still opens at <link>" with the store page's address and the QR code, or the no-link wording (D23). `remove_app(slug)` is annotated destructive (`destructiveHint` true, `readOnlyHint` false, closed world), is idempotent (`idempotentHint` true: removing twice leaves the store as removing once does), and replies "Removed …" with no QR code, plus the store page's address when the app had a link. Its description and the server instructions say to call it only when the user asks; an unknown slug is a tool error that tells Claude to call `list_apps` for the right one. `deploy_app`'s unknown-slug error keeps the store's message and adds that, if Claude meant to update an app, it should call `list_apps` for its slug, and leave the slug out only when the user wants a new app. `storeclient` maps the store's exact not-found messages (documented in `schema.graphql`) to `mcpserver.ErrNoAppToUpdate` and `ErrNoSuchApp`, which `fake.StoreAPI` returns too. `deploy_app` keeps `destructiveHint` false even though an update replaces an app's HTML, because the replaced version is kept (D30) for a restore, which comes later. The instructions say that without a slug `deploy_app` always adds a new app, so Claude should leave it out only when the user wants one, and that after an unknown-slug error it should find the right slug with `list_apps` rather than drop the slug. The instructions tell Claude to update an app by passing its slug, from the deploy reply or `list_apps` | A separate `update_app` tool | Delegated |
| D34 | How the store page opens an app's link | Each link is url_launcher's `Link` with `LinkTarget.blank`, replacing D21's `LinkOpener` port. On the web the link's semantics element is an `<a href>`, which it must be to have the link role (for screen readers and Playwright). With `LinkOpener`, a click opened the app in a new tab and the browser also followed the href in the store's tab. `Link` tags that `<a>` (`flt-semantics-identifier`), so url_launcher_web's click listener catches the click and cancels the browser's navigation (`preventDefault`); `followLink` then opens the app in a new tab (`window.open` with `noopener`). `LinkTarget.blank` sets `target="_blank"` on the `<a>`, the fallback for when the browser follows it itself. The "Couldn't open" snackbar is dropped, since the web can't tell when an open fails (`noopener` makes `window.open` return null). The Playwright test checks the store's tab doesn't navigate and only one tab opens | Dropping the href (the `<a>` loses its link role); `Link` calling `LinkOpener` instead of `followLink` (goes around url_launcher's documented `Link`/`followLink` contract) | Delegated |
| D35 | How `humhive install` works | `internal/install`, behind ports with real adapters and fakes: `Files` (`OSFiles`; tests wrap it to fail one operation), `Commands` for `claude` and `systemctl` (`ExecCommands`; `fake.Commands` records command lines and answers from a script), and `Getenv`, `Executable` (`os.Executable`, symlinks resolved), `UID` and `Sleep`. It refuses to run as root ("run humhive install as yourself, not with sudo"). Before changing anything it finds `claude` (on PATH, else an executable `~/.local/bin/claude`, else `$CLAUDE_CONFIG_DIR/local/claude` when that's set, else `~/.claude/local/claude`, and runs that path) and `systemctl`. Then, stopping at the first failure with the step and what to do (exit 1): it copies the running binary to `~/.local/bin/humhive` (0755) unless it's running from there; runs `claude mcp remove --scope user humhive` (which fails when there's none, so its error is only reported with the add's) and `claude mcp add --scope user humhive -- <abs path> mcp`; writes the skill (D36); writes `humhive.service` to `$XDG_CONFIG_HOME/systemd/user` (else `~/.config`) with `Type=exec`, `Environment=` lines for `XDG_DATA_HOME` and `XDG_STATE_HOME` when they're set to absolute paths (so the service uses the same data and tailnet state as running it by hand), `ExecStart="<abs path>" serve` (quoted, `%` and `$` escaped), `Restart=on-failure`, `RestartSec=10s` (D24) and `WantedBy=default.target`; runs `systemctl --user daemon-reload`, `enable` and `restart` (so an upgrade runs the new binary); and after 2s checks `systemctl --user is-active`, failing with a pointer to `journalctl --user -u humhive` and a question about another `humhive serve` on port 4747. Files are written to a new randomly named temp file (`O_EXCL`), synced and renamed into place, and the directory synced, so a re-run is a safe upgrade. The next steps give the store at `http://localhost:4747`, the Tailscale login link (the "Log in to Tailscale" link at the top of the store page, D39, and also in `journalctl --user -u humhive -f`), a new Claude Code session, that a registration added by hand to a project needs `claude mcp remove humhive` there, and a note when `~/.local/bin` isn't on PATH. Showing the login link on the store page is the other part of S8 (D39); the next steps, the MCP no-link reply and instructions, and the skill point to it, keeping the service log as the fallback. No lingering, so the service runs while the user is logged in. Recorded as [ADR 0015](../docs/adr/0015-humhive-install-sets-up-a-systemd-user-service.md) | Failing late when Claude Code is missing; skipping the MCP step; `systemctl start` (an upgrade would keep the old binary running); trusting `restart`'s exit code alone; `claude mcp get` to check first (it connects to the server) | Delegated |
| D36 | The Claude Code skill | `internal/install/skill/SKILL.md`, embedded in the binary with `go:embed` (`install.Skill`) and written by `humhive install` to `$CLAUDE_CONFIG_DIR/skills/humhive/SKILL.md` (else `~/.claude/skills/humhive/SKILL.md`), replacing the old one on each run. Its frontmatter is `name: humhive` and a description that loads it when the user asks for a small single-page app for themselves, to put one on their phone, or to change, fix or remove one they have in Humhive, and says it is not for work on an existing codebase or project. The body is the build rules, in line with the MCP instructions, which keep the details: one self-contained HTML file with no requests to other sites, data in `localStorage`, a `<title>`; write it to disk and call `deploy_app` with the absolute path; update an app with its slug (from the deploy reply or `list_apps`), never without it; `remove_app` only when the user asks; after every deploy, include the reply's message for the user in the answer exactly as it is (the link, the QR code in its code block and the store page's address), as the user doesn't see tool output, only the answer, and never redraw or draw a QR code. A test checks the frontmatter and these rules. Recorded as [ADR 0014](../docs/adr/0014-claude-learns-the-rules-from-the-mcp-server-and-one-skill.md) | A skill file beside the binary; a longer skill repeating the MCP instructions | Delegated |
| D37 | The shape of `deploy_app`'s reply | With a link, the reply is two text blocks. The first is a note to Claude: "Deployed" or "Updated", the app's name and slug, and that the user can't see tool output, only Claude's answer, so the answer must include the message below exactly as it is: copied whole, with the QR code in its code block, without redrawing, shortening or summarising it, pasted as Markdown rather than inside a code block of its own (where the QR code's fence would close it early), and without the note. The second is that message, ready to paste as Markdown: the app's name in bold, with Markdown characters escaped, and its link ("is on Humhive. Open it on your laptop or phone: <link>", or for an update "is updated, at the same link: <link>"), the QR code in a fenced code block (D25's drawing, which never has a backtick), then "The store page lists every app with a QR code to scan: <address>". This replaces D25's "second text block" of a bare QR code and D33's update wording; the no-link reply (D23) and `remove_app`'s reply are unchanged (D38 later dropped the structured `App` result), and `list_apps` still has no QR codes, giving the store page in the same words. In the server instructions, the old step 5 (give the user the link) is gone, with its slug advice moved into step 4; step 5 is now the rule that after every `deploy_app` with a link, the answer must include that message exactly as given; and step 6 says `list_apps` and `remove_app` replies have no QR code, and to pass on the store page's address when they give it. `deploy_app`'s description and the skill's deploy step say the same. Why: in the owner's Claude Code run, Claude paraphrased the old prose reply and dropped the QR code and the store page; a finished message after a plain instruction makes copying it the easy thing, and the block boundary shows where the paste starts and ends. D38 later found that Claude Code gave the model only the structured result, so this text never reached it; the split reply still stands, because it makes the paste easy once the text arrives. Recorded as [ADR 0021](../docs/adr/0021-mcp-tools-reply-with-text-only.md) | One prose block plus a bare QR block (as before); the QR code as its own third block; marker lines around the message, which Claude might paste too | Delegated |
| D38 | MCP tools reply with text only | `deploy_app`, `list_apps` and `remove_app` reply with text content only: no output schema in the tool listing and no `structuredContent` in their results, which drops the structured `App` and `AppList` results (D37 kept the structured `App`). With the go-sdk, each handler's output type is `any` and it returns nil for it, so `mcp.AddTool` sets no output schema and adds no structured content. The text replies are unchanged, and a test checks the listing and every tool's results so this can't come back. Why: in the owner's Claude Code run, Claude Code passed only the `structuredContent` to the model, so it never saw the text blocks with the note, the QR code and the store page's address, said the reply had none, and called another tool to look for the store page. Lesson: check the raw tool output before blaming the wording. The general rule is in `docs/conventions/mcp_output.md`. Recorded as [ADR 0021](../docs/adr/0021-mcp-tools-reply-with-text-only.md) | Putting the message for the user and the QR code into structured fields (a QR code inside a JSON string, with its newlines escaped, is hard for the model to paste as it is) | Delegated |
| D39 | The login link in the API and on the store page | `core.Tailnet` gains `LoginLink()` ("" when there's none), and the schema a top-level `tailnet: Tailnet!` query, `type Tailnet { loginLink: String, domain: String }`: `loginLink` is the latest `BrowseToURL` from the IPN bus while `Serve` is first joining and waits for the owner's login, null otherwise; `domain` is null until the store has joined. The link is cleared as soon as `Up` returns (joined, failed or stopped), before the node listens on the tailnet, so no tailnet peer can read a used link. The store page asks for both in its one `Apps` query. While the link is set, a banner at the top says to put Humhive on the tailnet, with a "Log in to Tailscale" link (url_launcher's `Link` with `LinkTarget.blank`, as D34). While the store hasn't joined (no domain, or a login link), the page asks again every 3 seconds (injectable for tests), so after the login the banner goes and the apps get their links without a reload; once it has joined it doesn't ask again. The page keeps its latest reply in its state rather than D21's `FutureBuilder`, so asking again doesn't flash the spinner. Only the first join is watched: a re-login after the node's key expires isn't shown | A separate `loginLink` field on `Query`; a GraphQL subscription (the store has no websockets); asking again only while a link is shown, which misses a link that comes after the page's first load | Delegated |
| D40 | The e2e build's fake login | With `HUMHIVE_E2E_LOGIN=1` (`fake.LoginEnv`, read through the `getenv` that `internal/cli/tailnet_e2e.go` passes to `fake.NewLocalTailnet`), `fake.LocalTailnet` starts a fake login page over HTTP on another free port of `127.0.0.1`, shows `http://127.0.0.1:<port>/login` as the login link (and prints the real adapter's stderr line), and joins only once something has opened that page. Playwright runs a second `humhive serve` in this mode (a second `webServer`, with its own home directory), waits for its `serving on http://localhost:<port>` line, and `e2e/tests/login.spec.ts` uses the localhost store page, as the tailnet listener isn't up before the login. The test runs in Chromium only, since it logs the store in once | Driving the real login against `testcontrol` from Playwright; a GraphQL mutation to join the fake tailnet (an API only tests would have) | Delegated |

### Starting S1

- One Go module at the repo root, `github.com/grantspeelman/humhive`. The packaging spike stayed its own nested module (the root's `./...` didn't include it) until it was removed.
- The command is in `cmd/humhive`; the packages are under `internal/`.
- Build with `go build -o bin/humhive ./cmd/humhive`. From S6b, `rake build` does that after building the store page into the binary (D27); a plain `go build` has no store page.
- `humhive serve` listens on `127.0.0.1:4747` by default.
- `humhive mcp` finds the store through `--store` or `HUMHIVE_URL`, defaulting to `http://127.0.0.1:4747`.
- SQLite is at `$XDG_DATA_HOME/humhive/humhive.db`.
- tsnet state, from S4, is at `$XDG_STATE_HOME/humhive/tsnet/`.

## Assumptions and risks

- **[A1]** The tailnet has MagicDNS and **HTTPS certificates** turned on. Both are on: HTTPS certificates were confirmed on 13 Dec 2026 by S3 ([result](../docs/spike-findings.md#tsnet-spike)). (Affects S4.)
- **[A2]** The development sandbox can be allowed to reach the Go module proxy (`proxy.golang.org`, `sum.golang.org`), Tailscale's control servers and relays for tsnet, and Flutter's download hosts. Otherwise those slices are run and checked on the host. S3 found that tsnet's tests need only the module proxy. A real tailnet node would need several Tailscale and Let's Encrypt hosts plus UDP, so real-tailnet checks stay on the host ([result](../docs/spike-findings.md#network-allowlist-for-a-tailnet-node)). (Affects S1, S3, S4, S6a.)
- **[A3]** Tailscale's test control server (`testcontrol`) works as the mock tailnet for tests. [Code design](../docs/code-design.md#risks-to-prove-first) lists this as a risk to prove first. Confirmed by S3 ([result](../docs/spike-findings.md#tsnet-spike)). (Affects S3 onwards.)
- **[A4]** Before S4, the laptop's browser opens apps at the `localhost` link. From S4, it opens the `ts.net` link through the laptop's own Tailscale app, like the phone does (D13). `localhost` and `ts.net` are separate origins with separate storage, so data an app saved at one isn't there at the other. (Affects S1, S4, S6b.)
- **Risk:** the full code bar slows the first running loop. → Keep each slice thin. If 100% coverage on an adapter (tsnet, the stdio MCP transport) turns out to be impractical, record it as an open question instead of dropping the slice.
- **Risk:** Claude doesn't call the tools, or builds apps that break the rules (several files, outside requests). → The MCP instructions and `deploy_app` errors say exactly what to fix. S8's skill adds the build rules.
- **Risk:** apps share one origin in the skeleton, so they share `localStorage` and can read each other's data. Any deployed app's script can also call `/graphql` on that origin and deploy or remove apps; the custom header doesn't stop this, since a same-origin script can send it. → This is accepted for the skeleton (no security layers yet). Per-app origins, in the later slices, close both.
- **Risk:** a web page in the laptop's browser forges requests to the store's `localhost` API (cross-site request forgery), or reaches it through DNS rebinding. → S1 checks the `Host` header (`localhost` or `127.0.0.1`, with or without the port; from S4, also the `ts.net` name, with or without the port) and requires a custom request header (for example `X-Humhive: 1`) on every GraphQL call, uploads included.
- **Risk:** before the owner's first Tailscale login, the store page (with the login link, D39) is reachable only on `localhost`: the tailnet listener isn't up yet. Web pages can't read it (the `Host` check and the `X-Humhive` header), but other OS users on the same machine can reach `localhost`, and whoever logs in through the link first claims the node for their tailnet. → Accepted: it's the same trust the store already gives `localhost` callers, who can deploy apps. The link is only watched while the store first joins; a re-login after the node's key expires is a later slice (staying on the tailnet after a logout).
- **Risk:** Flutter has no Linux arm64 SDK (D20), so an arm64 sandbox (say, on an Apple silicon Mac) can't run the Flutter checks. → CI runs them on amd64; on arm64, run them on the host.
- **Risk:** Claude Code hides tool output from the user, and when a result has `structuredContent` it gives the model only that, not the text. → The tools reply with text only (D38), and the reply's note, the MCP instructions and the skill tell Claude to paste the message for the user into its answer (D37). The fallback is the store page's QR codes (S6b).

## Interfaces

- **GraphQL (the one contract):**
  - `deployApp(file: Upload)` adds a new app and returns its slug, name and link (D12). S7 adds an optional `slug` argument: an existing slug updates that app, an unknown one is an error;
  - `apps` lists them;
  - `removeApp(slug)` removes one, from S7.
  - Every call needs the custom header (for example `X-Humhive: 1`) and an allowed `Host`.
- **MCP tools:**
  - `deploy_app(path)` takes the path of the HTML file Claude wrote (D11). S7 adds an optional `slug` (D12);
  - `list_apps` lists the apps with their slugs and links;
  - `remove_app(slug)`, from S7, annotated as destructive.
- **What a reply contains:**
  - The app's slug and link (`localhost` before S4, `ts.net` from S4, per D13).
  - A terminal QR code of the link, from S4.
  - The store page's address, from S6b.
  - It's all text: the MCP tools have no output schema or structured content (D38).
- **HTTP:**
  - `/apps/<slug>/` serves the app;
  - `/apps/<slug>/manifest.webmanifest`, `/apps/<slug>/icon-192.png` and `/apps/<slug>/icon-512.png`, from S5;
  - `/` serves the Flutter store page, from S6b;
  - `/graphql` is the API.

## Slices

- [x] **S1: deploy over the API and open on the laptop** (thinnest path that proves the idea)
  - Aim:
    - `humhive serve` stores an uploaded HTML file and serves it at `http://localhost:4747/apps/<slug>/`, through the GraphQL schema (`deployApp`, `apps`). The slug comes from `<title>`; a duplicate title gets a suffixed slug, and HTML without a `<title>` is rejected with an error asking for one (D12). The schema has no `slug` argument yet.
    - Storage is in SQLite, with an in-memory mode for tests. Clock and IDs sit behind ports.
    - The API rejects a request whose `Host` isn't `localhost` or `127.0.0.1` (with or without the port), and a GraphQL call (uploads included) without the custom header.
    - One godog scenario: "a new app gets its own address".
    - One Rake task (for example `rake go:cover`) runs the tests with `-coverpkg=./...`, so the godog scenarios count, and fails below 100% of statements or of branches (using the branch tool chosen here). CI runs it.
  - Areas:
    - the root Go module (see "Starting S1"), with the `humhive` command, the core, `schema.graphql` and the godog features;
    - a root `.gitignore` (with `bin/`);
    - `lefthook.yml` (a `go vet` entry for the root module, whose globs then left out the spike's module);
    - `rakelib/` (the coverage task, its class in `rakelib/lib/humhive/` and a spec in `rakelib/test/`);
    - `.github/workflows/ci.yml`: a new output on the `changes` job's paths-filter (for the root Go module's files, then leaving out the spike's), a job that runs the coverage task when it changes, that job added to `ci.needs`, and added to the `$may_skip` list in the gate's jq expression;
    - `mise.toml` and `mise.lock`, if the branch coverage tool is pinned;
    - `.sandbox/humhive/humhive.yaml` (allow `proxy.golang.org` and `sum.golang.org`), `.sandbox/humhive/files/setup.sh` (a `go mod download` step), `rakelib/lib/humhive/sandbox_smoke_test.rb` and `.sandbox/README.md` (they say Go modules have no dependencies).
  - Done check:
    - `rake go:cover` passes at 100% statements and branches;
    - a unit test shows `localhost` and `127.0.0.1` are accepted with and without the port, and that a wrong `Host` and a missing custom header are both rejected;
    - a unit test shows HTML without a `<title>` gets the error asking for one;
    - on the host, not in the sandbox: `humhive serve`, then a GraphQL multipart upload with `curl`, returns a link that opens the app in the laptop's browser;
    - the CI `ci` check is green.
  - Depends on: none. Rests on [A2].
- [x] **S2: Claude Code deploys an app**
  - Aim:
    - `humhive mcp` is a stdio MCP server with `deploy_app` (taking a path, D11) and `list_apps`. It calls the store's GraphQL API on `localhost`.
    - Its server instructions tell Claude to build a single HTML file, write it to disk and deploy it by path.
  - Areas: the `humhive` command (the `mcp` subcommand), and an MCP adapter that is a GraphQL client.
  - Done check:
    - a Go test drives the MCP server over stdio as a client would: `deploy_app`, then `list_apps`, shows the app;
    - manually, after `claude mcp add humhive -- humhive mcp`, asking Claude Code to "build me a todo app and deploy it" returns a link that opens.
  - Depends on: S1.
- [x] **Spike S3: does tsnet work under test, and what does a real login look like?** (timebox: 1 day)
  - Result: [tsnet spike](../docs/spike-findings.md#tsnet-spike).
  - Output: a written finding (since condensed into [spike-findings.md](../docs/spike-findings.md#tsnet-spike)), with no code kept. It covers:
    - running a tsnet node against `testcontrol` inside `go test`;
    - what the first-run login and certificate fetch need on a real tailnet;
    - what the sandbox's network allowlist needs.
  - Unblocks: S4. Rests on [A2], [A3].
- [x] **S4: the phone opens the app over the tailnet**
  - Result (13 Dec 2026): on the laptop, the first `humhive serve` printed the Tailscale login link, and a restart needed no login. `curl https://humhive.<tailnet>.ts.net/apps/todo-2/` worked without `-k`, and the iPhone opened the app from the QR code. `rake go:cover` is at 100% of statements and branches, the tsnet adapter included (D23–D26). In Claude Code the QR code showed only once the user asked Claude for it, as the tool output was collapsed (a risk named under "Assumptions and risks"). The MCP instructions and `deploy_app`'s description now tell Claude to copy the QR code into its answer in a code block; check that in the next real run. (Later runs found the cause: Claude Code gave the model only the structured result, so Claude never had the QR code; fixed by D37 and D38.)
  - Aim:
    - a tailnet port, with a tsnet adapter and a fake; tsnet state at `$XDG_STATE_HOME/humhive/tsnet/`;
    - on first start, `humhive serve` prints the Tailscale login link to stderr (S8 later shows it in the service log and on the store page);
    - the store also serves over HTTPS on `humhive.<tailnet>.ts.net`, with the `ts.net` certificate, and the `Host` check allows that name, with or without the port;
    - the links returned by the API and the MCP are the `ts.net` link only (D13);
    - the MCP replies include a terminal QR code of the link.
  - Areas: the tailnet port and its adapter; the link building in the core; the MCP reply.
  - Done check:
    - `rake go:cover` still shows 100%, with the adapter tested against `testcontrol`;
    - from the laptop, `curl https://humhive.<tailnet>.ts.net/apps/<slug>/` succeeds without `-k`;
    - a Go test checks that the MCP tool result contains the QR code and the `ts.net` link, and that the `ts.net` `Host` is accepted with and without the port;
    - the iPhone, on the tailnet, opens the link, from the QR code if Claude Code shows it, otherwise by typing it.
  - Depends on: S2, S3. Rests on [A1], [A2], [A3].
- [x] **S5: it looks like a real app on the phone**
  - Result (13 Dec 2026): on the iPhone, over the `ts.net` link, Add to Home Screen proposed the name "Todo" and showed the generated letter icon, and a todo was still there after swiping the home-screen app away and reopening it.
  - Aim:
    - when serving an app, the store injects a web manifest link and `<link rel="apple-touch-icon">`, with a generated icon;
    - the manifest is per app: `id`, `start_url` and `scope` are all `/apps/<slug>/`; `name` is the full `<title>` and `short_name` is the title cut to 12 characters (D15).
  - Areas: the packaging in the core; HTTP serving of the manifest and the icon.
  - Done check:
    - unit tests cover the injection, including HTML with no `<head>` (HTML without a `<title>` is rejected at deploy, D12), at 100%;
    - on the iPhone, Add to Home Screen proposes the title cut to 12 characters (as seen in the spike) and shows the icon;
    - data check: add a todo, swipe the home-screen app away, reopen it, and the todo is still there (apps served at top level keep their data on iPhone, per the [storage finding](../docs/spike-findings.md#storage-on-iphone)).
  - Depends on: S1 for the injection; the iPhone checks wait for S4.
  - Status: the code and tests are done. Serving an app injects `<link rel="manifest">` and `<link rel="apple-touch-icon">` after `<head>` (or where the head would start), and the store serves the manifest and the icons (D19).
- [x] **S6a: the store page in Flutter**
  - Aim:
    - Flutter pinned in `mise.toml` (with `mise.lock`, and its download hosts in the sandbox allowlist);
    - a Flutter project with a GraphQL client generated from the same schema, sending the custom header;
    - a page listing every app with its link and a QR code.
  - Areas: a new Flutter project; `mise.toml` and `mise.lock`; `.sandbox/humhive/humhive.yaml`; a CI job for the widget tests (with its paths-filter output, `ci.needs` and `$may_skip` entries).
  - Done check:
    - the Flutter widget tests pass at 100% line coverage, in CI too.
  - Depends on: S1. Rests on [A2].
- [x] **S6b: the store serves the page, tested end to end**
  - Result (15 Dec 2026): built with `rake build`, `humhive serve` printed the store page's address, and the laptop's browser showed the store page at `https://humhive.<tailnet>.ts.net/` with each app's link and QR code. The iPhone's camera scanned two apps' QR codes from the laptop's screen and both opened; the store page itself also loaded in Safari on the iPhone and listed the apps. `rake go:cover` is at 100% with and without `-tags e2e`, and the Playwright test passes in Chromium and WebKit (iPhone 15) in CI.
  - Aim:
    - the store serves the Flutter web build at `/`. Decide between `go:embed` (with a placeholder build so CI can compile without Flutter) and serving a directory, and record the choice as a delegated decision;
    - a test-only build (Go build tag) that swaps in the fake tailnet, serves on a local listener and builds its links from that listener, so Playwright can open them;
    - Playwright tests against that test build.
  - Areas: the store's HTTP serving of the build; the test build tag; a Playwright suite; a CI job for it (paths-filter output, `ci.needs`, `$may_skip`).
  - Done check:
    - a Playwright test against the test build with the fake tailnet sees a deployed app listed;
    - `rake go:cover` still shows 100%; it also runs with the test build tag, so the tagged code counts;
    - the iPhone scans a QR code from the laptop's screen and opens the app.
  - Depends on: S6a, S4.
- [x] **S7: update and remove**
  - Aim:
    - `deployApp` and `deploy_app` get an optional `slug` argument: an existing slug replaces that app and keeps its link (the old version is kept, ready for a later restore), and an unknown slug is an error ("no app with that slug; omit slug to create one") (D12);
    - `removeApp` and the MCP tool `remove_app` (annotated as destructive);
    - the MCP instructions tell Claude to get the slug from `list_apps` or the deploy reply to update an app;
    - the store page shows the change after a reload (live updates come later).
  - Areas: the core, the schema, the MCP tools, the Flutter list; godog scenarios.
  - Done check:
    - godog scenarios for "deploying with a slug keeps the link", "an unknown slug is an error" and "remove takes it off the list" pass; Go coverage stays at 100% statements and branches, and Flutter coverage at 100% lines;
    - in Claude Code, "change the colour" updates the app at the same link, and "remove it" removes it from the store page.
  - Depends on: S2, S6b.
- [x] **S8: `humhive install` and the skill**
  - Result (16 Dec 2026): the install and skill part passed. On a clean Linux user account, `humhive install` set everything up, the Tailscale login link was in `journalctl --user -u humhive`, and the store joined the tailnet as `humhive-1`. The first run's answer had the link but no QR code or store page; Ctrl+O showed only the structured `{link, name, slug}` (fixed by D38). After a reinstall, a fresh Claude Code session ran the whole loop in "Done when": the link, QR code and store page in Claude's answer, the link opening on the laptop, the iPhone adding the app to the Home Screen from the QR code, "change the colour" at the same link, and "remove it". `rake go:cover` is at 100%. The store page's login banner (D39) then came in; the clean-account run covered the Tailscale login from the service log, but the banner wasn't checked on a real tailnet.
  - Aim: `humhive install` does four things:
    - copies the binary to `~/.local/bin/humhive`: to a temporary file first, then renamed into place, so a running copy doesn't cause "text file busy";
    - registers the MCP server with Claude Code: `claude mcp add --scope user humhive -- <abs path> mcp`, with the absolute path of the copied binary;
    - installs a minimal skill at `~/.claude/skills/humhive/SKILL.md` with the build rules (one HTML file, `localStorage`, a `<title>`, deploy with `deploy_app`);
    - sets up a systemd user service for `humhive serve`, using the same absolute path, and restarts it after the binary is replaced.
      The unit sets a restart delay (for example `RestartSec`), as `humhive serve` exits when the tailnet fails (D24).

    On first start, the store shows the Tailscale login link, in the service log and on the store page.
  - Areas: the `install` subcommand, the skill file, the systemd unit; tests with the filesystem and the `claude` CLI behind fakes. The binary to install is built with `rake build`, so it has the store page (D27).
  - Done check:
    - `rake go:cover` still shows 100%;
    - on a clean Linux user account, `humhive install`, then the Tailscale login, then a fresh Claude Code session runs the full loop in "Done when".
  - Depends on: S7.
- [x] **S9: end-to-end proof and the docs**
  - Result (16 Dec 2026): the full-loop Playwright test (#26) deploys an app through GraphQL, sees it on the store page, opens it, updates it at the same link and removes it, and passes in Chromium and WebKit (iPhone 15) in CI. The README and BRAINSTORM.md now describe the running skeleton: the README's status and install steps, and BRAINSTORM's "What runs today", decisions table (D1–D15 and D35–D39), skill, MCP replies, login banner, testing rule and later slices.
  - Aim:
    - one Playwright test of the whole loop against the test build with the fake tailnet: deploy through GraphQL, see the app on the store page, open it, update it, remove it. The MCP side rests on S2's Go stdio test;
    - BRAINSTORM.md and the README record this plan's decisions: the assistant (MCP) is the main path, drag and drop is deferred, Claude Code and Linux come first, and the skeleton leaves out the security layers;
    - BRAINSTORM.md also records: the frontend moving to a web build (D8); one shared origin for now (D3); a new "First build" row in place of "The drop page"; the deploy paths (Claude Code through MCP); and the iPhone spike results;
    - the README's "idea phase" status changes.
  - Areas: the end-to-end suite, BRAINSTORM.md, README.md.
  - Done check:
    - CI's `ci` check is green with the end-to-end job;
    - BRAINSTORM's decisions table reflects D1 to D15, and the checklist under "Decisions and next steps" points to the later slices below;
    - the README's status section no longer says "idea phase" or "no code yet".
  - Depends on: S8.

## Scope decisions moved from BRAINSTORM

These were the first build's scope rows in BRAINSTORM's decisions table, moved here on 18 Dec 2026. This plan already says each of them:

- **First platform and assistant:** D1. Claude desktop on macOS and Windows, ChatGPT, Grok and Gemini come later ([Later slices](#later-slices-agreed-out-of-scope-for-this-plan)).
- **When the first build is done:** D9; offline comes later ([Later slices](#later-slices-agreed-out-of-scope-for-this-plan)).
- **First build:** the [Outcome](#outcome). It is built on the [full code design](../docs/code-design.md), without the security layers, which come in [later slices](#later-slices-agreed-out-of-scope-for-this-plan).
- **The Tailscale login link:** D39, and the service log in D35. Only the first join is watched; a later logout is a later slice ("Staying on the tailnet after a logout").
- **What the store does to an app, for now:** D4, with the manifest names in D15.
- **App identity:** D12.

## First workflow moved from BRAINSTORM

BRAINSTORM's "First workflow" section and the last paragraph of its "What the iPhone showed" (the skeleton's own iPhone checks) moved here on 19 Dec 2026. This plan already says most of them: the loop and its done check are the [Outcome](#outcome), Claude Code on Linux first is D1, how the loop was proven is in S2's done check and the S8 and S9 results, and the iPhone checks are in the S4, S5 and S6b results. What it didn't have:

```
 The assistant deploys; the phone opens the app over the tailnet

 ┌─ Laptop (Linux) ──────────────────────────┐
 │                                           │
 │  Claude Code                              │
 │  "build me a todo app and put it on my    │
 │   phone"                                  │
 │        │ starts it, over stdio            │
 │        ▼                                  │
 │  humhive mcp                              │
 │  deploy_app, list_apps, remove_app        │
 │        │ GraphQL on localhost             │
 │        ▼                                  │
 │  humhive serve (systemd user service)     │
 │  stores apps, serves them and the store   │
 │  page, joins the tailnet as one node      │
 │                                           │
 └────────┬──────────────────────────────────┘
          │ tailnet HTTPS
          │ https://humhive.<tailnet>.ts.net/apps/<slug>/
          ▼
 ┌─ iPhone, and the laptop's browser ────────┐
 │  scan the QR code, Add to Home Screen,    │
 │  open the app                             │
 └───────────────────────────────────────────┘
```

The skeleton serves apps at top level, with no wrapper or frame, so it does not hit the [storage finding](../docs/spike-findings.md#storage-on-iphone).

## Later slices (agreed out of scope for this plan)

These are now tracked in the [roadmap](../ROADMAP.md).

- **More assistants and platforms:** Claude desktop on macOS and Windows; ChatGPT, Grok and Gemini. Find out whether each can call a local tool, or needs a public deploy endpoint, which [ADR 0004](../docs/adr/0004-no-public-deploy-endpoint.md) currently defers. Claude desktop runs the same stdio `humhive mcp`; it will need an inline `html` argument besides `path`, as it can't write files out of the box, and an install route: a config entry or an `.mcpb` Desktop Extension.
- **iPhone storage:** make the app frame's data last on iPhone once the wrapper and frame return ([storage result](../docs/spike-findings.md#storage-on-iphone)). The candidates are:
  - the wrapper keeps the data;
  - the Storage Access API;
  - different names for the wrapper and the frame.
- **Security layers** (the first of them, with family use, are in the [family security plan](family-security-layers.md)):
  - each app on its own origins ([step 6](../docs/architecture.md#the-original-target-drop-an-html-file): per-app names, and how they're authorised);
  - the CSP with inline-script hashes (built in the family plan's S6, with inline scripts as same-origin files, [ADR 0031](../docs/adr/0031-inline-scripts-are-served-as-same-origin-files.md));
  - the sandboxed frame and wrapper (setup b);
  - the dependency allowlist and vendoring;
  - the upload checks (WebRTC, resource hints, cookies);
  - the store's cookie rules;
  - sharing (Just me or Family), with tailnet callers identified by Tailscale WhoIs.
- **Staying on the tailnet after a logout:** today the store only watches the Tailscale login while it first joins. If the machine is later deleted from the Tailscale admin console, or its key expires, `humhive serve` keeps serving on `localhost` and keeps giving out its `ts.net` links. Those links no longer work, no new login link is made (tsnet only starts a login at startup), and nothing tells the owner until a restart. The store should watch the node's state for as long as it runs. When it sees the node needs a login again, it clears its `ts.net` name (apps get no link), starts the login itself (for example with `LocalClient.StartLoginInteractive`), prints the resulting link and shows it on the store page (D39's banner), and rejoins once logged in. If the node comes back under another name (for example `humhive-1`, because the name is taken), every app link and QR code changes, and icons already on a Home Screen keep the old name and stop working.
- **Offline:** service workers, cache first and then refresh, as decided in [ADR 0011](../docs/adr/0011-offline-cache-first-then-refresh.md).
- **Smaller page downloads:** serve the store page's files pre-compressed (gzip or Brotli, built by `rake page:build`).
- **Live updates** on the store page.
- **Drag and drop**, the tray app, and the other deploy paths.

## Open questions

None open.

## Change log

- 13 Dec 2026: Plan agreed.
- 13 Dec 2026: revised after review (D11–D15, S6 split)
- 13 Dec 2026: second review fixes
- 13 Dec 2026: D16 (gobco for branch coverage, resolving that open question) and D17 (slug rules), decided in S1
- 13 Dec 2026: S1 built: `humhive serve`, the GraphQL deploy API with its Host and header guards, the godog scenario and `rake go:cover` (gobco), in CI and the sandbox
- 13 Dec 2026: Spike S3 done (tsnet)
- 13 Dec 2026: S2 built: `humhive mcp` (D18). The stdio MCP transport reached 100% coverage, so it needs no exception. The manual check passed: Claude Code built a todo app, deployed it and returned a link that opens
- 13 Dec 2026: D19 (home-screen icon); S5 code and tests done, its iPhone checks wait for S4
- 13 Dec 2026: D20 (Flutter 3.50.3 and graphql_codegen, answering that open question), D21 (the store page's shape) and D22 (the Flutter coverage rule), decided in S6a
- 13 Dec 2026: S6a built: Flutter 3.50.3 in mise and the sandbox, the store page in `frontend/` with its generated GraphQL client, `rake flutter:cover` at 100% of lines, and `flutter.yml` in CI
- 13 Dec 2026: S4 built: the store joins the tailnet through tsnet and serves there over HTTPS, links are `ts.net` only, and `deploy_app` replies with a terminal QR code (D23–D26). The tsnet adapter reached 100% of statements and branches against `testcontrol`, so it needs no D7 exception (resolving that open question). The real-tailnet checks passed; the QR code showed in Claude Code only on request, so the MCP instructions now ask Claude to show it
- 13 Dec 2026: S5's iPhone checks passed (name, icon and data kept), so S5 is done
- 14 Dec 2026: D30–D33 (kept versions, update and remove in the API, removal deleting kept versions, and the MCP tools), decided in S7. S7's code and tests are done: `deployApp` and `deploy_app` take an optional slug, and `removeApp` and `remove_app` remove an app. Its Claude Code check is still to do
- 15 Dec 2026: S6b built: the store serves the Flutter page from the binary (`rake build`, D27–D29), CanvasKit bundled, an `e2e` build with a local fake tailnet for Playwright (Chromium and WebKit), and MCP replies give the store page's address. The iPhone opened apps from the page's QR codes
- 15 Dec 2026: Fix: clicking an app's link on the store page also navigated the store's own tab to the app. Links are now url_launcher's `Link` opening a new tab (D34, replacing D21's `LinkOpener`), and the Playwright test checks the store's tab stays put
- 16 Dec 2026: S7's manual check passed: in Claude Code, "change the colour" updated the counter app at the same link, and "remove it" asked for permission, then took it off the store page and its link stopped opening, so S7 is done
- 16 Dec 2026: Fix: in Claude Code, Claude didn't pass on the QR code or the store page after `deploy_app`. Its reply is now a note to Claude plus a ready-to-paste message for the user, with the link, the QR code and the store page (D37)
- 16 Dec 2026: Fix: in Claude Code, Claude still didn't pass on the QR code or the store page after `deploy_app`, because Claude Code gave the model only the tools' structured results. The MCP tools now reply with text only, with no output schema or structured content (D38)
- 16 Dec 2026: S8's manual check passed for install and the skill (D35–D38): on a clean account, the whole loop ran in Claude Code, with the link, QR code and store page in Claude's answer. S8 stays open until the store page shows the login link
- 16 Dec 2026: D39 (the login link in the API and on the store page, cleared on join, the page asking again until the store has joined) and D40 (the e2e build's fake login), decided in S8. The store page shows the Tailscale login link while the store waits for the login, and a Playwright test logs a second e2e store in through a fake login page
- 16 Dec 2026: Later slice added: staying on the tailnet after a logout (the store only watches the Tailscale login while it first joins)
- 16 Dec 2026: S8 is done: `humhive install`, the skill and the store page's login link. The clean-account run covered the Tailscale login from the service log; the store page's login banner wasn't checked on a real tailnet
- 16 Dec 2026: S9 is done: the full-loop Playwright test passes in Chromium and WebKit in CI, and the README and BRAINSTORM.md describe what the skeleton runs and how to install it. This plan's slices are all done
- 18 Dec 2026: BRAINSTORM's scope rows ("First platform and assistant", "When the first build is done", "First build", "The Tailscale login link", "What the store does to an app, for now", "App identity") moved here as "Scope decisions moved from BRAINSTORM", each pointing to the D-number or section that already says it (split plan S3)
- 19 Dec 2026: BRAINSTORM's "First workflow" and the skeleton's iPhone checks moved here as "First workflow moved from BRAINSTORM", where this plan didn't already say them (the loop's diagram, and that apps served at top level don't hit the iPhone storage finding); the later slices now point to `ROADMAP.md`, and D15 to the architecture doc (split plan S9)
- 19 Dec 2026: D36's skill description narrowed to small single-page apps for the user, not work on an existing codebase or project, so it doesn't load for ordinary coding work; the skill's steps tightened after an audit against Anthropic's skill best practices
