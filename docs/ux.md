# User experience

## UX principles

The UX decides whether anyone uses the store, because the security work is invisible. Each principle below is shown in the mockups.

- **Looks like a phone home screen.** A grid of app icons with names, plus one large drop area. No settings, logs or dashboards on the front page. Today's store page is a plain list of the apps, each with its link and QR code, and has no drop area yet. An app's link is `https://<store>:<port>/`, the store's address on the app's own port; an old `/apps/<slug>/` link redirects there.
- **Adding an app is one step.** Ask the assistant to put it on the phone (or, later, drop the file); the name comes from its `<title>` and the icon is generated. Editing them comes later.
- **Feels like a real app.** The store injects a web manifest, so "Add to Home Screen" installs each app with its own icon, full screen.
- **Mistakes are easy to undo.** Replacing an app keeps its link and keeps the old version for 30 days. Today an update keeps the link and the replaced version; restoring it, and undoing a removal, come later.
- **Warnings are yes/no questions in plain English.** For example: "This app wants to load a chart tool from the internet. Keep a safe copy?" Problems the user cannot fix come with a suggestion they can paste back into the assistant that built it.
- **Sharing is one toggle.** "Share with the family" switches an app between Just me (its owner and the admin; anyone on the laptop that runs the store counts as the admin) and Family (everyone on the tailnet). The store keeps the setting on each app and enforces it by who is calling ([ADR 0024](adr/0024-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md)); Tailscale only decides who can reach the store.
- **The phone is the main screen.** Every ready app shows a QR code so the user can open it on their phone straight away.

## Setup and onboarding

Setup is the hardest part of the experience, so the target is one install command plus one QR code.

**Today,** on the Linux laptop that runs Claude Code: run `rake install`, which builds with `rake build` and then runs `bin/humhive install` (see the [README](../README.md#install)). That copies the binary to `~/.local/bin/humhive`, registers the MCP server with Claude Code for the user, writes the skill and starts `humhive.service`, a systemd user service for the store; running it again upgrades ([ADR 0015](adr/0015-humhive-install-sets-up-a-systemd-user-service.md)). On first start the store waits for a Tailscale login: the store page at `http://localhost:4747` shows a "Log in to Tailscale" banner with the link, and the link is also in `journalctl --user -u humhive`. The page checks every few seconds, so once the user has logged in the banner goes and the apps get their links without a reload (D39). After that one login the store joins the tailnet itself. The store page shows who you're signed in to Tailscale as; before the store joins the tailnet it says you're the laptop's owner, and on the laptop itself you're the store's admin. The tailnet needs MagicDNS and HTTPS certificates on. If certificates are off, the store doesn't stop: it prints Tailscale's link to turn them on to `journalctl --user -u humhive` once (one click on "Enable HTTPS" there, as [the check by hand](spike-findings.md#letting-someone-in-check) found), waits, and carries on by itself once they're on. The phone joins by hand with the Tailscale app, and so does the laptop, to open apps at their `ts.net` links; the store itself joins on its own. In the tsnet spike, the login was easy and the first certificate took about 37 seconds; a restart needed no new login ([tsnet results](spike-findings.md#tsnet-spike)). The steps below, with the phone QR code and the checklist the store ticks, are still the target.

1. **A host.** Any always-on machine: a mini PC, an old laptop or a small server. It runs Humhive, the static app server and, for backend apps, Docker Sandboxes.
2. **Tailscale on the host.** The installer joins the host to the user's tailnet. The host isn't tagged, so it keeps belonging to the user ([ADR 0032](adr/0032-family-use-a-standard-tailnet.md)).
3. **The phone joins.** The store shows a "scan this to add your phone" QR code that leads to the Tailscale app and sign-in.
4. **Done.** Humhive opens at its tailnet address and shows the empty home screen with the drop area.

**Platform notes for Docker Sandboxes:** `sbx` installs on macOS, Windows and Ubuntu. Long-running apps are supported with `sbx run --detach`, and published ports bind to the host's loopback, so `tailscale serve` is the only way in. Building custom sbx templates needs Docker Desktop, which is awkward on a headless Linux host; templates could be built elsewhere and pulled from a registry.

### Let someone in

Family join the owner's tailnet, with Tailscale's default policy and no policy change ([ADR 0032](adr/0032-family-use-a-standard-tailnet.md)). The store page's "Let someone in" walkthrough, for the admin only, takes the owner and the family member through it together, one step at a time ([the family plan's](../plans/family-security-layers.md) S8):

1. **Turn on HTTPS, if it's off.** Once per tailnet, and also if they're turned off while the store runs: the walkthrough offers Tailscale's link, and one click on "Enable HTTPS" there turns certificates on. If Tailscale gives no usable link, it offers the admin console's DNS page instead, where the owner clicks Enable under "HTTPS Certificates".
2. **Copy an invite link.** The walkthrough opens Tailscale's Users page. The owner clicks "Invite users", leaves the role as Member, clicks "Copy invite link" and sends it themselves. An Admin could change the tailnet's rules and remove devices, the store included.
3. **The family member signs up.** They open the link, sign up and install Tailscale on their phone. The walkthrough shows what they'll see, including that Tailscale gives them a personal tailnet of their own at first sign-in, and which tailnet to pick in the Tailscale app ([the onboarding finding](spike-findings.md#per-app-names-spike)).
4. **Approve them.** Tailscale's User Approval is on, so the owner approves them on the Users page; until then they can't reach anything ([ADR 0036](adr/0036-invited-family-wait-for-the-owners-approval.md)).
5. **The store names who joined.** It notices their device join the tailnet and says who it is ([ADR 0035](adr/0035-the-store-notices-a-join-by-comparing-the-tailnets-devices.md)). The store can't know whom the owner expects, so if it wasn't who they expected, the Users page is where to remove them. Until someone joins, the walkthrough says it's waiting, with a way to start over for a lost or expired link (unused links expire after 30 days). It only sees joins while it's open, and names only the first device.
6. **Add the store to their Home Screen.** The walkthrough shows the store page's QR code; the family member scans it and adds the store page to their Home Screen. It lists every Family app shared with them, including ones shared later.

So letting someone in is two clicks per person in Tailscale, the invite link and the approval, plus the HTTPS click once per tailnet.
