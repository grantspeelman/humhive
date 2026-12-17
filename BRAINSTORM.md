# Humhive — how it works

Brainstorm notes · 3 Dec 2026, revised 16 Dec 2026 · a first skeleton runs; most of what follows is still the design, not what runs today

## Overview

Humhive is a private, safe home for the apps you build with AI. Ask your assistant to put an app on it, open it on your phone, and only your devices can reach it.

Building your own software is now cheap; a personal tool takes an afternoon with an agent. What still puts people off is hosting it safely. Putting apps on a private network (a Tailscale tailnet) instead of the public internet removes the largest class of risk: drive-by scanning and attacks from strangers.

**Who it's for:** people with little technical skill who already build apps with an AI assistant, such as Claude, ChatGPT or Grok. They already talk to the assistant, so the assistant deploys the app for them. The store checks the app the same way whichever assistant built it. They should never need to know what GitHub, Docker or a terminal is. More technical users get a second tier for apps with a backend. The first build starts narrower: Claude Code on Linux (see [What runs today](#what-runs-today)).

**Design goal:** every protection is on by default and invisible. The user asks their assistant and sees one link, one QR code and, at most, one plain-English question.

**Guiding principle:** when a choice trades our effort against the user's, we take on the work. A harder build is acceptable if it removes a step, a setting or a concept from the user's path.

## What runs today

The first build is a running skeleton, planned and tracked in [the first workflow plan](plans/first-workflow-skeleton.md). In Claude Code on a Linux laptop, a user asks Claude to build an app and put it on their phone. Claude builds it and deploys it through Humhive's local MCP server, and the app opens on the laptop and on the iPhone over the tailnet. Claude can also update it and remove it. It is built on the full code design (see Code design), so later slices widen it rather than replace it.

It deliberately leaves out the security layers: the CSP, the sandboxed frame and wrapper, per-app origins, the dependency allowlist and vendoring, the upload checks, and caller identity and sharing (Tailscale WhoIs). These are still the plan and come in later slices; nothing in the skeleton should make them harder to add. Until then, every app shares one origin, so apps can read each other's saved data and any app's script can call the store's API (see Security model). Offline, drag and drop, the desktop and tray app, and other assistants and platforms also come later.

Where the sections below describe something the skeleton does not do yet, they say so.

## How it works end to end

A user goes from an idea to an app icon on their phone in a few steps, with no accounts beyond Tailscale and their assistant. Steps 1, 2, 4 and 5 run today with Claude Code; the checks in step 3 and the sharing toggle in step 4 come later.

1. **Ask.** In Claude Code, the user asks "build me a todo app and put it on my phone". Humhive's skill and its MCP server's instructions tell Claude the store's rules: one HTML file, `localStorage` for data, a `<title>` (see Supply chain).
2. **Deploy.** Claude writes the HTML file and calls the `deploy_app` tool with its path. The local MCP server (`humhive mcp`) reads the file and uploads it to the store on the same machine.
3. **Check.** The store names the app from its `<title>` and makes an icon. Later, it also checks what the app connects to: anything it can fix safely is fixed automatically, and at most one plain-English question is asked, such as keeping a safe copy of a chart library.
4. **Ready.** Claude replies with the app's private link, a QR code and the store page's address, and the store page lists it with the same. The user sees only Claude's answer, not the tool's output, so `deploy_app` replies with plain text: a note to Claude and a ready-to-paste message for the user, which Claude copies into its answer as it is (D37, D38). Later, the app also gets a "Who can open it? Just me / Family" toggle.
5. **Install.** On the phone: scan the QR code, then Share → Add to Home Screen. The app opens full screen with its own name and icon, like any other app.

To change an app, the user asks ("change the colour"): Claude redeploys it with its slug, and it updates at the same link. The store keeps the replaced version, ready for a restore that comes later. "Remove it" removes it, after Claude Code asks for permission.

**Later, drag and drop.** For people whose assistant cannot call tools, the original design stays the target. They download the app as an `.html` file, open their Humhive page and drop the file onto "Drop an app here". The brainstorm mocked up its screens (home, checking, ready, replace). Dropping a file whose name matches an existing app asks "Replace Budget?"; the link stays the same and the old version can be restored for 30 days.

## Architecture

One always-on host runs the whole store, and the only way to reach it is over the tailnet. The diagram is the target. The skeleton runs on the same laptop as Claude Code, as one tailnet node, with every app on one origin and no CSP, frame or backend tier yet (see Decisions and next steps).

```
 Apps are reachable only from inside your tailnet

 ┌─ Your tailnet: only your devices can connect ───────────────────────────┐
 │                                                                         │
 │  ┌─ Your devices ──┐                ┌─ Store host (always-on) ────────┐ │
 │  │                 │                │                                 │ │
 │  │  Phone          │                │  Humhive page                   │ │
 │  │  opens apps     │                │  upload, naming, icon, checks   │ │
 │  │                 │ tailnet HTTPS  │                                 │ │
 │  │  Laptop         │ ─────────────▶ │  Static apps                    │ │
 │  │  deploys apps   │                │  own hostname each, strict CSP  │ │
 │  │                 │                │                                 │ │
 │  └─────────────────┘                │  Backend apps in Docker sbx     │ │
 │                                     │  microVM each, no outbound net  │ │
 │                                     └────────────────▲────────────────┘ │
 └──────────────────────────────────────────────────────┼──────────────────┘
          ╳ no inbound ports                            │ host pulls new commits (outbound only)
  ┌───────────────────────┐                ┌────────────┴────────────┐
  │ Internet              │                │ Git repo                │
  │ strangers, scanners   │                │ where agents push apps  │
  └───────────────────────┘                └─────────────────────────┘
```

The internet cannot open a connection in; the host only makes outbound connections, such as pulling new commits from a git repo.

- **Two tiers.** Static HTML apps (most AI-built apps) are served directly with strict security headers. From a later version, apps with a backend run in a Docker Sandboxes microVM each, built in a separate sandbox from the one they run in.
- **Names and access.** Each app gets its own tailnet hostname (for example `budget.your-network.ts.net`) as its own tailnet node, created by the store. Tailscale grants decide who can open each app. For now the store is a single tsnet node and every app is a path on it, `https://humhive.<tailnet>.ts.net/apps/<slug>/`, with a real `ts.net` certificate; per-app names come with the security layers.
- **No LAN exposure.** sbx publishes ports on the host's loopback only, so `tailscale serve` is the only route to a backend app.

## Deploy paths

Every way into the store is a pull or happens inside the tailnet, so the store never needs a public endpoint. The assistant is the main path: users already build apps with one, so it deploys for them. Only the Claude Code path exists today.

