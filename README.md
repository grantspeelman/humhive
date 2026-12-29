```
 _                        _      _
| |__   _   _  _ __ ___  | |__  (_)__   __ ___
| '_ \ | | | || '_ ` _ \ | '_ \ | |\ \ / // _ \
| | | || |_| || | | | | || | | || | \ V /|  __/
|_| |_| \__,_||_| |_| |_||_| |_||_|  \_/  \___|
```

**A private, safe home for the apps you build with AI.**
Ask your AI to put an app on it, open it on your phone, and only your devices can reach it.
More in [the vision](docs/vision.md).

```
   ┌──────────────────────────────────────────┐
   │   ┌─────┐   ┌─────┐   ┌─────┐   ┌─────┐  │
   │   │  B  │   │  Q  │   │  S  │   │  +  │  │
   │   └─────┘   └─────┘   └─────┘   └─────┘  │
   │   Budget     Quiz      Snake     ask!    │
   │                                          │
   │          your apps, tucked in.           │
   └────────────────────┬─────────────────────┘
                     ┌──┴──┐
                     │ ╭─╮ │   only your devices
                     │ ╰┬╯ │   hold the key
                     └─────┘
```

---

## Status: a first running skeleton

```
  idea ██████░░░░░░░░░░░░░░ shipped
             ^
             we are here: the loop runs, the safety layers come next
```

With Claude Code on Linux, you ask Claude to build an app and put it on your phone. Claude
deploys it to Humhive, and the app opens on your laptop and your iPhone over your tailnet. You can ask Claude to update it or remove it.

It does **not** have the security layers yet (see [What keeps it safe](#what-keeps-it-safe)), so
only put apps on it that you trust. Other assistants and platforms, offline use and dropping in
a downloaded file come later. Much of what follows is still a plan, not a promise. The first
build was planned in [the first workflow plan](plans/first-workflow-skeleton.md), which also lists
what comes next.

## Install

You need:

- Linux with systemd (tried on Omarchy)
- [Claude Code](https://claude.com/claude-code)
- a [Tailscale](https://tailscale.com) tailnet with MagicDNS turned on (it is by default) and HTTPS
  certificates turned on (if they're off, the store gives you a link to turn them on)
- the Tailscale app on the laptop, to open apps there (the store joins the tailnet on its own)
- an iPhone with the Tailscale app, signed in to the same tailnet
- the toolchain from [Developer setup](#developer-setup), to build Humhive

Build and install it as yourself (not with `sudo`):

```bash
rake install
```

That runs `rake build`, then `bin/humhive install`, which:

- copies the binary to `~/.local/bin/humhive`;
- registers its MCP server with Claude Code for your user, so it's there in all your projects
  (`claude mcp add --scope user humhive`, with the copied binary's full path);
- writes the Humhive skill to `~/.claude/skills/humhive/SKILL.md` (under `$CLAUDE_CONFIG_DIR` if
  you set it);
- sets up and starts `humhive.service`, a systemd user service that runs `humhive serve` while
  you're logged in and restarts it 10 seconds after a failure.

Run `rake install` again to upgrade: it replaces each file and restarts the service.

The first time, the store needs you to log in to Tailscale once. Open the store page at
<http://localhost:4747> and follow the "Log in to Tailscale" link in the banner at the top; the
link is also in the service log (`journalctl --user -u humhive -f`). Once you've logged in, the
banner goes and the store is on your tailnet at `https://humhive.<tailnet>.ts.net/` (or a name like
`humhive-1` if `humhive` is taken; the service log gives the address). Each app opens at a port of
its own on that name, like `https://humhive.<tailnet>.ts.net:8400/`, so apps can't read each
other's saved data.

If HTTPS certificates are off in your tailnet, the service log says so once, with Tailscale's link,
and the store page shows it to you, the admin, in a "Turn on HTTPS" banner: open it and click "Enable HTTPS". If Tailscale gives no
usable link, you get the admin console's DNS page instead: click Enable under "HTTPS Certificates",
and turn on MagicDNS there if it's off. The store waits, checks every few seconds, and carries on by
itself once they're on, with no restart.

To check it worked, run `systemctl --user status humhive`, then start a new Claude Code session
and ask: *"build me a todo app and put it on my phone"*. Claude's answer should have the app's
link, a QR code and the store page's address.

## Developer setup

