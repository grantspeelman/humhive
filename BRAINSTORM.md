# Humhive — how it works

Brainstorm notes · 3 Dec 2026, revised 16 Dec 2026 · a first skeleton runs; most of what follows is still the design, not what runs today

## First workflow: ask the assistant, open the app on a phone

The first build is a running skeleton: one loop from installing the store to opening an app on a phone, with the assistant doing the deploying. It runs with Claude Code on Linux (Omarchy) first; other assistants and platforms come later. The full plan, with its decisions and slices, is [the first workflow plan](plans/first-workflow-skeleton.md).

**Done when,** in a fresh Claude Code session on the laptop, after `humhive install`:

1. "build me a todo app and put it on my phone" → Claude builds it, deploys it and replies with a link and QR code.
2. The link opens on the laptop.
3. The iPhone scans the QR code and adds the app to the Home Screen with its own name and icon.
4. "change the colour" → Claude redeploys the app with its slug, which updates it at the same link.
5. "remove it" removes it.

The store page lists the apps throughout.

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

The whole loop runs. On a clean Linux user account, `humhive install`, the Tailscale login and a fresh Claude Code session ran every step above, on the laptop and the iPhone. A Playwright test runs the loop through the store's API and page in CI (deploy, see it on the store page, open it, update it, remove it), in Chromium and WebKit, and a Go test drives the MCP server over stdio. Each slice was also checked by hand; see the plan's slice results.

### What the iPhone showed