| Path | Who uses it | How it reaches the store | Public exposure |
| --- | --- | --- | --- |
| Claude Code through a local MCP server (**exists today**) | Users building apps with Claude Code | Claude Code starts `humhive mcp`, a stdio MCP server on the same machine as the store. Its `deploy_app` tool takes the path of the HTML file Claude wrote, reads it and uploads it to the store on `localhost` | None |
| Local MCP via the Claude desktop app (later) | Users chatting with Claude | The same `humhive mcp`, started by the desktop app. It will need the HTML inline as well as by path, since the desktop app can't write files out of the box | None, but the laptop must be on |
| Drag-and-drop page (deferred) | Users whose assistant cannot call tools | Browser on a tailnet device uploads to the Humhive page | None |
| Git pull (later) | Agents (claude.ai, Claude Code) and technical users | Agent pushes to a repo; the store host watches it and pulls (poller or self-hosted runner, outbound only) | None |
| Public deploy endpoint | Not planned | An authenticated endpoint exposed with Tailscale Funnel | Yes: deferred |

Whether ChatGPT, Grok, Gemini and claude.ai can call a local tool, or would need a public deploy endpoint, is still to find out.

Whatever the path, the same checks run on the receiving side: naming, the dependency allowlist, the build sandbox and the runtime rules. The store does not trust where code came from; it checks what arrived. In the skeleton, the store only names the app and makes its icon; the other checks come with the security layers.

## Security model

The tailnet stops strangers reaching an app; the remaining protections limit what a bad app can do once it is inside. The key point: a static HTML app runs in the user's browser, not on the server, so a server sandbox alone does not protect the user.

**What the skeleton has.** Of this table, only the first row holds today: apps are reachable only on the tailnet. The rest is the plan, and comes in later slices. The skeleton also guards its local API against forged cross-site requests and DNS rebinding: it checks the `Host` header and needs a custom request header on every API call. Two risks are accepted until per-app origins arrive, since every app shares one origin: apps share `localStorage`, so one app can read another's data, and any app's script can call the store's API (`/graphql`) and deploy or remove apps, since a same-origin script can send the custom header. So, for now, Humhive is for apps the user trusts.

