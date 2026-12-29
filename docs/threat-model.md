# Threat model

Laid out after the four steps of OWASP's [Threat Modeling Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Threat_Modeling_Cheat_Sheet.html): system modeling, threat identification, response and mitigations, and review and validation. Threat identification and response share one section here, "Threats and mitigations", as they share the threat table.

## System modeling

The tailnet stops strangers reaching an app; the remaining protections limit what a bad app can do once it is inside. The key point: a static HTML app runs in the user's browser, not on the server, so a server sandbox alone does not protect the user.

### Assets

Not written yet.

### Trust boundaries

Each outlined area is a trust boundary; the unoutlined top row groups what Humhive doesn't control. The tailnet holds today, and so do per-app origins: each app has a port of its own, under a strict CSP. Everything marked planned comes with the other security layers: the skeleton has no wrapper, sandboxed frame or sbx (see "What the skeleton has" under [Threats and mitigations](#threats-and-mitigations)).

```mermaid
flowchart TB
    subgraph outside["Outside Humhive's control"]
        internet["Internet"]
        assistant["AI assistant account (Claude Code)"]
    end
    subgraph tailnet["Tailnet (holds today)"]
        subgraph host["Store host: Humhive's server"]
            store["Store: /graphql API and MCP server (Host check, custom header)"]
            hosts["App hosts: one node, each app on its own port (holds today); per-app wrapper ports planned"]
            subgraph sbx["sbx microVM (planned)"]
                backend["Backend app: deny-by-default outbound"]
            end
        end
        subgraph browser["User's phone or laptop: browser"]
            wrapper["App's wrapper origin (planned): only it saves backups"]
            subgraph frame["Sandboxed frame, own origin (planned)"]
                app["Static app with CSP connect-src 'self' (exists today); planned: no downloads"]
            end
        end
        devices["User's other devices and tailnet services"]
    end
    internet -. "blocked: no public ports" .-x hosts
    assistant -- "deploys through local MCP server" --> store
    hosts -- "serves" --> wrapper
    wrapper -- "embeds" --> app
    app -. "blocked: /graphql is on another origin, no CORS, and CSP connect-src 'self' (holds today)" .-x store
    internet x-. "blocked by CSP (frame planned); WebRTC/DNS leaks remain" .-x app
    host -. "can't start connections (tagged, planned)" .-x devices
    style outside fill:none,stroke:none
    classDef planned stroke-dasharray: 5 5
    class sbx,frame planned
```

## Threats and mitigations

Tagging each threat with a STRIDE category is not written yet.

