# Docker Sandbox for humhive

Run a coding agent (Claude Code, Codex, Copilot, ...) on this repo with
permission prompts off, inside a [Docker Sandbox](https://docs.docker.com/ai/sandboxes/):
a microVM with its own kernel, filesystem, Docker Engine and network. The
agent works in its own clone of the repo, reaches only the hosts allowlisted
for it, and pushes to GitHub with a token scoped to this repo that never
enters the VM.

What's here:

| Path | What it is |
|---|---|
| `.sandbox/humhive/` | A mixin kit: layers this repo's toolchain, network allowlist, git-over-HTTPS setup, a pager, dependency install and agent notes onto whichever agent you pick. |
| `.sandbox/start.sh` | Creates the sandbox the first time (kits, ports, token), attaches after that, and notices when the kits changed. Runs on your machine. |
| `.sandbox/humhive-github/` | A second mixin with the GitHub credential, for agents that don't bring their own (see [step 5](#5-start-the-sandbox)). |
| `.sandbox/humhive/files/setup.sh` | Runs on every sandbox start: installs agent-apropos, Flutter (amd64 only), Go, lefthook, Node, Playwright and Ruby through mise, the root Go module's dependencies, the store page's Dart packages and the end-to-end tests' npm packages, when `mise.toml`, `mise.lock`, `.mise/locks/`, `go.mod`, `go.sum`, `frontend/pubspec.lock` or `e2e/package-lock.json` change (a checkout without `e2e/` skips its packages), links Playwright into the agent's home and installs Chromium from the zips baked into the image. |
| `rakelib/sandbox.rake`, `rakelib/lib/humhive/sandbox_smoke_test.rb` | The smoke test, `rake sandbox:smoke`: checks the environment works. |
| `.github/workflows/ci.yml` | The CI entry point, on every PR, push to main and merge queue: works out which paths changed, calls the seven workflows below, and ends with the `ci` job, which passes only if every other job did. |
| `.github/workflows/go.yml` | Builds and vets the store's Go module at the repo root, checks `go.mod` is tidy and the generated code is current, and runs `rake go:cover` (100% of statements and branches, with and without `-tags e2e`), when the module's files, its Rake task or the mise files change. |
| `.github/workflows/flutter.yml` | Checks the Flutter store page in `frontend/`: packages match `pubspec.lock`, `flutter analyze` and `dart format` are clean, the GraphQL client generated from `schema.graphql` is current, `rake flutter:cover` passes (100% of lines) and `rake page:build` builds the page for the web, when its files, the schema, its Rake tasks or the mise files change. |
| `.github/workflows/e2e.yml` | Runs the Playwright end-to-end tests in `e2e/` (`rake e2e`) against humhive built with `-tags e2e` and the store page built in, when the store, the page, the tests, their Rake tasks or the mise files change. |
| `.github/workflows/sbx-ci.yml` | Builds the kit and runs the smoke test in plain Docker, when the kit or its toolchain files change. It doesn't run the microVM: see [What CI checks](#what-ci-checks). |
| `.github/workflows/secret-scan.yml` | Scans the full git history for secrets with gitleaks, on every PR, push to main and merge queue. |
| `.github/workflows/conventions.yml` | Checks the agent conventions in `docs/conventions/` with agent-apropos (`generate --check`, `lint --strict`), on every PR, push to main and merge queue. |
| `.github/workflows/tooling.yml` | Checks the Rake tasks' Ruby files and runs their specs (`rake test`), when `Rakefile`, `rakelib/`, `go.mod` or the mise files change. |

The folder is `.sandbox/`, not `.sbx/`: sbx puts `.sbx` in the agent's global
gitignore inside the sandbox, so new files under a `.sbx/` folder couldn't be
committed there.

## First run

Commit `mise.lock` and `.mise/` (the Playwright sidecar; both at the repo
root) together with `.sandbox/`: `setup.sh` and CI run
`mise install --locked`, which fails without either.

### 1. Install sbx

**macOS** (Sonoma 14 or later, Apple silicon):

```console
brew trust docker/tap
brew install docker/tap/sbx
```

**Ubuntu 24.04 or later** (x86-64 or Arm64, KVM on):

```console
lsmod | grep kvm                # expect kvm_intel, kvm_amd, kvm_arm64 or kvm
sudo usermod -aG kvm "$USER"    # then sign out and back in, or: newgrp kvm
curl -fsSL https://get.docker.com | sudo REPO_ONLY=1 sh
sudo apt install docker-sbx
```

You don't need Docker Desktop or Docker Engine on the host. Then sign in to
Docker (it opens a browser):

```console
sbx login
```

### 2. Lock down the host-wide settings (once per machine)

These apply to every sandbox on the machine, not only this repo's.

The first `sbx` command you run (even `sbx policy ls`) asks you to choose a
network preset if none is set yet. Choose **3, Locked Down** (deny-all). If
you picked Balanced by accident, `sbx policy reset` and then choosing 3 is
safe as long as you haven't added any rules and no sandbox is running: the
reset deletes all local rules (destinations you approved at prompts
included) and restarts the daemon, which stops running sandboxes. Without
the prompt:

```console
sbx policy init deny-all
sbx settings set ssh.agentForwardingEnabled false
sbx daemon restart
```

- **deny-all** blocks all egress except what a rule or kit allows. A blocked
  HTTPS request gets an HTTP 403 from the sandbox proxy, not a connection
  error. This kit
  allows the hosts below; your agent's kit allows its model provider. If you
  already chose a preset, `init` refuses; `sbx policy ls` shows it.
  `sbx policy reset` starts over, but it **deletes every local rule you've
  added** and restarts the daemon, which stops running sandboxes.
- **SSH agent forwarding** is on by default. With it, anything in a sandbox
  can ask your host agent to sign as your key, for every host and repo that
  key reaches. This kit doesn't ask for it (v3 kits get no socket unless they
  request `ssh-agent@1`), but turn it off so no kit can. git goes over HTTPS.