The packaging spike was repeated by hand in Safari on an iPhone 14 (iOS 27.2.1), over Tailscale, on 12 and 13 Dec 2026, with the [iPhone guide](https://github.com/grantspeelman/humhive/blob/bd56134266bbfa8fd672ffe158803cc8c4957038/docs/spikes/iphone.md). It ran the spike's own server with setup (b), not the skeleton.

- **Data in the app frame does not last ([storage finding](docs/spike-findings.md#storage-on-iphone)).** This is the main finding. Data an app saves inside the wrapper's frame is lost when Safari or the home-screen app is closed, online too. The same app opened at top level keeps its data. The likely cause, not proven, is that Safari keeps the frame's storage partitioned under the wrapper and in memory only. So setup (b) as built does not keep users' data on iPhone. The options (the wrapper holds the data, the Storage Access API, different names for the wrapper and frame) are untested, and are a later slice.
- **Apps work ([Q2 on the iPhone](docs/spike-findings.md#do-the-apps-still-work-q2)).** All five required sample apps rendered and did their main action in the sandboxed frame, with the hash-based `script-src` and no CSP report. `allow-forms` and `allow-modals` work as decided: `confirm()` and the print sheet showed.
- **Install and offline ([Q3 on the iPhone](docs/spike-findings.md#install-and-offline-q3)).** The one app tried installed with the 12-character `short_name` and opened full screen, and opened from the cache in Airplane Mode, but without its data (the storage finding). iOS shows its own offline alert over the app.
- **A malicious app ([Q4 on the iPhone](docs/spike-findings.md#data-leaks-q4)).** On the short list (25 of 80 channels), the CSP and sandbox stopped every request, load, pop-up, top-level navigation, external scheme and download. Data still got out through WebRTC and host-name lookups, as in Chromium, but by fewer host-name routes: resource hints and tapped links, not blocked frame navigations or form posts. The Q4 decisions hold on the iPhone.
- **Backups ([backup save on the iPhone](docs/spike-findings.md#backup-save)).** The wrapper's direct save and its share-sheet fallback both work, in a Safari tab and in a home-screen app, and restore from the app's file picker worked. While the frame loses its data, a backup in Files is the only copy that lasts.

The skeleton serves apps at top level, with no wrapper or frame, so it does not hit the storage finding. Its own iPhone checks passed. The iPhone opened an app over the tailnet from its QR code, and Add to Home Screen proposed the app's name and showed its generated icon. A todo was still there after the home-screen app was swiped away and reopened. The camera opened apps from the store page's QR codes, and the store page loaded in Safari.

## Decisions and next steps

The settled decisions are now architecture decision records, listed in [the ADR index](docs/adr/README.md). The first build's scope rows moved to [the first workflow plan](plans/first-workflow-skeleton.md#scope-decisions-moved-from-brainstorm).

Moved out of the decisions table, waiting for its new home (the roadmap doesn't exist yet):

- **CDN allowlist** (headed for `ROADMAP.md`; its ADR is written when the allowlist is built): Measure what real apps from claude.ai, ChatGPT and Grok load first, then allow from charts (Chart.js, D3), styling (Tailwind) and UI frameworks (React, Alpine.js)

**Leaning towards: Go + Flutter as the approved stack for backend apps** (the later-version tier). It is the same stack the store itself is built in, so its templates, testing levels and coverage rules can be reused for the apps users build.

- [x] Spike packaging ([step 5](docs/architecture.md#the-original-target-drop-an-html-file)): real apps from claude.ai, ChatGPT and Grok under the CSP and sandboxed frame, in desktop Chromium ([Q2](docs/spike-findings.md#do-the-apps-still-work-q2), [Q3](docs/spike-findings.md#install-and-offline-q3), [Q4](docs/spike-findings.md#data-leaks-q4), [backup](docs/spike-findings.md#backup-save)) and on the iPhone ([Q2](docs/spike-findings.md#do-the-apps-still-work-q2), [Q3](docs/spike-findings.md#install-and-offline-q3), [Q4](docs/spike-findings.md#data-leaks-q4), [backup](docs/spike-findings.md#backup-save), [storage](docs/spike-findings.md#storage-on-iphone)), with the CDN libraries they load ([static findings](docs/spike-findings.md#sample-apps-and-libraries-q1))
- [x] Build the first workflow as a running skeleton: the assistant deploys, the app opens on the laptop and the iPhone, update and remove, with `humhive install` and a Playwright test of the whole loop ([plan](plans/first-workflow-skeleton.md))
- [ ] Write the full build skill and starter HTML file from the packaging spike's findings ([draft rules](docs/spike-findings.md#build-skill-rules); approved library list, CSP, sandbox limits, no cookies); the first build installs a minimal skill
- [ ] Decide whether the upload check also flags any outside URL in a static app's file, as the [Q4 results](docs/spike-findings.md#data-leaks-q4) suggest; the library allowlist covers CDN scripts only
- [ ] Mock up the "this app was blocked" screen and its paste-back-to-the-assistant suggestion
- [ ] Prototype the QR phone onboarding and the setup checklist the store ticks, and how a user adds the build skill to claude.ai, and the [step 2](docs/architecture.md#the-original-target-drop-an-html-file) check that MagicDNS and HTTPS certificates are on, with a button that opens the admin setting (the first build has `humhive install` and the Tailscale login link)
- [ ] Test phone setup with a non-technical user (iPhone and Android) and time it

The first workflow plan's [later slices](plans/first-workflow-skeleton.md#later-slices-agreed-out-of-scope-for-this-plan), which take in what was the drop page:

- [ ] More assistants and platforms: Claude desktop on macOS and Windows; ChatGPT, Grok and Gemini. Find out whether each can call a local tool, or needs a public deploy endpoint
- [ ] iPhone storage: make the app frame's data last on iPhone once the wrapper and frame return; the candidates are the wrapper keeping the data, the Storage Access API, and different names for the wrapper and the frame ([storage finding](docs/spike-findings.md#storage-on-iphone))
- [ ] The security layers: each app on its own origins (the per-app address spike, [step 6](docs/architecture.md#the-original-target-drop-an-html-file): prove each app can get two HTTPS names on a real tailnet, wrapper and `-app` frame, for example as two tailnet nodes or with Tailscale Services; a one-click approve link vs an OAuth client minting keys for tagged nodes vs the fallback of one node with a port per app, where even host-only cookies are shared between ports); the CSP with inline-script hashes; the sandboxed frame and wrapper (setup b); the dependency allowlist and vendoring; the upload checks (WebRTC, resource hints, cookies); the store's cookie rules (`__Host-` cookies only, no cookie-based sessions, oversized `Cookie` headers tolerated, tested up to the browser's full jar size); and sharing (Just me or Family), with tailnet callers identified by Tailscale WhoIs
- [ ] Staying on the tailnet after a logout: the store only watches the Tailscale login while it first joins; it should notice when the node needs a login again (the machine deleted in the admin console, or its key expired), drop its `ts.net` links, show a new login link on the store page and rejoin
- [ ] Offline: both service workers, cache first and then refresh, with precache lists generated at upload; test an app opens at once against a host that never answers; a way to retire a deleted app's caches and worker (for example 410 → delete caches and unregister, since stale-while-revalidate serves documents from the cache whatever the host answers; the 410 arrives with the background refresh, so the app still shows on that open and is gone from the next)
- [ ] Smaller page downloads: serve the store page's files pre-compressed
- [ ] Live updates on the store page
- [ ] Drag and drop (the drop page: upload, naming, icon and the checks above), the tray app, and the other deploy paths

- [ ] Later: network-level controls against the WebRTC and host-name leaks, such as the store's devices resolving only the tailnet and known names; this would apply to all browsing on those devices, and would stop the host-name leak and WebRTC by name but not WebRTC to an IP address (untested) ([Q4 results](docs/spike-findings.md#data-leaks-q4))
- [ ] Later: agent deploy skill (pushes apps for the store to pull; separate from the build skills), backend tier in sbx with its own build skill and stack templates, data sync
- [ ] Later: Headscale as a self-hosted option for technical users; before offering it, check which of the Tailscale features the store uses (tsnet sign-in, per-app HTTPS names, Tailscale Services, sharing a machine) work with Headscale
