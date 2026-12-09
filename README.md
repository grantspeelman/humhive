```
                                        _      _
 ___  _ __   _   _   __ _   ___  _   _ | |__  | |__   _   _
/ __|| '_ \ | | | | / _` | / __|| | | || '_ \ | '_ \ | | | |
\__ \| | | || |_| || (_| || (__ | |_| || |_) || |_) || |_| |
|___/|_| |_| \__,_| \__, | \___| \__,_||_.__/ |_.__/  \__, |
                    |___/                             |___/
```

**A private, safe home for the apps you build with AI.**
Drop in an app, open it on your phone, and only your devices can reach it.

```
   ┌──────────────────────────────────────────┐
   │   ┌─────┐   ┌─────┐   ┌─────┐   ┌─────┐  │
   │   │  B  │   │  Q  │   │  S  │   │  +  │  │
   │   └─────┘   └─────┘   └─────┘   └─────┘  │
   │   Budget     Quiz      Snake     drop!   │
   │                                          │
   │          your apps, tucked in.           │
   └────────────────────┬─────────────────────┘
                     ┌──┴──┐
                     │ ╭─╮ │   only your devices
                     │ ╰┬╯ │   hold the key
                     └─────┘
```

---

## Status: idea phase

```
  idea ███░░░░░░░░░░░░░░░░░ shipped
          ^
          we are here: thinking, sketching, poking holes
```

There is **no code yet**. This repo holds the idea while it takes shape. Everything
below is a plan, not a promise.

### Developer setup

The toolchain (Go, lefthook) is pinned in `mise.toml`. With [mise](https://mise.jdx.dev)
installed, run this once in the repo to install the tools and the git hooks:

```bash
mise install && mise exec -- lefthook install
```

Claude Code cloud sessions do this automatically (see `.claude/hooks/session-start.sh`).

## The idea

Building your own little apps is now cheap: an afternoon with Claude gets you a budget
tracker, a chore chart or a quiz game for the kids. Hosting them safely is still the
scary part.

Snugcubby is the missing piece. Instead of putting your apps on the public internet,
it keeps them on your own private network (a [Tailscale](https://tailscale.com) tailnet),
so strangers can't even find them, let alone attack them.

```
  AI assistant            your computer                your phone
  ┌───────────┐  .html  ┌──────────────┐   private   ┌─────────────┐
  │  build an │ ──────▶ │  Snugcubby   │ ──────────▶ │  tap icon,  │
  │    app    │  drop   │  checks it   │    link     │  it opens   │
  └───────────┘         └──────────────┘             └─────────────┘
                                │
                                ╳  no doors open to the internet
```

## How it should feel

1. **Build** an app on claude.ai (or ChatGPT, Grok) and download it as a single `.html` file.
2. **Drop** it onto your Snugcubby.
3. **Answer at most one plain-English question**, like *"This app wants to load a chart
   tool from the internet. Keep a safe copy?"*
4. **Scan the QR code** with your phone and add the app to your home screen.
5. **That's it.** It opens like any other app, even while your computer is asleep.

## What keeps it snug

- **Private by construction.** Apps live only on your tailnet. There's no option to make
  them public.
- **Apps are locked down.** Every app is served with a strict security policy and runs
  in a sandboxed frame, so it can't load anything from, or send anything to, the
  internet. A deliberately malicious app could still leak data in small pieces that can
  add up, through a couple of browser features (WebRTC and web address lookups), and the
  store flags apps that openly use them.
- **Apps can't snoop on each other.** Each app gets its own private address, so its saved
  data is walled off from the others. Cookies are the exception: an app can set cookies
  that every app, the store and other services on your tailnet receive, so Snugcubby
  tells the AI to build apps that save data without them.
- **No surprise dependencies.** Libraries from the internet come only from an approved
  list, and are pinned and stored locally.
- **Simple for users, more work for us.** When a choice trades our effort against the
  user's, we take on the work.

## The plan (subject to change)

| Piece | Plan |
| --- | --- |
| Backend | Go, GraphQL API, SQLite, Tailscale built in (tsnet), hexagonal design |
| Desktop app | Flutter, on Linux and Windows first, Mac later, with a phone app to follow |
| Tests | Cucumber (godog) against the GraphQL API, Playwright end-to-end, 100% coverage |
| v1 scope | Static HTML apps only. Apps with a backend (in Docker Sandboxes) come later |

## Read more

The full brainstorm, with the security model, decisions, open risks and the first
workflow, is in **[BRAINSTORM.md](BRAINSTORM.md)**.

## License

[GNU Affero General Public License v3.0](LICENSE)