**Optional: Claude remote control.** To drive the Claude agent in a sandbox
from the Claude app or claude.ai with `claude remote-control`, turn on remote
control. It's off by default, applies to every sandbox on the machine, and
only matters for the `claude` agent. It loosens the lockdown: your Claude
account can then drive the `claude` agent in any sandbox on this machine. Not
yet tried; if it doesn't take effect, `sbx daemon restart` or recreate the
sandbox:

```console
sbx settings set claude.remoteControl true
```

### 3. Move secrets out of the checkout

Clone mode protects your checkout from changes, **not from reading**. The
whole Git root is mounted read-only in the sandbox at `/run/sandbox/source`,
untracked and `.gitignore`d files included, so the agent can read a `.env`
or a key file sitting in the repo. Move real secrets somewhere outside it.

### 4. Make a GitHub token for this repo only

Create a [fine-grained token](https://github.com/settings/personal-access-tokens/new)
with **Repository access: only `grantspeelman/humhive`** and:

| Permission | Access | Why |
|---|---|---|
| Contents | Read and write | `git fetch` and `git push` |
| Pull requests | Read and write | `gh pr create` and friends |
| Metadata | Read | Always included |
| Administration | **None** | With it, a prompt injection could delete the ruleset below |
| Workflows | None | Pushes that change `.github/workflows/` are rejected; push those from the host, so CI can't be rewritten from inside |

Add Issues or others as you need them, and give it an expiry. Put it in a
file outside the repo, where `start.sh` looks for it:

```console
# paste the token at the prompt; it isn't shown, and stays out of command lines and history
(umask 077; mkdir -p ~/.config/grantspeelman/humhive; read -rs t; printf 'GH_TOKEN=%s\n' "$t" > ~/.config/grantspeelman/humhive/gh.env; chmod 600 ~/.config/grantspeelman/humhive/gh.env)
```

Or write the line `GH_TOKEN=<token>` into that file with your editor and
`chmod 600` it. Write the value bare: no quotes, no Windows line endings.

`start.sh` only checks that the file has a usable `GH_TOKEN=` line; it never
prints or passes the token. It stores a command with sbx,
`sed -n '/^GH_TOKEN=/{s///p;q;}' '<file>'` (the first such line), which sbx
runs on your machine when it
needs the token (and again every 55 minutes), so the token never appears in
a command line, a log or the sandbox. Set `SBX_GH_ENV` to use another file.

To check what a token can do, look at the token itself, not
`gh api repos/grantspeelman/humhive --jq .permissions` (that shows **your** role on the repo,
`admin: true` for an owner, whatever the token allows). With the token in
`GH_TOKEN` on the host:

```console
gh api -i repos/grantspeelman/humhive | grep -i github-authentication-token-expiration   # a fine-grained token shows its expiry, and no x-oauth-scopes header
gh api repos/grantspeelman/humhive/hooks       # expect 403 "Resource not accessible by personal access token": no Administration
```

The token can still push to `main`, so protect it with a
[ruleset](https://github.com/grantspeelman/humhive/settings/rules): target the
default branch, require a pull request, block force pushes and deletion, and
add **no bypass**. A bypass for you also covers the token, since the token acts
as you. That means every change, from the host too, lands through a PR.

In the ruleset, require one status check: `ci`, the last job of
`.github/workflows/ci.yml`, which passes only if every other CI job passed
or was skipped because its paths didn't change. Pick **GitHub Actions** as
its source, so no other app can report a check named `ci`. If the ruleset
requires status checks from an older CI (for example a dev container
workflow's `image` or `smoke` jobs, or `kit (ubuntu-24.04)`), replace them
with `ci`, or no PR can merge once the old jobs are gone.

### 5. Start the sandbox

From anywhere in the repo:

```console
.sandbox/start.sh                 # claude, in a sandbox named humhive
.sandbox/start.sh codex           # another agent gets its own sandbox, humhive-codex
.sandbox/start.sh -- --model sonnet   # arguments after -- go to the agent
```

The first run creates the sandbox and stores the token for it; later runs
attach. The agent works on a private clone of this repo, at the commit you
have checked out, so commit anything you want it to see first. The first
create takes a while (agent image pull, kit build); later starts take
seconds. Built-in agents start with their own permission-skipping defaults.

On Linux, sbx keeps its Docker login in the desktop keyring (usually GNOME
Keyring, through the Secret Service on D-Bus). If the keyring's default
collection (normally `login`) is locked and nobody is at the desktop, for
example because you're on the host over SSH, sbx waits on an unlock prompt
only the desktop can show: `sbx` commands fail with `docker login service
unavailable: ... failed to get property
org.freedesktop.Secret.Service.Collections: context deadline exceeded`, or
just sit silent. start.sh checks for this before it runs sbx and stops with
the fix; `SBX_KEYRING_CHECK=no` skips the check if sbx doesn't use the
keyring on your machine. To check by hand (`v b true` means locked):

```console
busctl --user call org.freedesktop.secrets /org/freedesktop/secrets/aliases/default org.freedesktop.DBus.Properties Get ss org.freedesktop.Secret.Collection Locked
```

To unlock GNOME Keyring over SSH, run this and type your login password (it
isn't shown, and stays out of history):

```console
printf 'Keyring password: ' >&2; read -rs KP; echo; printf '%s' "$KP" | gnome-keyring-daemon --replace --unlock --components=secrets; unset KP
```

Then run the check again and expect `v b false`: a wrong password still
exits cleanly and leaves the keyring locked. The command replaces the
desktop's keyring daemon with one started from the SSH session; log out and
back in at the desktop to return to the normal one. With another keyring
(KWallet, KeePassXC), unlock it at the desktop.

On the first create, sbx asks you to approve the kits' requests: the
`github` credential (for `api.github.com` and `github.com`) and sharing your
git identity (see below; whether sbx asks for that one isn't confirmed).
Approve them, or
git push, `gh` and commit attribution won't work.

`setup.sh` runs alongside the agent, so dependencies may still be installing
for the first minute. Its log:
`sbx exec humhive cat /var/log/sbx-kit-startup.log`. Check the environment:

```console
sbx exec humhive bash -c 'cd "$WORKSPACE_DIR" && rake sandbox:smoke'
```

First-run checklist: after a sandbox start, check
`sbx policy log` for blocked hosts (see [Network policy](#network-policy)) and
add only what the log shows; the allowlist isn't widened ahead of time.

- **Commit identity:** the kit asks sbx (`git-identity@1`) to give the agent
  your host's `git config user.name` and `user.email`, so commits are yours.
  Nothing is stored in the repo. Sharing your identity widens what the kit
  is granted, so sbx may ask you to approve it at create time; approve it
  (whether it asks isn't confirmed; the identity itself was verified to
  arrive on 2026-11-29). If your host has no git identity, or sbx
  doesn't apply it, commits come out as `agent <agent@…docker.internal>`;
  set one inside instead (it lasts until `sbx rm`):

  ```console
  sbx exec humhive git config --global user.name "Your Name"
  sbx exec humhive git config --global user.email "you@example.com"
  ```
- **Kit changes:** `start.sh` records a hash of `.sandbox/humhive/` and
  `.sandbox/humhive-github/` when it creates the sandbox, in
  `~/.local/state/sbx-start/grantspeelman/humhive/` (not in the repo or the sandbox). If the kits
  have changed since, it says so and offers to recreate the sandbox (default
  no; without a terminal it only warns). A sandbox keeps the kits it was
  created with.
- **Sandboxes created before the Rake tasks** (the kit without `ruby` and
  `rake` links) have no `rake` on PATH, so `rake sandbox:smoke` and the other
  Rake tasks need a sandbox recreated with `.sandbox/start.sh --reset`. The
  git hooks only use `gofmt`, `go` and `lefthook`, which the older kit has
  too.
- **`--reset`** recreates the sandbox. First it fetches the agent's branches
  and saves every branch with commits that aren't on `origin` as a local
  branch `sbx/<sandbox>/<branch>`, because `sbx rm` deletes the
  `sandbox-<name>` remote and its remote-tracking branches with it. A
  detached HEAD with commits on no branch (in any worktree) is branched as
  `sbx-detached-<sha>` inside first, so it's saved too. What can't be saved
  this way, uncommitted changes in any worktree and stashes, is listed, and it
  asks before going on; then `sbx rm` asks too, so `--reset` needs a
  terminal and stops with an error without one. Afterwards the saved work is
  in local `sbx/<sandbox>/<branch>` branches and the `sandbox-<name>` remote
  is gone: review them the same way before checking one out,
  `git diff origin/HEAD sbx/<sandbox>/<branch> -- .sandbox`.
- **herdr:** under [herdr](https://herdr.dev/docs/agents/) (`HERDR_SOCKET_PATH`
  set), `start.sh` runs sbx with `HERDR_AGENT=<agent>` so herdr can tell
  which agent is running. Tried 2026-11-29: herdr showed the pane as Claude.
- **`start.sh` runs on your machine**, from your working tree. In clone mode
  the agent can only change it through a branch you fetch, but **checking
  that branch out is enough**: the next `.sandbox/start.sh` runs the agent's
  version. Review changes under `.sandbox/` (scripts and kits alike) before
  you check out or merge an agent branch:

  ```console
  git diff origin/HEAD sandbox-humhive/<branch> -- .sandbox
  ```

  (or look at it in a separate `git worktree` and don't run `start.sh` from
  there). The two-dot diff shows exactly what would run compared with your
  default branch, including a branch that undoes a newer fix there. If
  `origin/HEAD` isn't set in your clone, `git remote set-head origin --auto`
  sets it. `start.sh` doesn't check itself: the checked-out copy would be the
  one running the check.
- It never changes host-wide sbx settings or policy (step 2 is yours).

#### Without the wrapper

What `start.sh` does, with the agent's name in place of `claude` and the
second `--kit` only for agents that don't bring their own GitHub credential:

```console
sbx create --name humhive --clone --kit ./.sandbox/humhive --kit ./.sandbox/humhive-github claude .
sbx secret set github --sandbox humhive --command "sed -n '/^GH_TOKEN=/{s///p;q;}' '$HOME/.config/grantspeelman/humhive/gh.env'"
sbx run --name humhive
```

`sbx secret set github --sandbox humhive` without `--command` prompts for the
token instead. Either way the secret is scoped to this sandbox, takes effect
without a restart, and is deleted with the sandbox. `--clone`, `--kit` and
`--publish` only take effect at create time.

The second `--kit` adds the GitHub credential. **Leave it out for agents
whose own kit already declares one** (`start.sh` does this for you): the kit
spec says sbx must refuse two kits declaring the `github` credential (not yet
tried):

| Agent | `--kit ./.sandbox/humhive-github` |
|---|---|
| `claude`, `codex`, `cursor`, `devin`, `droid`, `kiro`, `shell` | Add it |
| `copilot`, `opencode`, `docker-agent` | Leave it out: they declare their own, and per the kit spec sbx must refuse both (not yet tried) |

That's from Docker's published kits on 2026-11-26, and it can change. To
check an agent yourself, look for a `credential@1` entry with
`service: github` in its descriptor:

```console
sbx kit inspect docker.io/sbx/<agent>:latest --format yaml
```

## Day to day

| Task | Command |
|---|---|
| Start or re-attach | `.sandbox/start.sh` (or `sbx run --name humhive`) |
| Recreate, keeping unpushed branches | `.sandbox/start.sh --reset` |
| A shell inside | `sbx exec -it humhive bash` |
| Stop / start | `sbx stop humhive` / `.sandbox/start.sh` |
| See the agent's branches | `git fetch sandbox-humhive`, then `git log sandbox-humhive/<branch>` |
| Check what it changed under `.sandbox/` | `git diff origin/HEAD sandbox-humhive/<branch> -- .sandbox` |
| Bring one over (after that check) | `git checkout -b <branch> sandbox-humhive/<branch>` |
| What it reached, what was blocked | `sbx policy log` |

Ask the agent to create a branch before it edits. A local sandbox stops on
its own shortly after its last session ends, and fetching (and published
ports) work only while it runs: start it with `.sandbox/start.sh` (or any
`sbx exec`) first. The agent can also push its branch to `origin` and open a
PR itself, using the token.

To push the agent's work yourself, fetch it into your normal checkout, the one
your own GitHub login works in, and push from there or with `gh`. A fresh
clone made only for the sandbox has no GitHub login, so `git push` from it
stops to ask for a username.

**git push over HTTPS** goes through the proxy: the `humhive-github` kit's
`credential@1` entry has it put the token on requests to `github.com` and
`api.github.com` as `Authorization: Bearer <token>`, the form Docker's own
`gh` kit uses (sbx ignores the spec's basic-auth `scheme` in v3 kits). git's
credential helper only supplies the placeholder. Verified 2026-11-29 with sbx
v0.54.1 on the `claude` workload with both kits: `git push` and `gh api`
from inside worked with a fine-grained token. With an agent that brings its
own `github` credential, that kit decides which hosts get the token. If a push
ever fails, `git fetch sandbox-<name>` and push from your normal checkout.

## Ports

This repo has no dev servers opened from the host, so the kit publishes no
ports. The packaging spike's Go server (`spikes/packaging`, 8443 HTTPS, 8080
HTTP, 8081 setup page) is a test rig the Playwright scripts start and drive
inside the sandbox. If you want to open it from your host browser, publish
the port yourself with the commands below and start the server with
`-https-addr 0.0.0.0:8443` (it binds `127.0.0.1` by default).

`--publish <port>` binds `127.0.0.1` on the host (tcp4) on a port the OS
picks, so only your machine can reach it. Find the mapping, which changes on
every start:

```console
sbx port ls humhive
```

Add or remove one on a running sandbox (`--publish` on `run` is ignored once
the sandbox exists):

```console
sbx port publish humhive 8080          # OS-assigned host port
sbx port publish humhive 8080:8080     # fixed host port
sbx port unpublish humhive 8080
```

A dev server must listen on all interfaces inside the sandbox, `0.0.0.0` (or
`[::]` for IPv4 and IPv6), not `127.0.0.1`, or the published port gets
nothing. **The localhost catch:** the default publish is IPv4 only. If a
host client resolves `localhost` to `::1`, it finds nothing there; open
`http://127.0.0.1:<port>/` instead. To publish both families, use
`--publish <port>/tcp`, and bind the server to `[::]` so IPv6 clients get an
answer rather than a reset.

## Network policy

With `deny-all`, the sandbox reaches only what the agent's kit and this kit
allow. This kit allows:

- `github.com`, `api.github.com`, `codeload.github.com` (port 443 only, so no
  SSH). GitHub release downloads start at `github.com`.
- `dl.google.com` (443): mise downloads Go here, checked against the SHA-256
  in `mise.lock`.
- `storage.googleapis.com` (443): mise downloads the Flutter SDK from
  Flutter's release bucket, checked against the SHA-256 in `mise.lock`
  (amd64 only: Flutter publishes no Linux arm64 SDK, so `mise.toml` limits
  it to `linux/x64`, macOS and Windows). The policy has no path rules, so
  this opens all of Google Cloud Storage, not just that bucket.
- `pub.dev` (443): `setup.sh` runs `flutter pub get --enforce-lockfile` in
  `frontend/`, which fetches the store page's Dart packages (index and
  archives both come from `pub.dev`), checked against the sha256 hashes in
  `frontend/pubspec.lock`. Flutter's and Dart's analytics
  (`www.google-analytics.com`) are not allowed; `setup.sh` turns them off.
- `proxy.golang.org` and `sum.golang.org` (443): `setup.sh` downloads the
  root Go module's dependencies (`go mod download`) from Go's module proxy,
  checked against `go.sum`; `sum.golang.org` is Go's checksum database, for a
  module `go.sum` doesn't list yet (after `go get`).
- `release-assets.githubusercontent.com` (443): GitHub's release downloads
  redirect here; mise installs lefthook from its GitHub release, and Ruby as
  a precompiled build from `github.com/jdx/ruby`'s releases (checksum and
  GitHub attestation recorded in `mise.lock` for both), and agent-apropos
  from its GitHub release (checksum only). `mise install
  --locked` checks the download against the pinned SHA-256. On mise 2026.10.10 it didn't
  re-run the attestation check (`locked_verify_provenance` is off by
  default), but that is unconfirmed on the pinned 2026.12.2, where `--locked`
  did run a Sigstore check for `npm:playwright`. If lefthook's attestation
  check runs, it may need `tuf-repo.github.com:443`. That host is not
  allowed; add it only if `sbx policy log` shows it blocked.
- `registry.npmjs.org` (443): mise installs Playwright from here, checked
  against the integrity hashes in `.mise/locks/`, `setup.sh` installs the
  end-to-end tests' `@playwright/test` (`npm ci` in `e2e/`), checked against
  `e2e/package-lock.json`, and
  `spikes/packaging/scripts/vendor.js` fetches npm tarballs, checking them
  against the registry's sha512 and its own pins.
- `tuf-repo-cdn.sigstore.dev` (443): mise 2026.12.2 verifies the npm
  provenance of `npm:playwright` against Sigstore's public trust root (TUF),
  read-only. Without it `mise install --locked` fails with "npm provenance for
  playwright@1.63.0 did not verify: Trust root error: TUF error".
- `nodejs.org` (443): mise downloads Node's tarball, checked against the
  SHA-256 in `mise.lock`.
- `http-intake.logs.us5.datadoghq.com` (443): Claude Code's telemetry (logs).
  Allowing it lets the telemetry out; blocking it is harmless (Claude drops the
  logs, though it may back off or retry, which makes the policy log noisy). To
  disable the telemetry instead, remove this host and either add a
  `disableTelemetry` kit arg to the descriptor (an `args:` entry with
  `env: DISABLE_TELEMETRY` and `default: "1"`), or set `env` in
  `~/.claude/settings.json` inside the sandbox (lost when the sandbox is
  recreated). Disabling turns off all of Claude Code's telemetry, not just
  this host.
- At create only (the install phase, not the running agent): `deb.debian.org`
  (80 and 443), for the apt packages below.

Nothing else: no wildcards. Only mise and the Chromium zips are downloaded
when the overlay is built, on the builder's network (`cdn.playwright.dev`,
with its redirects to `storage.googleapis.com` and
`playwright.download.prss.microsoft.com`, is a build-time host only, so it
and the Microsoft host aren't allowed here; `storage.googleapis.com` is, for
Flutter). agent-apropos, Flutter, Go, lefthook, Node, Playwright, Ruby, the
Go modules and the Dart packages are fetched when the sandbox starts, which is why
`github.com`, `dl.google.com`, `storage.googleapis.com`, `pub.dev`,
`release-assets.githubusercontent.com`, `nodejs.org`, `registry.npmjs.org`,
`proxy.golang.org` and `sum.golang.org` are above. A bare `playwright install` inside the sandbox fails by design:
use the pre-installed browsers.

Observed on a real sandbox start (sbx v0.54.1, mise 2026.12.2): the npm
provenance check needs `tuf-repo-cdn.sigstore.dev`, now allowed. With that
allowed and the browsers baked into the image, a real amd64 deny-all start
completed.
`raw.githubusercontent.com:443` was also seen blocked once; the cause is
unknown and it is not allowed. Check `sbx policy log` after a start.
CI runs on an open network, so it can't catch a missing host like this; only a
start inside the deny-all sandbox does.

If something is blocked (`sbx policy log` shows it), widen the policy:

```console
sbx policy allow network --sandbox humhive registry.example.com   # this sandbox only
sbx policy allow network registry.example.com                          # every sandbox
```

The `--sandbox` form applies to a running sandbox without a reset, so it is
the cheaper way to test a single host. But `runtime.allow` in
`.sandbox/humhive/humhive.yaml` stays the source of truth, so it's reviewed
and shared with the repo: anything added with `sbx policy allow` must also go
in the kit, or it is lost when the sandbox is recreated (rules scoped to a
sandbox go when it's removed). A changed kit takes a new sandbox, since an
existing one keeps the kit it was created with. `.sandbox/start.sh --reset`
(it needs a terminal) recreates it, but that hasn't been tried against real
sbx yet. A plain `start.sh` after a kit change prompts to recreate (default
no); it only warns when there is no terminal.

A deny rule beats any allow, a kit's included. Hostname rules match the name
a connection gives (TLS SNI or HTTP `Host`), so a denied host sharing an IP
with an allowed one can still be reached.

## Remove or reset

| Command | What it deletes |
|---|---|
| `sbx rm humhive` | The VM and everything in it: the clone with **any unpushed or unfetched work**, installed dependencies, the `sandbox-humhive` remote on the host, policy rules and secrets scoped to it. Your checkout is untouched. |
| `sbx reset` | **Everything sbx has**: every sandbox, the image cache, all local policy rules (the deny-all preset included), all stored secrets (unless `--preserve-secrets`), and your sign-in. |

To recreate with a changed kit, run `.sandbox/start.sh --reset` (it needs a
terminal, because `sbx rm` asks to confirm): it saves the
agent's unpushed branches as local `sbx/<sandbox>/<branch>` branches before
`sbx rm` (see [step 5](#5-start-the-sandbox)). By hand, `git fetch
sandbox-humhive` and branch off anything you want to keep before `sbx rm`: the
remote's branches go with it. A sandbox keeps the kit it was created with.

## Security notes

- **The agent can read your whole checkout**, untracked and ignored files
  included (step 3). It can't write to it: its changes reach you only when you
  fetch or check them out. Review the agent's branches like a PR from a
  stranger, especially build files, `.github/workflows/` and agent config
  (`.claude/`, `.codex/`), before running them on the host.
- **The agent has sudo inside the VM.** The VM boundary is the control, not
  users inside it. Anything it installs stays in the sandbox.
- **Kit install hooks run as root** inside the VM, and `.sandbox/start.sh`
  runs on your machine. Review changes to `.sandbox/` like any code that runs
  with privilege, before you check out or merge an agent branch (step 5).
- **stdio MCP servers run on the host**, outside the VM, if you register any
  with `sbx mcp add`. Only add servers you'd trust on the host.
- **`claude.remoteControl`**, if turned on (step 2), lets your Claude account
  drive the `claude` agent in any sandbox on this machine.
- **Network rules match hostnames**, not IPs (above). If your organization
  sets a sandbox policy, kit and local rules can't go beyond it.
- **`--kit` is experimental** in sbx, as are `sbx kit` commands; flags and
  formats may change between releases.
- **Not tried yet:** `start.sh` on real macOS (bash 3.2 was only run against
  a stubbed sbx), an arm64 sandbox start on real sbx,
  `sbx kit validate --offline`, `claude.remoteControl`, and
  an agent that brings its own `github` credential combined with the `-github`
  kit.

## What this kit has been tested with

The kit started from a Docker Sandboxes kit template. That template was run
on 2026-11-29 (sbx v0.54.1, Linux host, `claude` workload with both kits):
the kits compose, the smoke test passes inside the VM, `SSH_AUTH_SOCK` is
unset, `example.com` is blocked (403 from the proxy), Claude logs in and
works under deny-all, `git push` and `gh api` work with a fine-grained token,
and `git fetch sandbox-<name>` brings the work back. `.sandbox/start.sh`
worked end to end: it created the sandbox with both kits, stored the token
from `gh.env` through `--command` and attached Claude; the smoke test then
passed with `git identity set` (so `git-identity@1` works from the mixin);
and under herdr the pane showed as Claude with `HERDR_AGENT` set. That run
predates this repo's mise, Node and Playwright additions. A later real start
with mise 2026.12.2 failed first on the Sigstore host (now allowed). After
that and baking the browsers into the image, a real amd64 deny-all start
completed and the smoke test passed inside the sandbox. From inside it,
`git push` over HTTPS worked through the proxy token, SSH was absent, port 22
was blocked, and `mise install --locked --force lefthook` worked. Also on
real amd64 with sbx v0.54.1: `start.sh --reset` saved unpushed branches as
local `sbx/humhive/<branch>` branches (one with an unpushed commit that only
existed inside the sandbox, one whose remote branch had been deleted) and left
an older `sbx/humhive/add-sbx-sandbox` unchanged; and lefthook 2.2.4 in the
sandbox rejected a commit of a badly formatted staged `.go` file (gofmt hook,
HEAD unmoved), then after `gofmt -w` the commit passed with both the gofmt
and go vet hooks run. That was before the gofmt hook started formatting
files itself, go vet started running per module, and the smoke test became
a Rake task. CI passes on
amd64 and arm64 (`ubuntu-24.04-arm`, see below). Not tried yet:
the current hooks (`gofmt -w`, and `go vet ./...` per module) and smoke test
(`rake sandbox:smoke`) in a sandbox built from the current kit (they were run
in an older one, through links to the shim), `start.sh` on real macOS
(bash 3.2 was only run against a stubbed sbx), an arm64 sandbox start on real sbx,
`sbx kit validate --offline`, and copilot (or another agent with its own
`github` credential) together with the `-github` kit.

## What CI checks

`.github/workflows/ci.yml` runs on every PR, push to main and merge queue
and calls the workflows below; its last job, `ci`, is the one required
status check and fails unless every other job succeeded (or was skipped
because its paths didn't change). `.github/workflows/sbx-ci.yml` builds the
kit with Docker Buildx (which validates the descriptor), copies its overlay
onto Docker's published shell workload, runs the kit's `setup.sh` (which
installs Ruby among the rest) and then `rake sandbox:smoke` in plain Docker,
on both amd64 (`ubuntu-24.04`) and arm64 (GitHub's hosted `ubuntu-24.04-arm`
runner), each natively, so the arm64 browser hashes and install path are
covered. The arm64 runner is free for public repositories; on a private one
it may not be available or free (the arm64 leg then needs paid arm64
runners, or it sits queued). The job has a 30-minute run timeout. The two
jobs show as `sbx / kit (ubuntu-24.04)` and `sbx / kit (ubuntu-24.04-arm)`,
and one failing doesn't cancel the other. `ci.yml` runs it only when
`.sandbox/`, `ci.yml` or `sbx-ci.yml`, `mise.toml`, `mise.lock`, `.mise/`,
`lefthook.yml`, `Rakefile`, `rakelib/` (except its specs in `rakelib/test/`),
`go.mod`, `go.sum`, `spikes/packaging/`, `frontend/pubspec.yaml`,
`frontend/pubspec.lock`, `e2e/package.json` or `e2e/package-lock.json`
change. `ci.yml` also calls
`secret-scan.yml`, which scans the full history with gitleaks on every run,
`conventions.yml`, which checks the agent conventions with agent-apropos on
every run,
`tooling.yml`, which checks the Rake tasks' Ruby files and runs their specs,
`go.yml`, which checks the store's Go module (build, vet, tidy,
generated code, `rake go:cover`), `flutter.yml`, which checks the
Flutter store page (packages, `flutter analyze`, `dart format`, generated
code, `rake flutter:cover`, `rake page:build`), and `e2e.yml`, which runs
the Playwright end-to-end tests (`rake e2e`). **It doesn't
exercise the microVM**: no network policy, credential proxy or SSH-agent
checks. GitHub's Linux runners have KVM, but sbx needs a Docker sign-in and
Docker doesn't document local sandboxes there. `sbx kit validate --offline`
is documented as needing neither the daemon nor a sign-in, but sbx v0.54.1
refused this kit without them ("is a v3 source kit and this load path has no
kit builder configured"), so CI doesn't run it either. Run these on your
machine:

```console
sbx kit validate ./.sandbox/humhive
sbx kit validate ./.sandbox/humhive-github
```

and the smoke test above, which checks the boundary when run inside a sandbox.

## Project toolchain

Whatever the project, the overlay adds a `pager` command that runs the
workload's `less`, since Debian's git runs `pager` and Docker's agent
workloads have none.

What the overlay adds for this repo (the dockerfile has the sources). Bumping
a pin means changing the version and every checksum next to it together.

| Tool | Version | Checksum from |
|---|---|---|
| mise | 2026.12.2 | the release's `SHASUMS256.txt` (amd64 and arm64) |
| Chromium for Playwright | Chrome for Testing 153.0.8010.12, its `chrome-headless-shell`, plus ffmpeg 1011 | `playwright/browsers-<arch>.sha256`: hashes of the zips as downloaded from `cdn.playwright.dev` on 2026-12-10, checked by `install-browsers.sh` when the image is built and again at sandbox start before the installer unpacks them |
| agent-apropos 0.5.0, Flutter 3.50.3 (amd64 only), Go 1.27.4, jscpd 5.4.3 (for `rake duplication`), lefthook 2.2.4, Node 26.13.1 (LTS line), Playwright 1.63.0 (what the spike results were recorded with), Ruby 4.0.10 (precompiled, for the Rake tasks) | from `mise.toml` | `mise.lock` at the repo root: SHA-256 for agent-apropos, Flutter (from Flutter's `releases_linux.json`, `releases_macos.json` and `releases_windows.json`), Go, lefthook, Node and Ruby (Node's match nodejs.org's `SHASUMS256.txt`; Ruby's cover every platform: the digests GitHub lists for the `jdx/ruby` release assets for the precompiled builds, and ruby-lang.org's digest of the source tarball for macos-x64 and musl); for jscpd and Playwright, a digest of `.mise/locks/npm-jscpd/<version>/` and `.mise/locks/npm-playwright/<version>/`, whose `aube-lock.yaml` holds the sha512 integrity of every npm tarball |

- **agent-apropos, Flutter, Go, jscpd, lefthook, Node, Playwright and Ruby** are not in the overlay. `setup.sh`
  runs `mise install --locked` on every start (skipped when `mise.toml`,
  `mise.lock` and `.mise/locks/` are unchanged), so `mise.toml` stays the one
  place their versions live. `mise.lock` pins each download's SHA-256 (Go's
  from Go's own release listing; agent-apropos's, lefthook's and Ruby's from their GitHub
  releases; Node's from nodejs.org) and a digest of the jscpd and Playwright sidecars in `.mise/locks/`,
  which mise checks before installing (an edited `aube-lock.yaml` fails
  `mise install --locked` with "digest mismatch"; the sidecar's `package.json`
  is regenerated and isn't integrity-checked). After changing `mise.toml`, run `mise lock` and commit
  `mise.lock` and `.mise/`. `agent-apropos`, `dart`, `flutter`, `go`, `gofmt`, `lefthook`,
  `node`, `npm`, `npx`, `playwright`, `ruby` and `rake` are links in
  `/usr/local/bin` that
  run the tool through `mise exec` for the current directory, so they work in
  any shell and from git hooks, but only inside the repo. jscpd has no link:
  `rake duplication` finds it on the PATH that `mise exec` gives the `rake` link. The links look up
  the real binary (`mise which`), fall back to `mise install --locked --yes`
  if it's missing, and run it by absolute path, so a program that execs `go`
  itself works and nothing can loop back into the link. If the tool can't be
  found they exit 127 with either "mise install --locked failed" or "not
  provided by mise.toml" (both mention `mise trust` for an untrusted checkout).
  `node`, `npm`, `npx`, `ruby` and `rake` differ so they can't shadow a
  workload's own Node or Ruby: where mise doesn't provide them for the
  current directory they run the next
  real executable of that name on PATH (never the link itself), without
  running `mise install`, and exit 127 if there is none.
- `setup.sh` also runs `lefthook install` (rewrites `.git/hooks` the same way
  each time) so commits in the sandbox format the staged Go files
  (`gofmt -w`, staging the result) and run `go vet ./...` in each Go module
  with staged files.
- **Playwright's browsers** are the part mise can't do, so they are split
  across build and start:
  - *Image build* (network open): a separate `browsers` stage in the
    dockerfile runs `install-browsers.sh fetch`, which downloads each zip
    listed in `playwright/browsers-<arch>.sha256` from `cdn.playwright.dev`
    (following its redirects to `storage.googleapis.com` and
    `playwright.download.prss.microsoft.com`), keeps it only if its SHA-256
    matches, and stores it under
    `/usr/local/share/sbx-humhive/browser-cache/builds/...`, the layout
    Playwright's download host serves. About 320 MB added to the image; a cold
    build of the stage takes about 3 minutes, and it is cached until the script or hash files change.
  - *Sandbox start* (no network): after the mise install, `setup.sh` links
    `~/.node_modules` to mise's Playwright package and runs
    `install-browsers.sh install`, which re-checks every baked zip against the
    hashes, serves the directory from a throwaway local server and runs
    `playwright install chromium` against it (`PLAYWRIGHT_DOWNLOAD_HOST`),
    into `~/.cache/ms-playwright`. A missing cache directory or a hash
    mismatch fails loudly (the start log says to rebuild the image). So
    `require('playwright')` and `chromium.launch()` work with no environment
    variables. It reruns only when this architecture's hashes,
    `install-browsers.sh`, or the Node or Playwright pin in `mise.toml` change
    (not on other `mise.lock` changes), retrying after a failure. A real
    directory already at `~/.node_modules` is left alone.
  - The overlay build can't install Playwright itself because it only sees
    `.sandbox/humhive/`, not the repo's `mise.toml`.
  - Bumping Playwright: change the pin in `mise.toml`, run `mise lock`, update
    `playwright/browsers-<arch>.sha256` from `playwright install --dry-run
    chromium` and fresh downloads, then rebuild the image: `.sandbox/start.sh
    --reset` picks it up. New hashes without a rebuild leave the old zips in the
    image and the start fails the hash check.
- **apt packages** (install hook, at create, from the Debian mirror; apt
  verifies the archive signatures, there is no per-package pin): the shared
  libraries Node and Chromium need, from Playwright's own Debian 13 list
  (`playwright install-deps --dry-run chromium`) without Xvfb or the extra
  fonts, plus `libatomic1` for Node, `fonts-liberation` and
  `fonts-noto-color-emoji`.
- The smoke test (`rake sandbox:smoke`) checks each version against `mise.toml` (Flutter's only on amd64, where mise installs it), that `frontend/`'s Dart packages resolve from the pub cache (`flutter pub get --offline --enforce-lockfile`), that `e2e/`'s `@playwright/test` is installed at the pinned Playwright version (skipped for a checkout without `e2e/`), that the baked browser cache is present and the browsers installed, launches Chromium headless both as
  the headless shell and as full Chromium in new headless mode (what the spike
  scripts use), runs `go vet` (also with `-tags e2e`) and `go build` on the root Go module with the
  network off (`GOPROXY=off`, so from the module cache) and checks its tools
  (`go tool gobco` and `go tool gqlgen`) run, and runs `go vet` and `go
  build` in `spikes/packaging`.
- **Go modules**: after the mise install, `setup.sh` runs `go mod download`
  for the root module (the store), so its dependencies and tools (gqlgen and
  gobco, pinned in `go.mod`'s `tool` block) are in Go's module cache,
  checked against `go.sum`. `go.mod` and `go.sum` are among the files whose
  hash decides whether to reinstall, and a module cache missing any of them
  (checked with `GOPROXY=off go mod download`) reinstalls too.
  `spikes/packaging` has no Go dependencies (no `go.sum`).
- **Dart packages** (amd64 only, with Flutter): after the mise install,
  `setup.sh` turns off Flutter's and Dart's analytics and runs `flutter pub
  get --enforce-lockfile` in `frontend/`, so the store page's packages are in
  the pub cache, checked against `frontend/pubspec.lock`, which is among the
  files whose hash decides whether to reinstall; a pub cache missing any of
  them (checked with `flutter pub get --offline --enforce-lockfile`)
  reinstalls too.
- **npm packages for the end-to-end tests**: after the mise install,
  `setup.sh` runs `npm ci --ignore-scripts` in `e2e/`, so `rake e2e` has
  `@playwright/test` (pinned at the same version as mise's Playwright, so it
  uses the same Chromium), checked against `e2e/package-lock.json`, which is
  among the files whose hash decides whether to reinstall; a missing
  `e2e/node_modules` reinstalls too. The sandbox has Chromium but not
  WebKit (the kit bakes only Chromium's zips, and Playwright's download
  hosts are blocked), so run the end-to-end tests there with
  `rake "e2e[chromium]"`; CI runs them in WebKit too. An older checkout without
  `e2e/package-lock.json` skips this step, so the kit still sets it up.
