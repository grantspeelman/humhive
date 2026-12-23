# Architecture

How Humhive is built and where it runs. Today is what the running skeleton does; Target is the design the store is heading for. The sections follow some of [arc42](https://arc42.org)'s: Context and containers is its context and building-block view, drawn as a C4-style context and container diagram; Deploy paths and Making the network parts simple are its deployment view; The original target is its runtime view; and Risks and technical debts is its risks section, with the hard parts and how to prove them.

## Today

### What runs today

The first build is a running skeleton, planned and tracked in [the first workflow plan](../plans/first-workflow-skeleton.md). In Claude Code on a Linux laptop, a user asks Claude to build an app and put it on their phone. Claude builds it and deploys it through Humhive's local MCP server, and the app opens on the laptop and on the iPhone over the tailnet. Claude can also update it and remove it. It is built on the full code design (see [Code design](code-design.md)), so later slices widen it rather than replace it.

It deliberately leaves out most of the other security layers: the sandboxed frame and wrapper, the dependency allowlist and vendoring, and the upload checks. These are still the plan and come in later slices; nothing in the skeleton should make them harder to add. Each app is on its own origin (the [family plan's](../plans/family-security-layers.md) S5, [ADR 0028](adr/0028-each-app-is-served-on-its-future-frame-port.md)): at the root of a port of its own on the store's tailnet name, so apps can't read each other's saved data, and an app's script can't reach the store's API, which answers only on the store's own address (see the [threat model](threat-model.md#threats-and-mitigations)). Every app response carries a strict CSP and headers (S6, [ADR 0031](adr/0031-inline-scripts-are-served-as-same-origin-files.md)), whose `'self'` is the app's own port origin: an app's page runs only its own scripts and reaches only its own origin, so not the store's API nor any outside server. Caller identity and sharing are built (the [family plan's](../plans/family-security-layers.md) S1 to S3): the store knows who each caller is, through Tailscale WhoIs on the tailnet, and counts its own laptop's callers as the admin; only an app's owner or the admin can update or remove it or change who it's shared with; and each app is Just me (its owner and the admin) or Family (everyone on the tailnet), which the store enforces on every request. Offline, drag and drop, the desktop and tray app, and other assistants and platforms also come later.

The store migrates its SQLite schema with goose, through migrations built into the binary and run when it opens its database ([ADR 0026](adr/0026-schema-migrations-with-goose.md)).

Where the sections below describe something the skeleton does not do yet, they say so.

### How it works end to end

A user goes from an idea to an app icon on their phone in a few steps, with no accounts beyond Tailscale and their assistant. Steps 1, 2, 4 and 5 run today with Claude Code, with the sharing toggle of step 4 on the store page; the checks in step 3 come later.

1. **Ask.** In Claude Code, the user asks "build me a todo app and put it on my phone". Humhive's skill and its MCP server's instructions tell Claude the store's rules: one HTML file, `localStorage` for data, a `<title>` (see [Supply chain](threat-model.md#supply-chain)).
2. **Deploy.** Claude writes the HTML file and calls the `deploy_app` tool with its path. The local MCP server (`humhive mcp`) reads the file and uploads it to the store on the same machine.
3. **Check.** The store names the app from its `<title>` and makes an icon. Later, it also checks what the app connects to: anything it can fix safely is fixed automatically, and at most one plain-English question is asked, such as keeping a safe copy of a chart library.
4. **Ready.** Claude replies with the app's private link, a QR code and the store page's address, and the store page lists it with the same. The user sees only Claude's answer, not the tool's output, so `deploy_app` replies with plain text: a note to Claude and a ready-to-paste message for the user, which Claude copies into its answer as it is ([ADR 0021](adr/0021-mcp-tools-reply-with-text-only.md)). On the store page, the app also gets a toggle that shares it with the family or keeps it Just me (every new app is Just me).
5. **Install.** On the phone: scan the QR code, then Share → Add to Home Screen. The app opens full screen with its own name and icon, like any other app.

To change an app, the user asks ("change the colour"): Claude redeploys it with its slug, and it updates at the same link. The store keeps the replaced version, ready for a restore that comes later. "Remove it" removes it, after Claude Code asks for permission.

**Later, drag and drop.** For people whose assistant cannot call tools, the original design stays the target. They download the app as an `.html` file, open their Humhive page and drop the file onto "Drop an app here". The brainstorm mocked up its screens (home, checking, ready, replace). Dropping a file whose name matches an existing app asks "Replace Budget?"; the link stays the same and the old version can be restored for 30 days.

## Target

### Context and containers

One always-on host runs the whole store, and the only way to reach it is over the tailnet. The diagram is the target. The skeleton runs on the same laptop as Claude Code, as one tailnet node, with each app on a port of its own under a strict CSP, but no frame or backend tier yet (see [ADR 0028](adr/0028-each-app-is-served-on-its-future-frame-port.md) and the first plan's [D4](../plans/first-workflow-skeleton.md#decisions)).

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
- **Names and access.** Each app gets its own port on the store's one tailnet node (for example `https://humhive.<tailnet>.ts.net:8401/`, [ADR 0025](adr/0025-each-app-gets-its-own-port.md)). Tailscale decides who can reach the store's node; the store decides who can open each app, by caller identity, from the sharing kept on each app: Just me (its owner and the admin) or Family (everyone on the tailnet) ([ADR 0024](adr/0024-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md)). The store is a single tsnet node with one real `ts.net` certificate for every port. Each app is at the root of its port, on the port its frame will have once the wrapper arrives ([ADR 0028](adr/0028-each-app-is-served-on-its-future-frame-port.md)); the store opens the port's listener when the app is deployed and closes it when the app is removed. Ports come from 8400 to 8999, in order, and a port is never given out twice, even after its app is removed, so the store can add 600 apps in all. The store page and `/graphql` answer only on 443 (and on the laptop's loopback listener, which serves no apps), and an old `/apps/<slug>/` link redirects to the app's own address.
- **No LAN exposure.** sbx publishes ports on the host's loopback only, so `tailscale serve` is the only route to a backend app.

### Deploy paths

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

### Making the network parts simple

The goal is that a user meets the word "Tailscale" once, during setup, and never has to think about it again. The store drives every step and checks each one worked.

#### Setting up the host

- **One installer per platform.** A Mac app, a Windows app and a Linux script. Each installs everything, then opens a browser for a single sign-in with an account the user already has (Google, Apple, Microsoft).
- **Decision: Tailscale is built into the store.** With Tailscale's Go library (tsnet), the store joins the tailnet itself, so the host needs no separate Tailscale app and setup is one install plus one sign-in. More work for us, one less thing for the user. This also gives each app its own HTTPS name. TSLink already works this way.
- **Later: Headscale for people who run it all themselves.** Headscale is an open-source, self-hosted replacement for Tailscale's coordination server. The Tailscale apps and tsnet (through its control URL setting) can point at it, so the store should need little change beyond where devices sign in; it also lowers lock-in to Tailscale's hosted service. The cost falls on those users: they run and maintain the control server, and lose the one sign-in with an account they already have unless they set up their own identity provider (OIDC). Some Tailscale features the plan relies on, such as Tailscale Services, sharing a machine with another tailnet and `ts.net` HTTPS names, may be missing or work differently there; that needs checking. Not in v1: the default stays Tailscale's hosted service.
- **A setup checklist the store verifies.** "Store is online ✓ · Phone connected ✓ · First app added ✓", each ticked by the store, not by the user.

#### Adding a phone or laptop

1. The store shows an "Add your phone" screen with a QR code.
2. The QR code opens a short page with the Tailscale app link for that phone (App Store or Google Play) and the instruction to sign in with the same account.
3. The store detects the new device and ticks it off, then shows the next step.
4. **Make it always connected.** On iPhone, turn on Tailscale's VPN On Demand; it can connect automatically when the phone opens any `*.ts.net` address, so tapping an app icon is enough. On Android, use the system's Always-on VPN setting. The setup page shows the exact taps for each.

A laptop follows the same flow with the desktop Tailscale app.

#### Family and friends

| Situation | Tailscale feature | What they see |
| --- | --- | --- |
| Family who use your apps | Invite them to your tailnet (a link, used once, expires after 30 days if unused), then approve them | Everything on your tailnet, under Tailscale's default policy |
| Your brother runs his own store | He shares his store host with you | His store, alongside your own |

Inviting family to your tailnet is the default ([ADR 0032](adr/0032-family-use-a-standard-tailnet.md)): it needs no policy change and no rules to be written, and each person signs in as themselves, so the store knows who is calling. The store, not Tailscale, decides who opens each app: a Just me app opens only for its owner and the admin (anyone on the laptop that runs the store counts as the admin), and a Family app for everyone on the tailnet. The cost is reach: under the default policy family reach every device on your tailnet, and it theirs (see [Family on the tailnet](threat-model.md#family-on-the-tailnet)). Sharing the store host instead gives the narrowest access, but the owner chose invites ([the family plan's](../plans/family-security-layers.md) D18).

The store page's "Let someone in" walkthrough does it one step at a time, with the owner beside the family member ([the steps](ux.md#let-someone-in)): it offers one click to turn on HTTPS certificates if they're off, opens Tailscale's Users page for the invite link, shows the family member what they'll see, asks the owner to approve them ([ADR 0036](adr/0036-invited-family-wait-for-the-owners-approval.md)), notices their device join and names them ([ADR 0035](adr/0035-the-store-notices-a-join-by-comparing-the-tailnets-devices.md)), and shows the store page's QR code for their Home Screen.

#### When the store runs on a laptop

Many users will run the store on a laptop that sleeps. The design handles that rather than requiring an always-on machine.

- **Static apps keep working offline.** The store adds a service worker to each app, so once it is on the phone's home screen it opens even while the laptop is asleep. The laptop is only needed to add or update apps. Confirmed in headless desktop Chromium, with the host stopped, for all 15 sample apps ([Q3 results](spike-findings.md#install-and-offline-q3)). On the iPhone, the one app tried opened from the cache in Airplane Mode, but without its data, which the frame loses on every relaunch ([Q3 on the iPhone](spike-findings.md#install-and-offline-q3)); a real asleep host is still to check. The skeleton has no service workers yet, so its apps need the laptop awake. Caveat: the service worker must not wait on the network. Against a host that accepts connections and never answers (a stand-in for an asleep one), plain network first took 90 seconds to open an app. So the service workers are cache first, then refresh (see [ADR 0011](adr/0011-offline-cache-first-then-refresh.md)). The skeleton cuts `short_name` to 12 characters (D15) and draws a letter icon (D19); a better `short_name` rule and real icons are still open.
- **Data stays on each device.** An offline app saves to that phone's browser storage, so a budget on the phone and on the laptop are separate copies until a sync design exists. An app can offer a JSON backup, saved through the store's wrapper, and restore it from the file (see [Backup and restore](#backup-and-restore)).
- **Friendly offline screens.** Backend apps need the host awake. If it is not, the cached app shows "Budget's computer is asleep" instead of a browser error. If Tailscale itself is off, it says how to turn it back on. In Q3 (Chromium), a host that accepts connections and never answers (a stand-in for an asleep one) held each request about 30 seconds before it failed, so the screen should not wait for a request to fail. The cached app opens from the cache at once (cache first, then refresh; see [ADR 0011](adr/0011-offline-cache-first-then-refresh.md)), and the screen is shown when a refresh or backend request gets no answer ([Q3 results](spike-findings.md#install-and-offline-q3)).
- **Keep awake while plugged in.** The laptop installer offers this as one setting.
- **Moving to an always-on box later.** A "Move my store" option copies apps to a new host and keeps their links.

#### Opening apps from the phone

- **QR code once, home screen icon forever.** After the first scan, the user only taps the icon.
- **The store is an app too.** The store installs to the home screen as a launcher, so every app is one tap away, plus an "Add to Home Screen" guide with pictures for iPhone and Android.
- **Links never change.** Each app keeps its `ts.net` name across updates, moves and replacements, so icons keep working. Today an app keeps its port, and so its link, across updates. A removed app's slug is free again, but its port is not: a new app with the same title gets a new port, so an old Home Screen icon never opens another app, and the new app never sees the old one's saved data.

Sources: [Tailscale VPN On Demand](https://tailscale.com/docs/features/client/ios-vpn-on-demand), [sharing a machine](https://tailscale.com/docs/features/sharing), [inviting vs sharing](https://tailscale.com/docs/reference/inviting-vs-sharing).

### Backup and restore

The app's data stays in browser storage, and a backup goes through the wrapper ([ADR 0003](adr/0003-app-data-stays-in-browser-storage.md)). Decided 9 Dec 2026 after the [backup spike](spike-findings.md#backup-save): the app hands a JSON string of at most 5 MiB (UTF-8) to the wrapper after a tap; the wrapper names the file `<app>-backup-<the user's local date>.json` with type `application/json`. "One save per tap" is approximated as one save per 5 seconds while the tap's activation lasts (Chromium: about 5 s), so a second tap within 5 s is refused, and an app can turn any tap into a saved file. The fallback (the wrapper's own "Save backup" button) also needs the tap, and ties each save to a tap on the store's button. Restore is in the app, through its own file picker; the app validates the JSON and uses `textContent` ([build-skill rule 11](spike-findings.md#build-skill-rules)). On the iPhone both saves and restore work, in a tab and a home-screen app, and the fallback uses the share sheet ([backup on the iPhone](spike-findings.md#backup-save)). The wrapper's rules are in the [spike findings](spike-findings.md#backup-bridge).

### The original target: drop an HTML file

The brainstorm's first workflow was a loop of seven steps, built around the drop page. It is still the target for drag and drop, which is deferred with the tray app (see [ADR 0004](adr/0004-no-public-deploy-endpoint.md) and the first plan's [later slices](../plans/first-workflow-skeleton.md#later-slices-agreed-out-of-scope-for-this-plan)). The skeleton already covers parts of it: installing as a systemd user service (step 1), signing in once with tsnet (step 2), and opening the app on the phone from a QR code (step 7, online only). Dropping (step 4), checking and packaging (step 5) and per-app addresses (step 6) come later. Three shared steps carry most of the risk, so each gets a spike before it is built (steps 2 and 6 share one).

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
 │ Two HTTPS ports per app (wrapper and │
 │ frame); authorising them needs no    │
 │ new sign-in                          │
 └──────────────────┬───────────────────┘
 ┌──────────────────▼───────────────────┐     ┌──────────────────────┐   ┌──────────────────────────┐
 │ 7. Open it on the phone              │     │ Laptop asleep: saved │   │ Offers keep-awake while  │
 │ Scan the QR code, Add to Home Screen;│     │ apps still open      │   │ plugged in               │
 │ the app keeps working offline        │     │                      │   │                          │
 └──────────────────────────────────────┘     └──────────────────────┘   └──────────────────────────┘
```

In step 5 the store injects the CSP at serve time, from the stored page: as it serves an app's page it moves the page's inline scripts into same-origin files and sends `script-src 'self'` ([ADR 0031](adr/0031-inline-scripts-are-served-as-same-origin-files.md)).

Most of the work is the same on both platforms; Windows adds work in installation, not in how apps are handled.

### What differs on Windows

- **Install:** a signed installer and a tray app that starts with Windows, instead of a script and a systemd user service.
- **Adding apps:** the same store page, plus dropping a file on the tray icon or right-click › Add to Humhive, since that is how Windows users expect to send a file somewhere.
- **Sleep:** an offer to keep the laptop awake while plugged in. On both platforms, apps saved to the phone still open while the host sleeps.
- **Everything else**, including the phone, packaging and addresses, is identical, because the store and its built-in Tailscale are the same program on both.

## Risks and technical debts

### The hard parts, and how to prove them

1. **Authorising each app's names ([step 6](#the-original-target-drop-an-html-file)).** Settled by the [per-app names spike](spike-findings.md#per-app-names-spike): a new tailnet node or Service per app needs a credential or a sign-in per app, so each app gets a port of the store's one node instead, which needs no authorising ([ADR 0025](adr/0025-each-app-gets-its-own-port.md)). A port is part of a browser origin, so per-port apps keep separate storage, though not cookies, which ignore ports, so the store sets none ([Q2 results](spike-findings.md#storage-isolation)).
2. **HTTPS certificates ([step 2](#the-original-target-drop-an-html-file)).** Per-app HTTPS needs MagicDNS and HTTPS certificates turned on for the tailnet. The store checks both after sign-in and, if one is off, shows a single button that opens the right admin setting. Both are on for the first user's tailnet; the tsnet spike confirmed it and found a real login easy ([tsnet results](spike-findings.md#tsnet-spike)). Today, if certificates are off, `humhive serve` doesn't stop: it prints Tailscale's link to turn them on once (one click on "Enable HTTPS", found by [the check by hand](spike-findings.md#letting-someone-in-check)), or, if Tailscale gives no usable link, the admin console's DNS page (click Enable under "HTTPS Certificates", and turn on MagicDNS if it's off), checks again every 3 seconds and carries on serving once they're on. The store page shows the same to the admin in a "Turn on HTTPS" banner while certificates are off, and the "Let someone in" walkthrough offers it too. A check for MagicDNS on its own comes later.
3. **Packaging arbitrary AI-built HTML ([step 5](#the-original-target-drop-an-html-file)).** A single-file app needs inline scripts, so the CSP has to allow them (decided after Q2: by a hash of each inline script, not `'unsafe-inline'`; since replaced by moving each inline script into a same-origin file, as hash sources let a `<script src>` with a matching `integrity` load from anywhere, [ADR 0031](adr/0031-inline-scripts-are-served-as-same-origin-files.md)). Protection then relies on blocking outbound requests (`connect-src`, `img-src`, `form-action`). CSP does not stop an app navigating away with data in the URL, so the app runs inside a sandboxed frame (no pop-ups, no top-level navigation) on a wrapper page whose CSP limits the frame to the app's frame origin (see the [rules from the packaging spike](spike-findings.md#rules-for-the-implementation)). Test this against a set of real apps from claude.ai, ChatGPT and Grok, including whether offline caching and the manifest survive the wrapper. The packaging spike has run, in desktop Chromium ([Q2](spike-findings.md#do-the-apps-still-work-q2), [Q3](spike-findings.md#install-and-offline-q3), [Q4](spike-findings.md#data-leaks-q4), [backup](spike-findings.md#backup-save)) and [on the iPhone](spike-findings.md#packaging-spike); the decisions it led to are in the [ADR index](adr/README.md).
4. **Windows installer trust ([step 1](#the-original-target-drop-an-html-file), Windows only).** An unsigned installer triggers a SmartScreen warning, which is exactly where a non-technical user stops. Code signing has a cost, so budget for it before Windows ships.

## Not written yet

The other arc42 sections (constraints, glossary) are not written yet. In place of arc42's quality requirements (§10) and its quality tree, quality requirements live as godog scenarios in `quality/`, each tagged with its ISO 25010 quality ([ADR 0030](adr/0030-quality-requirements-are-godog-scenarios-in-their-own-suite.md)); that suite is planned (see the [ROADMAP](../ROADMAP.md)). The building blocks and cross-cutting concepts are under [Code design](code-design.md), the security design under the [threat model](threat-model.md), and the decisions in the [ADR index](adr/README.md).