**What the skeleton has.** Of this table, the first row holds today: apps are reachable only on the tailnet. So does the last: the store sends Tailscale no logs. So does the third row's storage part: each app is at the root of a port of its own, its future frame port ([ADR 0028](adr/0028-each-app-is-served-on-its-future-frame-port.md)), so the browser keeps its `localStorage` apart from every other app's; cookies are still shared, as that row says. So the store sets no cookies, reads none and takes a full Chromium cookie jar on every request (S7); `@security` scenarios ([`quality/cookies.feature`](../quality/cookies.feature)) check the built store sets no cookie on any answer and answers as usual, still knowing who you are, under a jar of 180 cookies of 4 KiB. A Playwright test (`e2e/tests/cookies.spec.ts`) proves it in a real browser, Chromium and WebKit: the store sets no cookie, from its server or its page, and with the jar flooded by an app, up to Go's default 1 MiB header limit, the store page still lists the apps and another app still opens. In WebKit it also shows the accepted risk past the limit: the store answers 431 ([ADR 0037](adr/0037-the-store-keeps-gos-default-1-mib-header-limit.md)). The apps' strict CSP and headers (the [family plan's](../plans/family-security-layers.md) S6, [ADR 0031](adr/0031-inline-scripts-are-served-as-same-origin-files.md); `@security` scenarios in [`quality/app_reach.feature`](../quality/app_reach.feature) and [`quality/framing.feature`](../quality/framing.feature)) cover the outbound-request part of the second row: an app can't fetch from, load scripts from or post forms to an outside server, or start a worker of any kind: `worker-src 'none'` blocks service, dedicated and shared workers alike. The CSP's `'self'` is the app's own port origin, so `connect-src 'self'` doesn't reach the store's API either. The sandboxed frame, the WebRTC and host-name leaks, top-page navigation and pop-ups, and the rest of the table are still the plan, and come in later slices. The skeleton also guards its API against forged cross-site requests and DNS rebinding: it checks the `Host` header and needs a custom request header on every API call (`@security` scenarios in [`quality/store_api.feature`](../quality/store_api.feature)). The API (`/graphql`) and the store page answer only on the store's own address (443, and the laptop's loopback listener), never on an app's port ([`@security` scenario](../quality/store_api.feature)), so an app's script can't call the API: its own origin has none, and the store's is another origin, which its CSP doesn't let it reach and which allows no CORS, so the browser won't send the custom header there. That closes the two risks the skeleton accepted while every app shared one origin ([ADR 0013](adr/0013-one-tsnet-node-and-one-origin-for-now.md), superseded by 0028): one app reading another's data, and any app's script deploying or removing apps through `/graphql`. What only a browser can show is proven by Playwright tests in Chromium and WebKit until the quality suite ([ADR 0030](adr/0030-quality-requirements-are-godog-scenarios-in-their-own-suite.md)) can drive a browser: that an app can't read another app's saved data or reach the store's API (`e2e/tests/app-origins.spec.ts`, where a hostile app tries both against another app), and that the CSP blocks a hostile app's outside requests, workers and the store's API (`e2e/tests/app-csp.spec.ts`). Callers are now identified by the listener they arrive on and by Tailscale WhoIs, and a caller the store can't identify is turned away. Only an app's owner or the admin can update or remove it ([family plan](../plans/family-security-layers.md) S2), and the store opens and lists a Just me app only for its owner and the admin, and a Family app for everyone on the tailnet; anyone else gets "not shared with you" (S3), for the app's page, its scripts moved out of the page, its manifest and its icons alike. Since each app is on its own origin (S5), these checks hold against an app's script too: running in someone's browser, it can't call `/graphql` as that person, nor read another app it loads. And since every app response sends `frame-ancestors 'none'` and `X-Frame-Options: DENY` (S6, D16), an app can't frame another app the person may open to trick them into clicking in it (clickjacking); the store page sends both too, so no other site can frame it ([`@security` scenarios](../quality/framing.feature)). A Just me app answers 403 "not shared with you" on its port and on an old `/apps/<slug>/` link, while an unknown slug answers 404 and an unused port nothing, so anyone on the tailnet can tell which slugs and ports are in use, and slugs come from app names; accepted, since the plan asks for that page. So, for now, Humhive is for apps the user trusts.

### Threat table

| Threat | What stops it |
| --- | --- |
| Strangers on the internet find and attack an app | Apps are only reachable on the tailnet; no public ports; the store's own listener takes only the laptop's loopback addresses ([`@security` scenario](../quality/tailnet_only.feature)) |
| A static app sends what you type to an outside server | Mostly stopped: a strict Content-Security-Policy on every app (`connect-src 'self'`, scripts only from the app's own origin, [ADR 0031](adr/0031-inline-scripts-are-served-as-same-origin-files.md)) and the sandboxed frame block every request, load, pop-up and top-page navigation tested in Chromium (three channels could not be observed), and every one on the short list tested in iPhone Safari ([Q4 on the iPhone](spike-findings.md#data-leaks-q4)). Only the CSP is built today (S6; its [`@security` scenario](../quality/app_reach.feature) checks every app's page gets it, and the Playwright tests check the browser blocks each channel); the sandboxed frame is planned ([pending scenario](../quality/app_reach.feature)), and until it arrives an app can still navigate the top page or open a pop-up to an outside address. Not fully preventable: a deliberately malicious app could still leak data through WebRTC or host-name lookups, in small pieces (each piece up to about 250 characters), but as many as it likes, which nothing the store can set on the page blocks. The upload check flags apps that use WebRTC or resource hints; it catches apps that do this openly, not deliberately hidden code (host names built at run time), and not the other host-name routes (frame navigations, meta refresh, form posts, tapped links), which use no resource hint ([Q4 results](spike-findings.md#data-leaks-q4)) |
| One app reads another app's saved data | Each app on its own ports of the store's node (a wrapper origin and a separate frame origin; [ADR 0025](adr/0025-each-app-gets-its-own-port.md)), so the browser isolates its storage (`localStorage` and the like). Not for cookies: cookies ignore ports, so host-only cookies, `__Host-` ones included, are shared by every app and the store on the node ([per-app names spike](spike-findings.md#per-app-names-spike)). And `ts.net` is on the Public Suffix List, so every host on a tailnet is one site: an app can set cookies for the whole tailnet (`Domain=`) that every other app can read and that other tailnet services receive, and it can fill the cookie jar. Accepted ([ADR 0029](adr/0029-the-store-sets-no-cookies-and-apps-share-host-only-cookies-across-ports.md), superseding ADR 0010), with mitigations. Built in S7, and held by `@security` scenarios ([`quality/cookies.feature`](../quality/cookies.feature)) and a Playwright test (`e2e/tests/cookies.spec.ts`): the store sets no cookies at all (S7, ADR 0029), so there are none for an app to read, overwrite or evict; the store reads no cookies (it drops the `Cookie` header before anything sees it) and does not depend on them for sign-in or sessions, so evicting them doesn't sign anyone out and planting them changes nothing; it takes oversized `Cookie` headers rather than failing, up to Go's default 1 MiB header limit, which its servers keep ([ADR 0037](adr/0037-the-store-keeps-gos-default-1-mib-header-limit.md)), tested up to Chromium's full jar (180 cookies of 4 KiB, some 720 KiB) and, in WebKit, past the limit. Planned: the build skill will tell apps not to use cookies and to use `localStorage` (the skill built today says nothing about cookies), and the upload check, not built yet, will flag `document.cookie` and `cookieStore` use (advisory only). Still accepted risk: apps reading and overwriting each other's host-only cookies, apps exchanging data through tailnet-wide cookies, an app planting tailnet-wide cookies that other tailnet services receive, jar flooding that breaks requests to other tailnet services that do not tolerate oversized `Cookie` headers (Humhive's own server, which serves the store and every app's wrapper and frame ports, tolerates them up to 1 MiB; [Q2 results](spike-findings.md#storage-isolation)), and jar flooding in a browser with no per-site cookie cap, as Playwright's WebKit showed (the iPhone's Safari is unconfirmed): an app that sets more than about 250 cookies of 4 KiB locks the person out of the store and every app on the node in that browser (431) until they clear the site's data ([ADR 0037](adr/0037-the-store-keeps-gos-default-1-mib-header-limit.md)) |
| A backend app leaks data or calls home | Runs in a Docker sbx microVM with deny-by-default outbound traffic |
| A backend app attacks the host or other apps | sbx hypervisor boundary; sandboxes cannot reach each other or the host network |
| A compromised device on the tailnet reaches everything | The store opens each app only for whom it's shared with (Just me: its owner and the admin; Family: everyone on the tailnet), by caller identity ([ADR 0024](adr/0024-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md)); Tailscale only decides who reaches the store; the store host is tagged so it cannot start connections to your other devices |
| A bad app drops a harmful file on the device | No `allow-downloads` on the app frame; only the wrapper saves backups (its rules are in the [spike findings](spike-findings.md#backup-bridge)); both planned, with [pending scenarios](../quality/app_reach.feature) |
| A malicious app imitates a login page | Not fully preventable; the store never asks for passwords, and the upload check flags forms that post elsewhere |
| Tailscale learns what the store does from its logs | The store turns off Tailscale's log upload to `log.tailscale.com` ([ADR 0019](adr/0019-the-store-sends-no-logs-to-tailscale.md); [`@privacy` scenario](../quality/privacy.feature)) |

**If a user's AI assistant account is compromised:** an attacker could get a malicious app built and deployed. The CSP and sandbox stop it loading anything from, or sending anything to, the internet (only the CSP is built today; until the sandboxed frame arrives, top-page navigation and pop-ups stay open), though it could still leak data through WebRTC or host-name lookups (see the [threat table](#threat-table)); origin isolation stops it reading other apps' storage, though not cookies: apps on the store's node share host-only cookies, since cookies ignore ports, and every host on a tailnet is one site (see the [threat table](#threat-table); [Q2 results](spike-findings.md#storage-isolation)), and the user sees any request for internet access as a question before it deploys. The remaining risks are misleading content inside that one app, those leaks, and the accepted cookie risks: reading and overwriting other apps' host-only cookies, exchanging data with other apps through tailnet-wide cookies, planting tailnet-wide cookies that other tailnet services receive, and filling the cookie jar so that requests to other tailnet services that do not tolerate oversized `Cookie` headers fail.

### Supply chain

The agent never picks dependencies freely: it builds from a small set of approved stacks, the way Omarchy's built-in app skill fixes one stack (C++ and Qt Quick) for desktop apps. Each type of app gets its own build skill and template (for static apps, a starter HTML file): v1 ships only the static one, and the backend tier gets its own build skill and stack templates.

1. **Approved stacks (templates).** Each template fixes the language, UI approach and storage, with a short vetted dependency list pinned in a lockfile and a base image pinned by digest. Stacks with strong standard libraries keep the list short.
2. **Enforced allowlist.** A deploy check compares the lockfile with the template's allowlist and stops to ask the user if anything new appears. Instructions alone are not enough; the check is what holds.
3. **Build and run in separate sandboxes.** Builds run in an sbx that can only reach package registries, so install scripts can reach nothing else. The app then runs in a separate sbx with no outbound access, or only the APIs it needs.
4. **Release-age cooldown.** Templates accept only package versions that have been public for about 7 days, using the minimum-release-age setting in tools such as pnpm, uv and Renovate.
5. **Static apps: vendor CDN libraries.** Libraries a static app loads from cdnjs or jsDelivr are fetched at upload time from the approved list, pinned with integrity hashes and served locally, so the CSP can block outside scripts entirely.
6. **Update templates, not apps.** A scheduled job refreshes each template's lockfile, runs a vulnerability scan (for example osv-scanner) and rebuilds. Apps pick up the update on their next redeploy, so there are a handful of baselines to maintain instead of every app.

Items 1–4 and 6 apply to backend stacks; item 5 applies to static apps.

The flowchart shows both paths, and where the user gets asked. Dashed boxes are planned; today Claude follows only the MCP server's instructions and a minimal skill (see "What the skeleton has" below).

```mermaid
flowchart LR
    subgraph backend["Backend app (items 1–4 and 6)"]
        direction TB
        job["Scheduled job: refresh lockfile, scan, rebuild (planned)"]
        tpl["Approved template: pinned deps, base image by digest, ~7-day cooldown (planned)"]
        check["Deploy check: lockfile vs. allowlist (planned)"]
        ask["Ask the user (planned)"]
        build["Build sbx: package registries only (planned)"]
        run["Run sbx: no outbound, or only needed APIs (planned)"]
    end
    subgraph static["Static app (item 5)"]
        direction TB
        skill["Build skill and starter HTML file (planned; a minimal skill exists today)"]
        upload["Upload check: every upload, however it was built (planned)"]
        vendor["Approved CDN libraries fetched at upload, pinned with integrity hashes and served locally, so the CSP can block outside scripts (planned)"]
    end
    job -- "updates; apps get it on redeploy" --> tpl
    tpl --> check
    check -- "anything new" --> ask
    check -- "nothing new" --> build
    ask -- "if the user agrees" --> build
    build --> run
    skill --> upload --> vendor
    classDef planned stroke-dasharray: 5 5
    class job,tpl,check,ask,build,run,skill,upload,vendor planned
    backend ~~~ static
```

**Static apps (v1): a build skill and a starter HTML file.** The starter file is a single `.html` page already set up the way the store expects, not a stack template. An agent on claude.ai or Claude Code uses the skill and the file so the app follows Humhive's rules from the start. The skill's rules come from the packaging spike; the expected ones are: approved libraries only, loaded from their approved CDN URLs (the store keeps a safe copy at upload), and no other outside requests, no WebRTC and no resource hints (such as `dns-prefetch` or `preconnect`); browser storage only (`localStorage`, no cookies), with backup only through the store's wrapper and restore through a file picker in the app; a `<title>` that becomes the app's name; and nothing that breaks inside the sandboxed frame, such as pop-ups or navigating the top page. The skill reduces failed checks and questions; it is not trusted. The store checks every upload the same way, however it was built. How a non-technical user adds the skill to claude.ai, and whether other assistants get an equivalent, is still open.

**What the skeleton has.** No templates, allowlist or vendoring yet. Claude learns the rules from the MCP server's instructions and tool descriptions, plus one minimal skill that is built into the binary and that `humhive install` writes to `~/.claude/skills/humhive/SKILL.md` (under `$CLAUDE_CONFIG_DIR` if set), replacing it on each run. It loads when the user asks to build, change or remove an app, and says: build one self-contained HTML file with no requests to other sites, keep data in `localStorage`, give it a `<title>`, deploy it with `deploy_app` by path, update an app with its slug, call `remove_app` only when asked, and paste the deploy reply's message for the user into the answer as it is ([ADR 0014](adr/0014-claude-learns-the-rules-from-the-mcp-server-and-one-skill.md)). The fuller rules above come with the security layers.

## Accepted risks

Not written yet as a list of their own; the accepted risks are recorded with their threats above: in "What the skeleton has" under [Threats and mitigations](#threats-and-mitigations), in the [threat table](#threat-table), and in the paragraph on a compromised AI assistant account.

## Review and validation

Not written yet.