| Threat | What stops it |
| --- | --- |
| Strangers on the internet find and attack an app | Apps are only reachable on the tailnet; no public ports |
| A static app sends what you type to an outside server | Mostly stopped: a strict Content-Security-Policy on every app (`connect-src 'self'`, no external scripts) and the sandboxed frame block every request, load, pop-up and top-page navigation tested in Chromium (three channels could not be observed), and every one on the short list tested in iPhone Safari ([Q4 on the iPhone](docs/spike-findings.md#data-leaks-q4)). Not fully preventable: a deliberately malicious app could still leak data through WebRTC or host-name lookups, in small pieces (each piece up to about 250 characters), but as many as it likes, which nothing the store can set on the page blocks. The upload check flags apps that use WebRTC or resource hints; it catches apps that do this openly, not deliberately hidden code (host names built at run time), and not the other host-name routes (frame navigations, meta refresh, form posts, tapped links), which use no resource hint ([Q4 results](docs/spike-findings.md#data-leaks-q4)) |
| One app reads another app's saved data | Each app on its own hostnames (a wrapper origin and a separate frame origin; step 6 to prove), so the browser isolates its storage (`localStorage` and the like). Not fully for cookies: `ts.net` is on the Public Suffix List, so every host on a tailnet is one site. An app cannot read another app's host-only cookies, but it can set cookies for the whole tailnet (`Domain=`) that every other app can read and that the store and other tailnet services receive, and it can fill the cookie jar. Accepted (decided 9 Dec 2026), with mitigations: the store's cookies must be `__Host-` cookies, so apps cannot read or overwrite them, and a same-named cookie an app sets with `Domain=` cannot shadow them (cookie tossing), as it can a plain host-only cookie; neither stops eviction; the store does not depend on cookies for sign-in or sessions, so evicting them doesn't sign anyone out; it tolerates oversized `Cookie` headers rather than failing; the build skill tells apps not to use cookies and to use `localStorage`; the upload check flags `document.cookie` and `cookieStore` use (advisory only). Still accepted risk: apps exchanging data through tailnet-wide cookies, an app planting tailnet-wide cookies that other tailnet services receive, and jar flooding that breaks requests to other tailnet services that do not tolerate oversized `Cookie` headers (Humhive's own server, which serves the store and every app's wrapper and frame hosts, tolerates them; that tolerance should be tested up to the browser's full jar size when the store's cookie rules are built; [Q2 results](docs/spike-findings.md#storage-isolation)) |
| A backend app leaks data or calls home | Runs in a Docker sbx microVM with deny-by-default outbound traffic |
| A backend app attacks the host or other apps | sbx hypervisor boundary; sandboxes cannot reach each other or the host network |
| A compromised device on the tailnet reaches everything | Tailscale grants per app (Just me / Family); the store host is tagged so it cannot start connections to your other devices |
| A bad app drops a harmful file on the device | No `allow-downloads` on the app frame; only the wrapper saves backups (its rules are in the [spike findings](docs/spike-findings.md#backup-bridge)) |
| A malicious app imitates a login page | Not fully preventable; the store never asks for passwords, and the upload check flags forms that post elsewhere |

**If a user's AI assistant account is compromised:** an attacker could get a malicious app built and deployed. The CSP and sandbox stop it loading anything from, or sending anything to, the internet, though it could still leak data through WebRTC or host-name lookups (see the threat table); origin isolation stops it reading other apps' storage, including their host-only cookies, though not cookies set for the whole tailnet, since every host on a tailnet is one site (see the threat table; [Q2 results](docs/spike-findings.md#storage-isolation)), and the user sees any request for internet access as a question before it deploys. The remaining risks are misleading content inside that one app, those leaks, and the accepted cookie risks: exchanging data with other apps through tailnet-wide cookies, planting tailnet-wide cookies that other tailnet services receive, and filling the cookie jar so that requests to other tailnet services that do not tolerate oversized `Cookie` headers fail.

## Supply chain

The agent never picks dependencies freely: it builds from a small set of approved stacks, the way Omarchy's built-in app skill fixes one stack (C++ and Qt Quick) for desktop apps. Each type of app gets its own build skill and template (for static apps, a starter HTML file): v1 ships only the static one, and the backend tier gets its own build skill and stack templates.

1. **Approved stacks (templates).** Each template fixes the language, UI approach and storage, with a short vetted dependency list pinned in a lockfile and a base image pinned by digest. Stacks with strong standard libraries keep the list short.
2. **Enforced allowlist.** A deploy check compares the lockfile with the template's allowlist and stops to ask the user if anything new appears. Instructions alone are not enough; the check is what holds.
3. **Build and run in separate sandboxes.** Builds run in an sbx that can only reach package registries, so install scripts can reach nothing else. The app then runs in a separate sbx with no outbound access, or only the APIs it needs.
4. **Release-age cooldown.** Templates accept only package versions that have been public for about 7 days, using the minimum-release-age setting in tools such as pnpm, uv and Renovate.
5. **Static apps: vendor CDN libraries.** Libraries a static app loads from cdnjs or jsDelivr are fetched at upload time from the approved list, pinned with integrity hashes and served locally, so the CSP can block outside scripts entirely.
6. **Update templates, not apps.** A scheduled job refreshes each template's lockfile, runs a vulnerability scan (for example osv-scanner) and rebuilds. Apps pick up the update on their next redeploy, so there are a handful of baselines to maintain instead of every app.

Items 1–4 and 6 apply to backend stacks; item 5 applies to static apps.

**Static apps (v1): a build skill and a starter HTML file.** The starter file is a single `.html` page already set up the way the store expects, not a stack template. An agent on claude.ai or Claude Code uses the skill and the file so the app follows Humhive's rules from the start. The skill's rules come from the packaging spike; the expected ones are: approved libraries only, loaded from their approved CDN URLs (the store keeps a safe copy at upload), and no other outside requests, no WebRTC and no resource hints (such as `dns-prefetch` or `preconnect`); browser storage only (`localStorage`, no cookies), with backup only through the store's wrapper and restore through a file picker in the app; a `<title>` that becomes the app's name; and nothing that breaks inside the sandboxed frame, such as pop-ups or navigating the top page. The skill reduces failed checks and questions; it is not trusted. The store checks every upload the same way, however it was built. How a non-technical user adds the skill to claude.ai, and whether other assistants get an equivalent, is still open.

**What the skeleton has.** No templates, allowlist or vendoring yet. Claude learns the rules from the MCP server's instructions and tool descriptions, plus one minimal skill that is built into the binary and that `humhive install` writes to `~/.claude/skills/humhive/SKILL.md` (under `$CLAUDE_CONFIG_DIR` if set), replacing it on each run. It loads when the user asks to build, change or remove an app, and says: build one self-contained HTML file with no requests to other sites, keep data in `localStorage`, give it a `<title>`, deploy it with `deploy_app` by path, update an app with its slug, call `remove_app` only when asked, and paste the deploy reply's message for the user into the answer as it is (D36 in [the first workflow plan](plans/first-workflow-skeleton.md)). The fuller rules above come with the security layers.

## UX principles

The UX decides whether anyone uses the store, because the security work is invisible. Each principle below is shown in the mockups.

- **Looks like a phone home screen.** A grid of app icons with names, plus one large drop area. No settings, logs or dashboards on the front page. Today's store page is a plain list of the apps, each with its link and QR code, and has no drop area yet.
- **Adding an app is one step.** Ask the assistant to put it on the phone (or, later, drop the file); the name comes from its `<title>` and the icon is generated. Editing them comes later.
- **Feels like a real app.** The store injects a web manifest, so "Add to Home Screen" installs each app with its own icon, full screen.
- **Mistakes are easy to undo.** Replacing an app keeps its link and keeps the old version for 30 days. Today an update keeps the link and the replaced version; restoring it, and undoing a removal, come later.
- **Warnings are yes/no questions in plain English.** For example: "This app wants to load a chart tool from the internet. Keep a safe copy?" Problems the user cannot fix come with a suggestion they can paste back into the assistant that built it.
- **Sharing is one toggle.** "Who can open this? Just me / Family" maps to Tailscale grants behind the scenes.
- **The phone is the main screen.** Every ready app shows a QR code so the user can open it on their phone straight away.

## Setup and onboarding

Setup is the hardest part of the experience, so the target is one install command plus one QR code.

**Today,** on the Linux laptop that runs Claude Code: build with `rake build`, then run `bin/humhive install` (see the [README](README.md#install)). It copies the binary to `~/.local/bin/humhive`, registers the MCP server with Claude Code for the user, writes the skill and starts `humhive.service`, a systemd user service for the store; running it again upgrades (D35). On first start the store waits for a Tailscale login: the store page at `http://localhost:4747` shows a "Log in to Tailscale" banner with the link, and the link is also in `journalctl --user -u humhive`. The page checks every few seconds, so once the user has logged in the banner goes and the apps get their links without a reload (D39). After that one login the store joins the tailnet itself. The tailnet needs MagicDNS and HTTPS certificates on. The phone joins by hand with the Tailscale app, and so does the laptop, to open apps at their `ts.net` links; the store itself joins on its own. In the tsnet spike, the login was easy and the first certificate took about 37 seconds; a restart needed no new login ([tsnet results](docs/spike-findings.md#tsnet-spike)). The steps below, with the phone QR code and the checklist the store ticks, are still the target.

1. **A host.** Any always-on machine: a mini PC, an old laptop or a small server. It runs Humhive, the static app server and, for backend apps, Docker Sandboxes.
2. **Tailscale on the host.** The installer joins the host to the user's tailnet and tags it, so it can serve apps but not start connections to other devices.
3. **The phone joins.** The store shows a "scan this to add your phone" QR code that leads to the Tailscale app and sign-in.
4. **Done.** Humhive opens at its tailnet address and shows the empty home screen with the drop area.

**Platform notes for Docker Sandboxes:** `sbx` installs on macOS, Windows and Ubuntu. Long-running apps are supported with `sbx run --detach`, and published ports bind to the host's loopback, so `tailscale serve` is the only way in. Building custom sbx templates needs Docker Desktop, which is awkward on a headless Linux host; templates could be built elsewhere and pulled from a registry.

## Making the network parts simple

The goal is that a user meets the word "Tailscale" once, during setup, and never has to think about it again. The store drives every step and checks each one worked.

### Setting up the host

- **One installer per platform.** A Mac app, a Windows app and a Linux script. Each installs everything, then opens a browser for a single sign-in with an account the user already has (Google, Apple, Microsoft).
- **Decision: Tailscale is built into the store.** With Tailscale's Go library (tsnet), the store joins the tailnet itself, so the host needs no separate Tailscale app and setup is one install plus one sign-in. More work for us, one less thing for the user. This also gives each app its own HTTPS name. TSLink already works this way.
- **Later: Headscale for people who run it all themselves.** Headscale is an open-source, self-hosted replacement for Tailscale's coordination server. The Tailscale apps and tsnet (through its control URL setting) can point at it, so the store should need little change beyond where devices sign in; it also lowers lock-in to Tailscale's hosted service. The cost falls on those users: they run and maintain the control server, and lose the one sign-in with an account they already have unless they set up their own identity provider (OIDC). Some Tailscale features the plan relies on, such as Tailscale Services, sharing a machine with another tailnet and `ts.net` HTTPS names, may be missing or work differently there; that needs checking. Not in v1: the default stays Tailscale's hosted service.
- **A setup checklist the store verifies.** "Store is online ✓ · Phone connected ✓ · First app added ✓", each ticked by the store, not by the user.

### Adding a phone or laptop

1. The store shows an "Add your phone" screen with a QR code.
2. The QR code opens a short page with the Tailscale app link for that phone (App Store or Google Play) and the instruction to sign in with the same account.
3. The store detects the new device and ticks it off, then shows the next step.
4. **Make it always connected.** On iPhone, turn on Tailscale's VPN On Demand; it can connect automatically when the phone opens any `*.ts.net` address, so tapping an app icon is enough. On Android, use the system's Always-on VPN setting. The setup page shows the exact taps for each.

A laptop follows the same flow with the desktop Tailscale app.

### Family and friends

| Situation | Tailscale feature | What they see |
| --- | --- | --- |
| Family who use your apps | Share the store host with them (a link, single-use or reusable, expires after 30 days if unused) | Only the store, nothing else on your network |
| A household that shares one network | Invite them to your tailnet | Everything their access rules allow |
| Your brother runs his own store | He shares his store host with you | His store, alongside your own |

Sharing the host is the default: it is the narrowest access and needs no rules to be written.

### When the store runs on a laptop

Many users will run the store on a laptop that sleeps. The design handles that rather than requiring an always-on machine.

- **Static apps keep working offline.** The store adds a service worker to each app, so once it is on the phone's home screen it opens even while the laptop is asleep. The laptop is only needed to add or update apps. Confirmed in headless desktop Chromium, with the host stopped, for all 15 sample apps ([Q3 results](docs/spike-findings.md#install-and-offline-q3)). On the iPhone, the one app tried opened from the cache in Airplane Mode, but without its data, which the frame loses on every relaunch ([Q3 on the iPhone](docs/spike-findings.md#install-and-offline-q3)); a real asleep host is still to check. The skeleton has no service workers yet, so its apps need the laptop awake. Caveat: the service worker must not wait on the network. Against a host that accepts connections and never answers (a stand-in for an asleep one), plain network first took 90 seconds to open an app. So the service workers are cache first, then refresh (see Decisions). The skeleton cuts `short_name` to 12 characters (D15) and draws a letter icon (D19); a better `short_name` rule and real icons are still open.
- **Data stays on each device.** An offline app saves to that phone's browser storage, so a budget on the phone and on the laptop are separate copies until a sync design exists. An app can offer a JSON backup, saved through the store's wrapper, and restore it from the file.
- **Friendly offline screens.** Backend apps need the host awake. If it is not, the cached app shows "Budget's computer is asleep" instead of a browser error. If Tailscale itself is off, it says how to turn it back on. In Q3 (Chromium), a host that accepts connections and never answers (a stand-in for an asleep one) held each request about 30 seconds before it failed, so the screen should not wait for a request to fail. The cached app opens from the cache at once (cache first, then refresh; see Decisions), and the screen is shown when a refresh or backend request gets no answer ([Q3 results](docs/spike-findings.md#install-and-offline-q3)).
- **Keep awake while plugged in.** The laptop installer offers this as one setting.
- **Moving to an always-on box later.** A "Move my store" option copies apps to a new host and keeps their links.

### Opening apps from the phone

- **QR code once, home screen icon forever.** After the first scan, the user only taps the icon.
- **The store is an app too.** The store installs to the home screen as a launcher, so every app is one tap away, plus an "Add to Home Screen" guide with pictures for iPhone and Android.
- **Links never change.** Each app keeps its `ts.net` name across updates, moves and replacements, so icons keep working. Today an app keeps its `/apps/<slug>/` link across updates. A removed app's slug is free again, so a new app with the same title takes its link, and an old Home Screen icon would open the new app; that is accepted for now.

Sources: [Tailscale VPN On Demand](https://tailscale.com/docs/features/client/ios-vpn-on-demand), [sharing a machine](https://tailscale.com/docs/features/sharing), [inviting vs sharing](https://tailscale.com/docs/reference/inviting-vs-sharing).

## Prior art and building blocks

No existing product combines tailnet-only access, sandboxed runtimes, a supply-chain gate and a non-technical upload flow; the pieces exist separately.

| Project | What it does | What we take from it |
| --- | --- | --- |
| [TSLink](https://mcpservers.org/servers/tslink-md) | Private per-app addresses on a tailnet, a portal, CLI and MCP for agents | Closest match; access layer only, no install or isolation |
| [Ambit](https://www.skills.sh/toxicpine/ambit-skills/ambit-mcp) | Agent deploys to private networks on Fly.io | The "private by construction" rule: no option to go public |
| [Tailscale Services](https://tailscale.com/blog/services-ga) | Stable name and virtual IP per service, generally available since Feb 2026 | One name per app, independent of the host |
| [TSDProxy](https://almeidapaulopt.github.io/tsdproxy/docs/faq/) | Puts labelled Docker containers on a tailnet | A lighter option for plain containers |
| [Headscale](https://github.com/juanfont/headscale) | Open-source, self-hosted Tailscale coordination server | A later option for users who run everything themselves |
| [Tailscale skill](https://tailscale.com/docs/features/tailscale-skill) | Reference material for coding agents (alpha) | Useful context for the deploy skill; gives no access itself |
| [Docker Sandboxes](https://docs.docker.com/ai/sandboxes/security/isolation/) | MicroVM per sandbox, deny-by-default egress, private Docker engine | Runtime for backend apps |
| Umbrel, Runtipi, CasaOS, Cosmos | Home-server app stores for existing open-source apps | The home-screen and app-store feel |
| Coolify, Dokploy | Self-hosted Heroku-style PaaS | Deploy ergonomics; not built for agents or isolation |

Related write-up: [self-hosting agent-built apps on a Mac mini](https://metedata.substack.com/p/016-my-personal-software-journey).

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

### The original target: drop an HTML file

The brainstorm's first workflow was a loop of seven steps, built around the drop page. It is still the target for drag and drop, which is deferred with the tray app (see Decisions and next steps). The skeleton already covers parts of it: installing as a systemd user service (step 1), signing in once with tsnet (step 2), and opening the app on the phone from a QR code (step 7, online only). Dropping (step 4), checking and packaging (step 5) and per-app addresses (step 6) come later. Three shared steps carry most of the risk, so each gets a spike before it is built (steps 2 and 6 share one).

```
 Sign-in, packaging and per-app addresses are the hard parts      [!] = hard part, spike first

 SHARED STEPS                                  LINUX (OMARCHY)            WINDOWS
 ┌──────────────────────────────────────┐     ┌──────────────────────┐   ┌──────────────────────────┐
 │ 1. Install the store                 │     │ Install script or    │   │ [!] Signed installer so  │
 │ One app with Tailscale built in      │     │ AUR package; runs as │   │ SmartScreen doesn't warn;│
 │ (tsnet). No separate Tailscale.      │     │ a systemd user svc   │   │ runs as a tray app       │
 └──────────────────┬───────────────────┘     └──────────────────────┘   └──────────────────────────┘
 ┌──────────────────▼───────────────────┐     ┌──────────────────────┐   ┌──────────────────────────┐
 │ 2. Sign in once                  [!] │     │ Opens the default    │   │ Opens the default        │
 │ Browser sign-in, then check MagicDNS │     │ browser via xdg-open │   │ browser                  │
 │ and HTTPS certificates are on        │     │                      │   │                          │
 └──────────────────┬───────────────────┘     └──────────────────────┘   └──────────────────────────┘
 ┌──────────────────▼───────────────────┐
 │ 3. Add your phone                    │       same on both               same on both
 │ QR code, Tailscale app, same sign-in,│
 │ then VPN On Demand / Always-on VPN   │
 └──────────────────┬───────────────────┘
 ┌──────────────────▼───────────────────┐     ┌──────────────────────┐   ┌──────────────────────────┐
 │ 4. Drop an app                       │     │ Store page in the    │   │ Also drag onto the tray  │
 │ Drag the .html from Downloads onto   │     │ browser              │   │ icon, or right-click a   │
 │ the store page                       │     │                      │   │ file › Add to Humhive    │
 └──────────────────┬───────────────────┘     └──────────────────────┘   └──────────────────────────┘
 ┌──────────────────▼───────────────────┐
 │ 5. Check and package             [!] │       same on both               same on both
 │ Name, icon, vendor CDN libs with SRI,│
 │ inject CSP, manifest, service worker,│
 │ wrap the app in a sandboxed frame    │
 └──────────────────┬───────────────────┘
 ┌──────────────────▼───────────────────┐
 │ 6. Give it an address            [!] │       same on both               same on both
 │ Two HTTPS names per app (wrapper and │
 │ frame); authorising them needs no    │
 │ new sign-in                          │
 └──────────────────┬───────────────────┘
 ┌──────────────────▼───────────────────┐     ┌──────────────────────┐   ┌──────────────────────────┐
 │ 7. Open it on the phone              │     │ Laptop asleep: saved │   │ Offers keep-awake while  │
 │ Scan the QR code, Add to Home Screen;│     │ apps still open      │   │ plugged in               │
 │ the app keeps working offline        │     │                      │   │                          │
 └──────────────────────────────────────┘     └──────────────────────┘   └──────────────────────────┘
```

Most of the work is the same on both platforms; Windows adds work in installation, not in how apps are handled.

### The hard parts, and how to prove them

1. **Authorising each app's names (step 6).** Still open: the skeleton sidesteps it with one node and every app on one origin. Every new tailnet node or service needs authorising, and asking the user to sign in for every app breaks the one-sign-in promise. Options to test: a one-click "Approve" link per new app; an OAuth client created once, so the store can mint keys for new tagged nodes; or, as a fallback, one node with a port per app. A port is part of a browser origin, so per-port apps keep separate storage, though not cookies, which ignore ports, so even host-only cookies would be shared ([Q2 results](docs/spike-findings.md#storage-isolation)).
2. **HTTPS certificates (step 2).** Per-app HTTPS needs MagicDNS and HTTPS certificates turned on for the tailnet. The store checks both after sign-in and, if one is off, shows a single button that opens the right admin setting. Both are on for the first user's tailnet; the tsnet spike confirmed it and found a real login easy ([tsnet results](docs/spike-findings.md#tsnet-spike)). Today, if certificates are off, `humhive serve` stops with a message saying what to do; the button comes later.
3. **Packaging arbitrary AI-built HTML (step 5).** A single-file app needs inline scripts, so the CSP has to allow them (decided after Q2: by a hash of each inline script, not `'unsafe-inline'`). Protection then relies on blocking outbound requests (`connect-src`, `img-src`, `form-action`). CSP does not stop an app navigating away with data in the URL, so the app runs inside a sandboxed frame (no pop-ups, no top-level navigation) on a wrapper page whose CSP limits the frame to the app's frame origin (see the [rules from the packaging spike](docs/spike-findings.md#rules-for-the-implementation)). Test this against a set of real apps from claude.ai, ChatGPT and Grok, including whether offline caching and the manifest survive the wrapper. The packaging spike has run, in desktop Chromium ([Q2](docs/spike-findings.md#do-the-apps-still-work-q2), [Q3](docs/spike-findings.md#install-and-offline-q3), [Q4](docs/spike-findings.md#data-leaks-q4), [backup](docs/spike-findings.md#backup-save)) and on the iPhone (below); the decisions it led to are under Decisions and next steps.
4. **Windows installer trust (step 1, Windows only).** An unsigned installer triggers a SmartScreen warning, which is exactly where a non-technical user stops. Code signing has a cost, so budget for it before Windows ships.

### What the iPhone showed

The packaging spike was repeated by hand in Safari on an iPhone 14 (iOS 27.2.1), over Tailscale, on 12 and 13 Dec 2026, with the [iPhone guide](https://github.com/grantspeelman/humhive/blob/bd56134266bbfa8fd672ffe158803cc8c4957038/docs/spikes/iphone.md). It ran the spike's own server with setup (b), not the skeleton.

- **Data in the app frame does not last ([storage finding](docs/spike-findings.md#storage-on-iphone)).** This is the main finding. Data an app saves inside the wrapper's frame is lost when Safari or the home-screen app is closed, online too. The same app opened at top level keeps its data. The likely cause, not proven, is that Safari keeps the frame's storage partitioned under the wrapper and in memory only. So setup (b) as built does not keep users' data on iPhone. The options (the wrapper holds the data, the Storage Access API, different names for the wrapper and frame) are untested, and are a later slice.
- **Apps work ([Q2 on the iPhone](docs/spike-findings.md#do-the-apps-still-work-q2)).** All five required sample apps rendered and did their main action in the sandboxed frame, with the hash-based `script-src` and no CSP report. `allow-forms` and `allow-modals` work as decided: `confirm()` and the print sheet showed.
- **Install and offline ([Q3 on the iPhone](docs/spike-findings.md#install-and-offline-q3)).** The one app tried installed with the 12-character `short_name` and opened full screen, and opened from the cache in Airplane Mode, but without its data (the storage finding). iOS shows its own offline alert over the app.
- **A malicious app ([Q4 on the iPhone](docs/spike-findings.md#data-leaks-q4)).** On the short list (25 of 80 channels), the CSP and sandbox stopped every request, load, pop-up, top-level navigation, external scheme and download. Data still got out through WebRTC and host-name lookups, as in Chromium, but by fewer host-name routes: resource hints and tapped links, not blocked frame navigations or form posts. The Q4 decisions hold on the iPhone.
- **Backups ([backup save on the iPhone](docs/spike-findings.md#backup-save)).** The wrapper's direct save and its share-sheet fallback both work, in a Safari tab and in a home-screen app, and restore from the app's file picker worked. While the frame loses its data, a backup in Files is the only copy that lasts.

The skeleton serves apps at top level, with no wrapper or frame, so it does not hit the storage finding. Its own iPhone checks passed. The iPhone opened an app over the tailnet from its QR code, and Add to Home Screen proposed the app's name and showed its generated icon. A todo was still there after the home-screen app was swiped away and reopened. The camera opened apps from the store page's QR codes, and the store page loaded in Safari.

### What differs on Windows

- **Install:** a signed installer and a tray app that starts with Windows, instead of a script and a systemd user service.
- **Adding apps:** the same store page, plus dropping a file on the tray icon or right-click › Add to Humhive, since that is how Windows users expect to send a file somewhere.
- **Sleep:** an offer to keep the laptop awake while plugged in. On both platforms, apps saved to the phone still open while the host sleeps.
- **Everything else**, including the phone, packaging and addresses, is identical, because the store and its built-in Tailscale are the same program on both.

## Code design

The store is two programs sharing one GraphQL schema: a Go backend that runs as a background service, and a Flutter app that is only a client of it. The skeleton follows this design from its first slice. Every line of code is covered by tests, with external services replaced by fakes at every test level.

### Shape

- **Backend (Go).** Runs as a service that starts at login (systemd user service on Linux, startup task on Windows). It owns the store, Tailscale (tsnet) and the app server, so apps stay online when the window is closed. In the skeleton it is one `humhive` binary: `humhive serve` runs the store, and `humhive mcp` is the stdio MCP server that Claude Code starts, a client of the store's API on `localhost`.
- **Frontend (Flutter).** A Flutter web build, served by the store at its address, so the same page works on the laptop and the phone. It lists the apps with their links and QR codes. The desktop app with the tray icon, for Linux and Windows and later Mac, comes later from the same Flutter project. A phone management app later is just another client of the same API.
- **One GraphQL API for every client.** The MCP server, the store page, a future desktop or phone app, Cucumber and the end-to-end tests all call the same schema at the same endpoint. No client gets tailored queries.
- **Access by Tailscale identity.** Every request is identified by the caller's tailnet identity (WhoIs); there are no passwords or tokens. Not yet in the skeleton: it treats `localhost` and tailnet callers alike as the owner, and WhoIs comes with sharing.
- **Uploads and progress.** HTML files arrive through the GraphQL multipart upload spec (an `Upload` scalar). The checking screen gets live progress through GraphQL subscriptions. The skeleton uploads this way; subscriptions come later, with live updates on the store page.

### Libraries

| Concern | Choice | Why |
| --- | --- | --- |
| GraphQL server | gqlgen, schema-first | One `schema.graphql` is the contract; Go code is generated from it |
| Typed client | Flutter GraphQL codegen from the same schema | Type checks on both sides of the API |
| Database | modernc.org/sqlite | Pure Go (no C compiler, easy Windows builds); in-memory mode for tests |
| Cucumber | godog | Runs in-process under `go test`, so its coverage counts |
| Branch coverage | gobco (D16 of the plan) in CI | Go's own tool measures statements only |
| End-to-end | Playwright against the Flutter web build | Drives the real UI, backend and mock services together |

### Hexagonal layout

The core holds the domain logic, the GraphQL layer and SQLite. App files are stored as SQLite blobs, so the filesystem is not an external service and tests get storage in memory. Everything else sits behind a port with a real adapter and a fake.

| Port | Real adapter | Fake (Cucumber) | Mock service (end-to-end) |
| --- | --- | --- | --- |
| Tailnet: per-app names, certificates | tsnet | In-memory fake | Tailscale test control server, wrapped with a control API |
| Identity: who is calling | Tailscale WhoIs | "Given I am signed in as Gman" | Identities added through the mock's control API |
| CDN fetcher | HTTPS client | Canned library files | Mock CDN serving files set through its control API |
| Clock and IDs | System | Fixed values, for repeatable tests | Fixed values |

Each mock service is the Cucumber fake wrapped in a small HTTP control API (reset, add an identity, serve a library), so there is one fake per service and the two test levels cannot drift apart. Mock services and the backend's "point at mocks" settings exist only in test builds (Go build tags), so a released store can never be pointed at a fake.

### Testing levels

| Level | What it proves | Runs against | Coverage bar |
| --- | --- | --- | --- |
| Unit (Go) | Each part, including the real adapters and app serving (headers, sandboxed frame, offline files) | Test doubles, local test servers | 100% statements and branches |
| Cucumber (godog) | Every business scenario, through the GraphQL API | Real core, in-memory SQLite, fakes | Counts toward the 100% |
| Flutter widget tests | Every screen | A fake GraphQL client generated from the schema | 100% lines |
| End-to-end (Playwright) | 5–8 core workflows across UI, backend and served apps in a real browser | Flutter web build, real backend, mock services | Workflows, not coverage |
| Flutter desktop integration | Tray icon, drop on tray, right-click › Add to Humhive | Desktop build | The shell-only features |
| Mock services (Go) | The mocks behave as their control API promises | Unit tests | 100% statements and branches |

The serving security rules (CSP, sandboxed frame, origin isolation) are checked in unit tests against a named checklist, and the end-to-end suite proves them in a real browser, for example by dropping a deliberately malicious app and showing that its attempts to send data out are blocked wherever the CSP and sandbox can block them (WebRTC and host-name lookups are known gaps; see the Security model).

Every new business behaviour gets a godog scenario in `features/`, in the store's own language and run through the GraphQL API, alongside its unit tests, and Flutter or Playwright tests where the change reaches the page (a rule in [AGENTS.md](AGENTS.md)).

Spike code is throwaway and outside the 100% rule; it is never part of the store. Once a spike is written up in the [spike findings](docs/spike-findings.md), its code is removed and stays in git history.

**Playwright and Flutter web:** Flutter web draws onto a canvas, so the test build enables Flutter's accessibility layer (semantics) and every control gets a label. Playwright then finds controls by role and name.

### Cucumber style

Feature files describe behaviour in the store's own language, one behaviour per scenario, with no GraphQL, HTTP or database details in them. Step definitions call the real GraphQL handler in-process.

```gherkin
Feature: Add an app
  So that I can use apps I built with Claude on my phone,
  I want to add them to my Humhive.

  Background:
    Given I am signed in as "Gman"

  Scenario: A new app gets its own private address
    When I add the app "budget.html" titled "Budget"
    Then "Budget" is listed in my apps
    And "Budget" has its own private address

  Scenario: An app that loads an approved library gets a safe copy
    Given "Chart.js 4.4" is an approved library
    When I add an app that loads "Chart.js 4.4" from the internet
    Then I am asked whether to keep a safe copy of "Chart.js 4.4"

  Scenario: An app that loads an unapproved library is blocked
    When I add an app that loads "unknown-tracker.js" from the internet
    Then the app is not added
    And I am told which library was blocked
```

### Risks to prove first

- **Mock Tailscale.** End-to-end with the real tsnet adapter depends on wrapping Tailscale's test control server as a mock service. If that proves impractical, end-to-end runs with the fake tailnet adapter instead. Partly proven: tsnet runs against the test control server inside `go test` ([tsnet results](docs/spike-findings.md#tsnet-spike)). The skeleton's end-to-end build uses a local fake tailnet instead, behind a Go build tag.
- **100% on real adapters.** Cucumber only sees fakes, so the tsnet and HTTP adapters need their own tests: the fetcher against a local test server, tsnet against the test control server. Proven for the tsnet adapter, which reached 100% of statements and branches against the test control server.

## Decisions and next steps

The questions below are settled. The first rows are the design the store is heading for. The rows from "First platform and assistant" on are the first build's decisions, mostly D1 to D15 of [the first workflow plan](plans/first-workflow-skeleton.md), with a few later ones (D35 to D39) from building the install; the plan has the full list. Where they differ, the first build's rows say what runs now and the design rows say where it is going.

| Question | Decision |
| --- | --- |
| Who owns a store | One store per household; other households run their own and share apps across |
| v1 scope | Static HTML apps only; backend apps in Docker sbx come in a later version |
| Tailscale on the host | Built into the store (tsnet); no separate Tailscale app |
| App addresses | Two HTTPS names per app (wrapper and `-app` frame, for example `budget` and `budget-app`, for setup (b)); how, for example two tailnet nodes or Tailscale Services, is for step 6 |
| CDN allowlist | Measure what real apps from claude.ai, ChatGPT and Grok load first, then allow from charts (Chart.js, D3), styling (Tailwind) and UI frameworks (React, Alpine.js) |
| App data | Browser storage only in v1: each device keeps its own copy, no sync. Backups are a JSON export saved through the store's wrapper, restored from a file (saving works from an iPhone home-screen app too, [backup on the iPhone](docs/spike-findings.md#backup-save); wrapper rules in the [spike findings](docs/spike-findings.md#backup-bridge)). In desktop Chromium the wrapper's direct save and its fallback button both work, every rule held and restore from a file picker in the app worked (9 Dec 2026, [backup results](docs/spike-findings.md#backup-save)); the rules are under Backup and restore. On iPhone, data saved in the app frame is lost when Safari or the home-screen app closes ([storage finding](docs/spike-findings.md#storage-on-iphone)), which must be solved before the frame returns |
| Backup and restore | Decided 9 Dec 2026 after the [backup spike](docs/spike-findings.md#backup-save): the app hands a JSON string of at most 5 MiB (UTF-8) to the wrapper after a tap; the wrapper names the file `<app>-backup-<the user's local date>.json` with type `application/json`. "One save per tap" is approximated as one save per 5 seconds while the tap's activation lasts (Chromium: about 5 s), so a second tap within 5 s is refused, and an app can turn any tap into a saved file. The fallback (the wrapper's own "Save backup" button) also needs the tap, and ties each save to a tap on the store's button. Restore is in the app, through its own file picker; the app validates the JSON and uses `textContent` (build-skill rule 11). On the iPhone both saves and restore work, in a tab and a home-screen app, and the fallback uses the share sheet ([backup on the iPhone](docs/spike-findings.md#backup-save)) |
| Deploy paths | Pull or inside the tailnet only; no public endpoint. The assistant is the main path; drag and drop is deferred |
| Leaks the CSP and sandbox cannot block | WebRTC and host-name lookups can still get data out, in small pieces (each piece up to about 250 characters), but as many as the app likes, despite the CSP and sandbox ([Q4 results](docs/spike-findings.md#data-leaks-q4)). v1 flags at upload apps that use WebRTC (`RTCPeerConnection` and similar) or the resource hints `dns-prefetch` and `preconnect`, plus `prefetch` and `prerender` as a precaution (`prefetch` was blocked by `default-src`; `prerender` was not tested). The check catches apps that do this openly, not deliberately hidden code (host names built at run time), and not the other host-name routes (frame navigations, meta refresh, form posts, tapped links), which use no resource hint. The promise says plainly that a deliberately malicious app could still leak data this way. Network-level controls come later |
| App frame setup | Setup (b), decided 9 Dec 2026: each app gets its own wrapper origin and a separate frame origin (for example `budget` and `budget-app`), with `allow-same-origin` on the frame. The opaque-origin setup (a) is dropped: `localStorage` throws there, so 12 of 15 sample apps lost or could not save data ([Q2 results](docs/spike-findings.md#do-the-apps-still-work-q2)). That each app can get its own names with HTTPS on a real tailnet is still to be proven in the per-app address spike (step 6). On iPhone, the frame's data does not survive closing Safari or the app as built, so this setup needs one of the options in the [storage finding](docs/spike-findings.md#storage-on-iphone) |
| Inline scripts in apps | Hash-based `script-src`, decided 9 Dec 2026: the packager hashes each inline `<script>` (after the HTML parser's CRLF to LF normalisation) in place of `'unsafe-inline'`. All 15 sample apps worked, and it stops handlers injected through `innerHTML` ([Q2 results](docs/spike-findings.md#hash-based-script-src)) |
| Cookies | Every host on a tailnet is one site (`ts.net` is on the Public Suffix List), so cookies set for the whole tailnet are shared with every app, the store and other tailnet services. Accepted, decided 9 Dec 2026, with the mitigations and remaining risks in the threat table (Security model): the store's cookies must be `__Host-` (a plain host-only cookie can be shadowed by a same-named `Domain=` cookie), it does not depend on cookies for sign-in or sessions, it tolerates oversized `Cookie` headers, the build skill says no cookies, and the upload check's cookie flag is advisory ([Q2 results](docs/spike-findings.md#storage-isolation)) |
| App frame sandbox tokens | `allow-scripts`, `allow-forms` (10 of 15 sample apps need it) and `allow-modals` (7 of 15 need it for delete and print), plus `allow-same-origin` for setup (b). `allow-modals` follows from the Q4 evidence that it opens no way out and can be revisited; Q4 found `allow-forms` adds a route to the host-name leak but no new kind of channel. Confirmed in iPhone Safari on Q4's short list, where `allow-forms` added no route ([Q4 on the iPhone](docs/spike-findings.md#data-leaks-q4)) |
| Offline caching | Cache first, then refresh, decided 9 Dec 2026: vendored files and icons are cache first; documents (wrapper and app) open from the cache straight away and refresh in the background (stale-while-revalidate), so a change shows on the next open. Both service workers precache everything at install, the list generated at upload. In Q3 plain network first took 90 seconds to open an app against a host that accepts connections and never answers (a stand-in for an asleep one). This strategy itself was not tested in Q3; only network first and a 3-second timeout were ([Q3 results](docs/spike-findings.md#install-and-offline-q3)) |
| First platform and assistant | Linux (Omarchy) and Claude Code (D1). Claude desktop on macOS and Windows, ChatGPT, Grok and Gemini come later |
| Where the store runs | On the same machine as Claude Code, for now. One `humhive` binary: `humhive serve` runs the store, and `humhive mcp` is a stdio MCP server that Claude Code starts (D2) |
| How the assistant deploys | `deploy_app` takes the path of the HTML file Claude wrote; the MCP server is local, so it reads the file and uploads it (D11). Claude learns the rules from the MCP server's instructions and tool descriptions, plus one minimal `SKILL.md` (D5) |
| How apps are reached, for now | One tsnet node, with apps at `https://humhive.<tailnet>.ts.net/apps/<slug>/` and a real `ts.net` certificate; every app shares one origin (D3). Replies carry only the `ts.net` link, which the laptop opens through its own Tailscale app (D13). Accepted risk until per-app origins: apps share `localStorage`, and any app's script can call `/graphql` to deploy or remove apps |
| What the store does to an app, for now | Serves it as uploaded, plus an injected web manifest and a generated icon; the stored HTML is not changed, so nothing is injected twice. No CSP, wrapper or service worker yet (D4). `name` is the full `<title>`, and `short_name` the title cut to 12 characters (D15) |
| App identity | The slug comes from `<title>`, made unique with a suffix if taken; HTML without a `<title>` is rejected with an error asking for one. Claude updates an app by passing its slug, from the deploy reply or `list_apps` (D12) |
| Install | Build with `rake build`, then run `humhive install` as the user: it copies the binary to `~/.local/bin/humhive`, registers the MCP server with Claude Code for the user (`claude mcp add --scope user`), writes the skill and sets up `humhive.service`, a systemd user service for `humhive serve` that restarts 10 seconds after a failure. Running it again upgrades. The first run shows the Tailscale login link (D6, D27, D35) |
| The skill | One short `SKILL.md`, built into the binary and written to `~/.claude/skills/humhive/` (or `$CLAUDE_CONFIG_DIR/skills/humhive/`) by `humhive install`. It has the build rules and the deploy, update and remove steps; the MCP instructions keep the details (D36) |
| MCP replies | Text only: no output schema or structured content, as Claude Code passed only the structured result to the model ([MCP output convention](docs/conventions/mcp_output.md)). `deploy_app` replies with a note to Claude and a ready-to-paste message for the user, with the link, the QR code and the store page's address (D37, D38) |
| The Tailscale login link | Shown on the store page, in a "Log in to Tailscale" banner while the store waits for its first login, and in the service log. The page checks again until the store has joined. Only the first join is watched; a later logout is a later slice (D39) |
| Code bar | The full design under Code design, from the first slice: one GraphQL schema, ports with fakes, godog, 100% coverage, Playwright (D7). D14 sets the code's layout |
| Frontend | A Flutter web build served by the store, the same page on the laptop and the phone, listing the apps with their links and QR codes. The desktop and tray app come later (D8) |
| Who callers are | `localhost` and tailnet callers are both treated as the owner. Identifying tailnet callers with Tailscale WhoIs comes later, with sharing (D10) |
| When the first build is done | The full loop, including update and remove; offline comes later (D9) |
| First build | A running skeleton ([the first workflow plan](plans/first-workflow-skeleton.md)): Claude Code on Linux builds an app and deploys it through the local MCP server; it opens on the laptop and the iPhone over the tailnet, and Claude can update and remove it. Built on the full code design, without the security layers, which come in later slices |

**Leaning towards: Go + Flutter as the approved stack for backend apps** (the later-version tier). It is the same stack the store itself is built in, so its templates, testing levels and coverage rules can be reused for the apps users build.

- [x] Spike packaging (step 5): real apps from claude.ai, ChatGPT and Grok under the CSP and sandboxed frame, in desktop Chromium ([Q2](docs/spike-findings.md#do-the-apps-still-work-q2), [Q3](docs/spike-findings.md#install-and-offline-q3), [Q4](docs/spike-findings.md#data-leaks-q4), [backup](docs/spike-findings.md#backup-save)) and on the iPhone ([Q2](docs/spike-findings.md#do-the-apps-still-work-q2), [Q3](docs/spike-findings.md#install-and-offline-q3), [Q4](docs/spike-findings.md#data-leaks-q4), [backup](docs/spike-findings.md#backup-save), [storage](docs/spike-findings.md#storage-on-iphone)), with the CDN libraries they load ([static findings](docs/spike-findings.md#sample-apps-and-libraries-q1))
- [x] Build the first workflow as a running skeleton: the assistant deploys, the app opens on the laptop and the iPhone, update and remove, with `humhive install` and a Playwright test of the whole loop ([plan](plans/first-workflow-skeleton.md))
- [ ] Write the full build skill and starter HTML file from the packaging spike's findings ([draft rules](docs/spike-findings.md#build-skill-rules); approved library list, CSP, sandbox limits, no cookies); the first build installs a minimal skill
- [ ] Decide whether the upload check also flags any outside URL in a static app's file, as the [Q4 results](docs/spike-findings.md#data-leaks-q4) suggest; the library allowlist covers CDN scripts only
- [ ] Mock up the "this app was blocked" screen and its paste-back-to-the-assistant suggestion
- [ ] Prototype the QR phone onboarding and the setup checklist the store ticks, and how a user adds the build skill to claude.ai, and the step 2 check that MagicDNS and HTTPS certificates are on, with a button that opens the admin setting (the first build has `humhive install` and the Tailscale login link)
- [ ] Test phone setup with a non-technical user (iPhone and Android) and time it

The first workflow plan's [later slices](plans/first-workflow-skeleton.md#later-slices-agreed-out-of-scope-for-this-plan), which take in what was the drop page:

- [ ] More assistants and platforms: Claude desktop on macOS and Windows; ChatGPT, Grok and Gemini. Find out whether each can call a local tool, or needs a public deploy endpoint
- [ ] iPhone storage: make the app frame's data last on iPhone once the wrapper and frame return; the candidates are the wrapper keeping the data, the Storage Access API, and different names for the wrapper and the frame ([storage finding](docs/spike-findings.md#storage-on-iphone))
- [ ] The security layers: each app on its own origins (the per-app address spike, step 6: prove each app can get two HTTPS names on a real tailnet, wrapper and `-app` frame, for example as two tailnet nodes or with Tailscale Services; a one-click approve link vs an OAuth client minting keys for tagged nodes vs the fallback of one node with a port per app, where even host-only cookies are shared between ports); the CSP with inline-script hashes; the sandboxed frame and wrapper (setup b); the dependency allowlist and vendoring; the upload checks (WebRTC, resource hints, cookies); the store's cookie rules (`__Host-` cookies only, no cookie-based sessions, oversized `Cookie` headers tolerated, tested up to the browser's full jar size); and sharing (Just me or Family), with tailnet callers identified by Tailscale WhoIs
- [ ] Staying on the tailnet after a logout: the store only watches the Tailscale login while it first joins; it should notice when the node needs a login again (the machine deleted in the admin console, or its key expired), drop its `ts.net` links, show a new login link on the store page and rejoin
- [ ] Offline: both service workers, cache first and then refresh, with precache lists generated at upload; test an app opens at once against a host that never answers; a way to retire a deleted app's caches and worker (for example 410 → delete caches and unregister, since stale-while-revalidate serves documents from the cache whatever the host answers; the 410 arrives with the background refresh, so the app still shows on that open and is gone from the next)
- [ ] Smaller page downloads: serve the store page's files pre-compressed
- [ ] Live updates on the store page
- [ ] Drag and drop (the drop page: upload, naming, icon and the checks above), the tray app, and the other deploy paths

- [ ] Later: network-level controls against the WebRTC and host-name leaks, such as the store's devices resolving only the tailnet and known names; this would apply to all browsing on those devices, and would stop the host-name leak and WebRTC by name but not WebRTC to an IP address (untested) ([Q4 results](docs/spike-findings.md#data-leaks-q4))
- [ ] Later: agent deploy skill (pushes apps for the store to pull; separate from the build skills), backend tier in sbx with its own build skill and stack templates, data sync
- [ ] Later: Headscale as a self-hosted option for technical users; before offering it, check which of the Tailscale features the store uses (tsnet sign-in, per-app HTTPS names, Tailscale Services, sharing a machine) work with Headscale