The toolchain (agent-apropos, Flutter, Go, lefthook, Node, Playwright, Ruby) is pinned in `mise.toml`. With [mise](https://mise.jdx.dev)
installed, run this once in the repo to install the tools and the git hooks:

```bash
mise install && mise exec -- lefthook install
```

Claude Code cloud sessions do this automatically (see `.claude/hooks/session-start.sh`).
The first run downloads agent-apropos, Flutter, Go, lefthook, Node, Playwright and Ruby; later runs have nothing to fetch.

The project's scripts are Rake tasks (`Rakefile`, `rakelib/`); `rake -T` lists them, and `rake test`
runs their specs (`rakelib/test/`). They need mise's Ruby on PATH: activate mise in your shell
(`mise activate`, or its shims). A system Ruby's `rake`, such as macOS's `/usr/bin/rake`, is too old
and stops with a message saying so.

To build humhive, run `rake build`: it builds the Flutter store page and then `bin/humhive` with the
page built in. A plain `go build` works without Flutter, but its binary has no store page.

`rake e2e` runs the Playwright tests in Chromium and WebKit, and stops early if their browsers aren't installed.
Install them once with `cd e2e && npm ci && npx playwright install chromium webkit` (on Linux, then
`npx playwright install-deps chromium webkit` for their system libraries). On a machine without
WebKit, `rake "e2e[chromium]"` runs the tests in Chromium only.

CI fails a change that adds or extends copied code. To check yours first, run `rake duplication`:
[jscpd](https://github.com/kucherenko/jscpd) scans the whole tree (settings in `.jscpd.json`) and
it fails for a clone on a line you added or edited since `origin/main`, uncommitted ones included.

CI also fails a change that leaves a broken link in a tracked Markdown file. `rake docs:links`
runs [remark-validate-links](https://github.com/remarkjs/remark-validate-links), which checks every
relative link and heading anchor (by GitHub's rules) leads to a file and a heading it has. remark is
pinned in `tools/remark/`, and the task installs it there with `npm ci` when its lockfile changes.

The pre-commit hook formats the staged Go files with `gofmt -w` (and stages the result), then runs
`go vet` in each Go module with staged files (`lefthook.yml` has an entry per module), so it needs
mise's Go on PATH.
It then runs `go test` on the packages with staged Go files (only those; `features/` when a feature
file is staged), through `rake go:test_staged`, and `flutter test` when files in `frontend/` other
than Markdown are staged (not on Linux arm64), so it needs mise's Ruby and Flutter on PATH too.
It tests the working tree, so changes you haven't staged in other files count; to test exactly
what you commit, stash them first (`git stash -k`).

If gofmt changes lines you also changed but didn't stage, lefthook stops with "conflict while
merging unstaged changes" and doesn't commit; nothing is lost. Run `gofmt -w <file>`, stage it
(`git add <file>`, or `git add -p <file>` for part of it) and commit again. If gofmt's realignment
spans staged and unstaged lines, `git add -p` may need the hunk edited by hand (`e`).

Coding conventions for agents live in `docs/conventions/`, one concern per Markdown file. Hooks in
`.claude/settings.json` run [agent-apropos](https://github.com/NEXL-LTS/agent-apropos), which puts a
convention into Claude Code's context when it writes a file the convention's frontmatter matches
(`paths:` globs, `contents:` regexes, or both). `docs/conventions/README.md` describes the
frontmatter. To add a convention, write the file, then run:

```bash
agent-apropos generate   # rebuild the trigger index and any skill wrappers
agent-apropos lint       # check the frontmatter; every `paths` glob must match a tracked file
agent-apropos match <file>   # list the conventions a write to <file> would bring in
```

The hooks call `agent-apropos` by name, so locally start Claude Code from a shell with mise activated,
or put the binary on PATH; `agent-apropos doctor` checks the hook wiring. CI runs
`agent-apropos generate --check` and `agent-apropos lint --strict` on every change
(`.github/workflows/conventions.yml`).

Changes made by agents are reviewed by reviewer sub-agents (`.claude/agents/`), picked by
`rake review:reviewers` from the paths a change touches, by the rules in `REVIEWOWNERS`;
[the review process](docs/review-process.md) describes it.

The Docker Sandboxes kit (`.sandbox/`) installs the toolchain with `mise install --locked`, which needs
`mise.lock` and the `.mise/` sidecar committed. Its network allowlist is in `.sandbox/README.md`.

## The idea

Building your own little apps is now cheap: an afternoon with Claude gets you a budget
tracker, a chore chart or a quiz game for the kids. Hosting them safely is still the
scary part.

Humhive is the missing piece. Instead of putting your apps on the public internet,
it keeps them on your own private network (a [Tailscale](https://tailscale.com) tailnet),
so strangers can't even find them, let alone attack them.

```
  AI assistant            your computer                your phone
  ┌───────────┐  .html  ┌──────────────┐   private   ┌─────────────┐
  │  build an │ ──────▶ │   Humhive    │ ──────────▶ │  tap icon,  │
  │    app    │ deploy  │  checks it   │    link     │  it opens   │
  └───────────┘         └──────────────┘             └─────────────┘
                                │
                                ╳  no doors open to the internet
```

That is the goal. Today, Claude Code deploys the app through Humhive's own MCP server on
the same computer, and the store gives it a name and an icon. Checking what the app connects
to comes with the security layers.

## How it should feel

1. **Ask Claude:** *"build me a todo app and put it on my phone"*.
2. **Claude builds it and puts it on your Humhive**, then replies with a link and a QR code.
3. **Answer at most one plain-English question**, like *"This app wants to load a chart
   tool from the internet. Keep a safe copy?"*
4. **Scan the QR code** with your phone and add the app to your home screen.
5. **Change it by asking.** *"Change the colour"* updates it at the same link, and
   *"remove it"* takes it away.
6. **That's it.** It opens like any other app, even while your computer is asleep.

Today steps 1, 2, 4 and 5 work with Claude Code on Linux. The question in step 3 and
opening while your computer is asleep come later, as do other assistants (claude.ai,
ChatGPT, Grok) and dropping in a downloaded `.html` file.

## What keeps it safe

This is the goal. Today apps live only on your tailnet, and each app is on its own port
of the store's address, so an app can't read another app's saved data (`localStorage`)
or call the store's API to add or remove apps. Every app is served with a strict security
policy, so it can't load anything from, or send anything to, the internet, except through
the leaks below or, until the sandboxed frame arrives, by opening a pop-up or moving the
whole page. Only an app's owner or the admin can change it, and a Just me app opens only
for its owner and the admin (anyone on the laptop that runs the store counts as the admin).
The sandboxed frame, the dependency allowlist and the upload checks come in later steps.
Cookies are still shared across ports, so the store sets none and ignores any it gets, and
an app that floods them doesn't break the store or other apps in Chromium
([ADR 0029](docs/adr/0029-the-store-sets-no-cookies-and-apps-share-host-only-cookies-across-ports.md)).
In Playwright's WebKit test browser, which keeps more cookies than Go's default 1 MiB
header limit holds, an app can lock you out of the store until you clear the site's
data; whether the iPhone's Safari does the same is unconfirmed
([ADR 0037](docs/adr/0037-the-store-keeps-gos-default-1-mib-header-limit.md)).
Only put apps you trust on it for now.

- **Private by construction.** Apps live only on your tailnet. There's no option to make
  them public.
- **Apps are locked down.** Every app is served with a strict security policy and runs
  in a sandboxed frame, so it can't load anything from, or send anything to, the
  internet. A deliberately malicious app could still leak data in small pieces that can
  add up, through a couple of browser features (WebRTC and web address lookups), and the
  store flags apps that openly use them.
- **Apps can't snoop on each other.** Each app gets its own private address, so its saved
  data is walled off from the others. Cookies are the exception: an app can set cookies
  that every app, the store and other services on your tailnet receive, so Humhive
  tells the AI to build apps that save data without them.
- **Family share your tailnet.** You let family in from the store page, one person at a
  time: two clicks each in Tailscale (copy an invite link, then approve them), and no
  rules to write ([ADR 0032](docs/adr/0032-family-use-a-standard-tailnet.md),
  [ADR 0036](docs/adr/0036-invited-family-wait-for-the-owners-approval.md)). The store
  decides who opens each app. Tailscale's default rules let every device on your tailnet
  reach every other, both ways: family can reach all your devices and each other's, any
  home network you share through Tailscale and any exit node you run, and the store can
  reach their devices. A hacked family device gets the same reach. While User Approval is
  on in your tailnet (Tailscale's default for tailnets created since 22 May 2025; Humhive
  doesn't check it, but the walkthrough tells you where to check), a leaked invite link
  waits for your approval; with it off, whoever uses a leaked link gets in at once, as
  ADR 0032 accepted. Once someone is in, any further devices they sign in on join without
  asking.
- **No surprise dependencies.** Libraries from the internet come only from an approved
  list, and are pinned and stored locally.
- **Simple for users, more work for us.** When a choice trades our effort against the
  user's, we take on the work.

The full threat model is in [docs/threat-model.md](docs/threat-model.md).

## The plan (subject to change)

| Piece | Plan |
| --- | --- |
| Backend | Go, GraphQL API, SQLite, Tailscale built in (tsnet), hexagonal design |
| Assistant | Claude Code on Linux first, through Humhive's local MCP server; other assistants and platforms later |
| Frontend | Flutter: a web page served by the store, the same on laptop and phone, for now. A desktop app (Linux and Windows first, Mac later) and a phone app later |
| Tests | Cucumber (godog) against the GraphQL API, Playwright end-to-end, 100% coverage |
| v1 scope | Static HTML apps only. Apps with a backend (in Docker Sandboxes) come later |

## Read more

The design is in **[docs/](docs/README.md)**: the vision, the architecture, the UX,
the threat model, the code design and the architecture decision records. What comes
next is in the **[roadmap](ROADMAP.md)**. The first running skeleton is planned in
**[plans/first-workflow-skeleton.md](plans/first-workflow-skeleton.md)**.

## License

[GNU Affero General Public License v3.0](LICENSE)
