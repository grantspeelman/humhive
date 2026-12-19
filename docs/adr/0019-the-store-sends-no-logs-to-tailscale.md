# 19. The store sends no logs to Tailscale

Date: 13 Dec 2026

## Status

Accepted

## Context

The store joins the owner's tailnet as one node through tsnet ([ADR 0001](0001-tailscale-built-into-the-store-with-tsnet.md), [ADR 0013](0013-one-tsnet-node-and-one-origin-for-now.md)), and Humhive is a private home for the owner's apps. By default a tailnet node uploads Tailscale's logs to `log.tailscale.com`, and tsnet starts that upload whatever `TS_NO_LOGS_NO_SUPPORT` says ([network allowlist for a tailnet node](../spike-findings.md#network-allowlist-for-a-tailnet-node)). tsnet also writes its own logs, and the owner's Tailscale login link shows up in them, so the store needs another way to get that link to the owner.

## Decision

The login link is read from the node's IPN bus (`BrowseToURL`) and printed to stderr once per link. tsnet's own logs are discarded, and the upload of Tailscale's logs to `log.tailscale.com` is turned off in code with `logtail.Disable`, as tsnet ignores `TS_NO_LOGS_NO_SUPPORT`. The no-logs-no-support setting itself is deliberately not used: on a tailnet with network flow logs it stops the node from running, so the store would never join. `humhive serve` discards the standard logger, which only Tailscale's code writes to. The first certificate is fetched in the background once the node is up, and stopping ends the fetch ([D26](../../plans/first-workflow-skeleton.md#decisions)).

**Chosen over:** scraping tsnet's log; keeping Tailscale's default log upload.

## Consequences

Tailscale gets no logs from the store's node, so it has none to help with when the node misbehaves; the store's own messages on stderr (and in the service log, [ADR 0015](0015-humhive-install-sets-up-a-systemd-user-service.md)) are what the owner has.

Anything else written to Go's standard logger in `humhive serve` is lost too, so the store's own messages must go to its own writer. A test in `internal/cli` checks that `serve` discards the standard logger.

The upload is turned off by a call into Tailscale's code, not by a setting, so an upgrade of `tailscale.com` could change how it starts.

The login link is shown on the store page as well, through the API (first plan D39).

## Source

[The first workflow plan](../../plans/first-workflow-skeleton.md#decisions), D26.
